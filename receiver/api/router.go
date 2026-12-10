package api

import (
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"receiver/events"
	"receiver/handler"
	"receiver/handlers"
	"receiver/middleware"
	"receiver/web"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/ulule/limiter/v3"
	"github.com/ulule/limiter/v3/drivers/store/memory"
)

// GetBroker returns the global SSE broker (from events package).
func GetBroker() *events.Broker { return events.Get() }

func SSEHandler(c *gin.Context) {
	email := c.Param("email")
	// Logged-in viewers only stream their own inboxes; API-key viewers stay unrestricted
	if !handlers.AuthorizeInbox(c, email) {
		return
	}
	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("Connection", "keep-alive")
	c.Writer.Header().Set("X-Accel-Buffering", "no")

	broker := events.Get()
	ch := broker.Subscribe(email)
	defer broker.Unsubscribe(email, ch)

	c.Writer.WriteString("event: connected\ndata: {}\n\n")
	c.Writer.Flush()

	notify := c.Writer.CloseNotify()
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-notify:
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			io.WriteString(c.Writer, msg)
			c.Writer.Flush()
		case <-ticker.C:
			io.WriteString(c.Writer, ": keepalive\n\n")
			c.Writer.Flush()
		}
	}
}

func ginLimiterMiddleware(lmt *limiter.Limiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		ip := c.ClientIP()
		ctx := c.Request.Context()
		limiterCtx, err := lmt.Get(ctx, ip)
		if err != nil {
			log.Printf("Rate limiter error: %v", err)
			c.Next()
			return
		}
		if limiterCtx.Reached {
			c.JSON(429, gin.H{"error": "Too many requests. Please slow down."})
			c.Abort()
			return
		}
		c.Header("X-RateLimit-Limit", fmt.Sprintf("%d", limiterCtx.Limit))
		c.Header("X-RateLimit-Remaining", fmt.Sprintf("%d", limiterCtx.Remaining))
		c.Header("X-RateLimit-Reset", fmt.Sprintf("%d", limiterCtx.Reset))
		c.Next()
	}
}

// sseAuthMiddleware validates JWT OR API key from query param for SSE connections.
// EventSource cannot send custom headers, so auth must be via query param.
func sseAuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Try API key first (guest mode)
		apiKey := c.Query("api_key")
		envKey := os.Getenv("EMAIL_API_KEY")
		if apiKey != "" && envKey != "" && apiKey == envKey {
			c.Set("role", "guest")
			c.Next()
			return
		}
		// Fallback to JWT
		tokenStr := c.Query("token")
		if tokenStr == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Token or api_key required"})
			c.Abort()
			return
		}
		secret := os.Getenv("JWT_SECRET")
		if secret == "" {
			log.Fatal("JWT_SECRET is not set — refusing to serve SSE")
		}
		claims := &middleware.JWTClaims{}
		token, err := jwt.ParseWithClaims(tokenStr, claims, func(t *jwt.Token) (interface{}, error) {
			return []byte(secret), nil
		})
		if err != nil || !token.Valid {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid token"})
			c.Abort()
			return
		}
		c.Set("user_id", claims.UserID)
		c.Set("email", claims.Email)
		c.Set("role", claims.Role)
		c.Next()
	}
}

// getCORSOrigins reads allowed origins from env var CORS_ORIGINS (comma-separated).
func getCORSOrigins() []string {
	origins := os.Getenv("CORS_ORIGINS")
	if origins == "" {
		return []string{}
	}
	var result []string
	for _, o := range strings.Split(origins, ",") {
		o = strings.TrimSpace(o)
		if o != "" {
			result = append(result, o)
		}
	}
	return result
}

func SetupRouter() *gin.Engine {
	// SECURITY: Fail fast if JWT_SECRET not set
	if os.Getenv("JWT_SECRET") == "" {
		log.Fatal("JWT_SECRET environment variable is required. Generate one with: openssl rand -hex 32")
	}

	ginMode := os.Getenv("GIN_MODE")
	if ginMode == "" {
		ginMode = "release"
	}
	gin.SetMode(ginMode)
	r := gin.Default()
	// Header keamanan dipasang paling awal supaya berlaku untuk semua respons, termasuk 404
	// dan berkas statis yang disajikan dari biner.
	r.Use(SecurityHeaders())

	// CORS from environment variable (no hardcoded IPs)
	corsOrigins := getCORSOrigins()
	if len(corsOrigins) > 0 {
		r.Use(cors.New(cors.Config{
			AllowOrigins:     corsOrigins,
			AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
			AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Authorization", "X-Email-API-Key"},
			AllowCredentials: false,
			MaxAge:           12 * time.Hour,
		}))
	}

	// Rate limiters
	apiRate, _ := limiter.NewRateFromFormatted("60-M")
	delRate, _ := limiter.NewRateFromFormatted("20-M")
	loginRate, _ := limiter.NewRateFromFormatted("10-M")
	// One panel boot makes about ten calls and reactions are asynchronous, so the admin
	// group needs more headroom than a bare 30 per minute.
	adminRate, _ := limiter.NewRateFromFormatted("120-M")

	apiStore := memory.NewStore()
	delStore := memory.NewStore()
	loginStore := memory.NewStore()
	adminStore := memory.NewStore()

	loginLimiter := limiter.New(loginStore, loginRate)
	adminLimiter := limiter.New(adminStore, adminRate)
	apiLimiter := limiter.New(apiStore, apiRate)
	delLimiter := limiter.New(delStore, delRate)

	apiMW := ginLimiterMiddleware(apiLimiter)
	delMW := ginLimiterMiddleware(delLimiter)

	// Auth handler
	authHandler := handler.NewAuthHandler()

	// Health check (no rate limit, no auth)
	r.GET("/health", handlers.Health)

	// Public config endpoint (for frontend to read domains)
	r.GET("/api/config", web.ConfigHandler)

	// First-time admin seed (only works if no admin exists).
	// GET reports whether the first admin is still needed so the login page can
	// show the create-admin form without any authenticated call.
	r.GET("/api/setup", handlers.SetupStatus)
	r.POST("/api/setup", handlers.SeedAdmin)

	// Email receive via HTTP (Cloudflare Worker endpoint)
	// Auth: X-Email-API-Key header (no JWT needed — service-to-service)
	r.POST("/api/email/receive", handlers.ReceiveEmailViaHTTP)

	// Static frontend (embedded HTML/JS/CSS). Everything revalidates, because a cached
	// page from an earlier build would hide sections that the current scripts expect.
	staticHandler := http.FileServer(web.StaticFS())
	serveStatic := func(c *gin.Context) {
		c.Header("Cache-Control", "no-cache, must-revalidate")
		// The file server is rooted at the embedded directory, so the /app prefix must go.
		trimmed := strings.TrimPrefix(c.Request.URL.Path, "/app")
		if trimmed == "" {
			trimmed = "/"
		}
		req := c.Request.Clone(c.Request.Context())
		urlCopy := *req.URL
		urlCopy.Path = trimmed
		req.URL = &urlCopy
		staticHandler.ServeHTTP(c.Writer, req)
	}
	r.GET("/app", serveStatic)
	r.HEAD("/app", serveStatic)
	r.GET("/app/*filepath", serveStatic)
	r.HEAD("/app/*filepath", serveStatic)

	// Root redirect to app
	r.GET("/", func(c *gin.Context) {
		c.Redirect(http.StatusFound, "/app/")
	})

	// Admin panel shortcut. Deliberately not linked from the inbox UI: the operator types
	// /admin, and the panel still requires an admin JWT.
	r.GET("/admin", func(c *gin.Context) {
		c.Redirect(http.StatusFound, "/app/admin.html")
	})
	r.GET("/admin/", func(c *gin.Context) {
		c.Redirect(http.StatusFound, "/app/admin.html")
	})

	// Auth routes (public)
	loginMW := ginLimiterMiddleware(loginLimiter)
	r.POST("/api/auth/login", loginMW, authHandler.Login)

	// Public API routes (API key auth, no login required)
	publicAPI := r.Group("/api")
	publicAPI.Use(middleware.APIKeyMiddleware())
	{
		publicAPI.GET("/inbox/:email", apiMW, handlers.GetInbox)
		publicAPI.POST("/inbox", apiMW, handlers.CreateInboxAPI)
		publicAPI.GET("/inbox/:email/wait", apiMW, handlers.WaitForMessage)
		publicAPI.GET("/message/:id", apiMW, handlers.GetMessage)
		publicAPI.GET("/message/:id/attachments", apiMW, handlers.GetMessageAttachments)
		publicAPI.GET("/attachment/:id", apiMW, handlers.GetAttachment)
		publicAPI.DELETE("/inbox/:email", delMW, handlers.DeleteInbox)
		publicAPI.DELETE("/message/:id", delMW, handlers.DeleteMessage)
	}

	// Protected routes (require JWT authentication)
	protected := r.Group("/api")
	protected.Use(middleware.AuthMiddleware())
	{
		protected.GET("/auth/me", authHandler.GetCurrentUser)
	}

	// Admin routes (require admin role)
	admin := r.Group("/api/admin")
	adminMW := ginLimiterMiddleware(adminLimiter)
	admin.Use(middleware.AuthMiddleware(), middleware.AdminMiddleware(), adminMW)
	{
		admin.POST("/users", authHandler.Register)
		admin.GET("/users", authHandler.GetAllUsers)
		admin.PUT("/users/:id", authHandler.UpdateUser)
		admin.PUT("/users/:id/password", authHandler.UpdatePassword)
		admin.DELETE("/users/:id", authHandler.DeleteUser)

		// Naming rules for auto-generated inbox addresses
		admin.GET("/naming-rules", handlers.GetNamingRules)
		admin.PUT("/naming-rules", handlers.UpdateNamingRules)

		// Cloudflare control panel: profiles, domains, routing, Worker, tunnel, copies
		admin.GET("/cloudflare/status", handlers.CFStatus)
		admin.GET("/cloudflare/profiles", handlers.CFListProfiles)
		admin.POST("/cloudflare/profiles", handlers.CFCreateProfile)
		admin.PUT("/cloudflare/profiles/:id", handlers.CFUpdateProfile)
		admin.DELETE("/cloudflare/profiles/:id", handlers.CFDeleteProfile)
		admin.POST("/cloudflare/profiles/:id/activate", handlers.CFActivateProfile)
		admin.POST("/cloudflare/profiles/:id/deploy-worker", handlers.CFDeployWorker)
		admin.DELETE("/cloudflare/profiles/:id/worker", handlers.CFDeleteWorker)
		admin.GET("/cloudflare/domains", handlers.CFListDomains)
		admin.POST("/cloudflare/domains", handlers.CFAddDomain)
		admin.DELETE("/cloudflare/domains/:domain", handlers.CFDeleteDomain)
		admin.POST("/cloudflare/domains/:domain/routing", handlers.CFSetDomainRouting)
		admin.GET("/cloudflare/domains/:domain/check", handlers.CFDomainCheck)
		admin.POST("/cloudflare/domains/:domain/fix", handlers.CFDomainFix)
		admin.GET("/cloudflare/tunnel", handlers.CFTunnelStatus)
		admin.PUT("/cloudflare/tunnel", handlers.CFSetTunnel)
		admin.POST("/cloudflare/tunnel/create", handlers.CFCreateTunnel)
		admin.POST("/cloudflare/tunnel/cname", handlers.CFTunnelCNAME)
		admin.POST("/cloudflare/tunnel/ingress", handlers.CFTunnelIngress)
		admin.GET("/cloudflare/copies", handlers.CFGetCopies)
		admin.PUT("/cloudflare/copies", handlers.CFSetCopies)
		admin.POST("/cloudflare/import", handlers.CFImport)

		// Root helper panel: local facts plus actions executed by the root helper via file queue
		admin.GET("/system/status", handlers.SystemStatus)
		admin.POST("/system/action", handlers.SystemAction)
	}

	// SSE route - auth via query param (EventSource cannot send custom headers)
	r.GET("/sse/:email", sseAuthMiddleware(), SSEHandler)

	return r
}

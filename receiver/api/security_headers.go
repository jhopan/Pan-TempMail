package api

import "github.com/gin-gonic/gin"

// contentSecurityPolicy mengunci UI agar hanya memuat sumber sendiri dan tidak bisa
// di-frame. 'unsafe-inline' untuk script dan style wajib karena halaman membawa
// <style> dan <script> inline; memperketatnya nanti berarti memakai nonce.
const contentSecurityPolicy = `default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'`

// SecurityHeaders sets the response headers that keep the UI from being framed, sniffed
// as another type, or loaded from a foreign origin.
func SecurityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Content-Security-Policy", contentSecurityPolicy)
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Referrer-Policy", "no-referrer")
		c.Header("Permissions-Policy", "geolocation=(), microphone=(), camera=()")
		c.Header("Cross-Origin-Opener-Policy", "same-origin")
		c.Next()
	}
}

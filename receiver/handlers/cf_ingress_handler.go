package handlers

import (
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

var (
	cfIngressHostPattern = regexp.MustCompile(`^[a-z0-9.-]+$`)
	cfIngressPortPattern = regexp.MustCompile(`^[0-9]+$`)
)

// CFTunnelIngress points the tunnel's public hostname at this server.
// POST /api/admin/cloudflare/tunnel/ingress  body {"web_host"?:string,"port"?:string}
//
// The remote configuration is read first, so every rule for another hostname and the
// catch-all survive the write instead of being replaced by this one rule.
func CFTunnelIngress(c *gin.Context) {
	var req struct {
		WebHost string `json:"web_host"`
		Port    string `json:"port"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		cfFail(c, http.StatusBadRequest, "Body tidak valid", err)
		return
	}
	db := cfDB()
	_, tunnelID, storedHost := cfTunnelSettings(db)
	if tunnelID == "" {
		cfFail(c, http.StatusBadRequest, "ID tunnel belum ada, buat atau isi ID tunnel dulu di bagian Tunnel", nil)
		return
	}
	webHost := strings.TrimSpace(req.WebHost)
	if webHost == "" {
		webHost = storedHost
	}
	if webHost == "" {
		cfFail(c, http.StatusBadRequest, "Web host tunnel belum diset, isi dulu di bagian Tunnel", nil)
		return
	}
	if !cfIngressHostPattern.MatchString(webHost) {
		cfFail(c, http.StatusBadRequest, "Web host tidak valid: pakai huruf kecil, angka, titik, dan tanda hubung saja", nil)
		return
	}
	port := strings.TrimSpace(req.Port)
	if port == "" {
		port = strings.TrimSpace(os.Getenv("PORT"))
		if port == "" {
			port = "8080"
		}
	}
	number, err := strconv.Atoi(port)
	if !cfIngressPortPattern.MatchString(port) || err != nil || number < 1 || number > 65535 {
		cfFail(c, http.StatusBadRequest, "Port tidak valid: isi angka 1-65535", nil)
		return
	}

	// The host's zone owner is the profile that can act on the hostname; without one the
	// active profile is the same choice the rest of the tunnel section makes.
	owner := cfProfileForHost(db, webHost)
	profile, client, err := cfResolve(db, owner)
	if err != nil && owner != "" {
		profile, client, err = cfResolve(db, "")
	}
	if err != nil {
		cfFail(c, http.StatusBadRequest, "Profil Cloudflare untuk zone "+webHost+" tidak siap dipakai (butuh API token)", err)
		return
	}

	service := "http://127.0.0.1:" + strconv.Itoa(number)
	ingress, err := client.SetTunnelIngress(profile.AccountID, tunnelID, webHost, service)
	if err != nil {
		cfFail(c, http.StatusBadGateway, "Cloudflare menolak konfigurasi ingress tunnel", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"tunnel_id": tunnelID,
		"web_host":  webHost,
		"service":   service,
		"ingress":   ingress,
	})
}

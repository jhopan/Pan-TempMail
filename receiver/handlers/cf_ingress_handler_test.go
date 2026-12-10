package handlers_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"receiver/database"
	"receiver/handlers"
	"receiver/middleware"
	"receiver/repository"

	"github.com/gin-gonic/gin"
)

// ingressStub is a Cloudflare API stand-in for the tunnel ingress tests. It serves the tunnel
// configuration endpoints and counts writes, so a rejected request can be proven read-only.
type ingressStub struct {
	mu       sync.Mutex
	ingress  []map[string]any
	putError string
	putCount int
}

func newIngressStub() *ingressStub {
	return &ingressStub{ingress: []map[string]any{}}
}

func (s *ingressStub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()

	write := func(status int, payload any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(payload)
	}
	ok := func(result any) {
		write(http.StatusOK, map[string]any{"success": true, "errors": []any{}, "result": result})
	}
	denied := func(status, code int, message string) {
		write(status, map[string]any{
			"success": false,
			"errors":  []any{map[string]any{"code": code, "message": message}},
			"result":  nil,
		})
	}
	configuration := func() map[string]any {
		return map[string]any{"config": map[string]any{"ingress": s.ingress}}
	}

	path := r.URL.Path
	switch {
	case path == "/accounts/"+testAccountID && r.Method == http.MethodGet:
		ok(map[string]any{"id": testAccountID, "name": "Adelian Store"})
	case strings.HasPrefix(path, "/accounts/") && strings.HasSuffix(path, "/configurations"):
		switch r.Method {
		case http.MethodGet:
			ok(configuration())
		case http.MethodPut:
			if s.putError != "" {
				denied(http.StatusBadRequest, 1000, s.putError)
				return
			}
			var body struct {
				Config struct {
					Ingress []map[string]any `json:"ingress"`
				} `json:"config"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				denied(http.StatusBadRequest, 1000, "bad ingress body: "+err.Error())
				return
			}
			s.ingress = body.Config.Ingress
			s.putCount++
			ok(configuration())
		default:
			denied(http.StatusNotFound, 7003, "unhandled configurations route "+r.Method+" "+path)
		}
	default:
		denied(http.StatusNotFound, 7003, "unhandled stub route "+r.Method+" "+path)
	}
}

func (s *ingressStub) start(t *testing.T) {
	t.Helper()
	server := httptest.NewServer(s)
	t.Cleanup(server.Close)
	t.Setenv("CLOUDFLARE_API_BASE", server.URL)
}

func (s *ingressStub) setIngress(rules ...map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ingress = rules
}

func (s *ingressStub) ingressRules() []map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]map[string]any(nil), s.ingress...)
}

func (s *ingressStub) puts() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.putCount
}

func ingressRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	admin := r.Group("/api/admin")
	admin.Use(middleware.AuthMiddleware(), middleware.AdminMiddleware())
	{
		// Rute yang dipakai setup: profil aktif perlu ada supaya handler menemukan token.
		admin.POST("/cloudflare/profiles", handlers.CFCreateProfile)
		admin.POST("/cloudflare/tunnel/ingress", handlers.CFTunnelIngress)
	}
	return r
}

// setupIngress registers one active profile and stores the tunnel id plus web host, so a request
// without a web_host exercises the stored default.
func setupIngress(t *testing.T, stub *ingressStub) *gin.Engine {
	t.Helper()
	resetCF(t)
	// Uji lain di paket ini (mis. TestSystemStatus) mengasumsikan DB bersih, jadi bersihkan
	// lagi setelah setiap uji ingress selesai.
	t.Cleanup(func() { resetCF(t) })
	stub.start(t)
	t.Setenv("PORT", "8099")
	r := ingressRouter()
	if code, body := createProfile(t, r, "cf-a", true); code != http.StatusCreated {
		t.Fatalf("setup profile: %d %s", code, body)
	}
	db := database.Conn()
	if err := repository.SetSetting(db, "cf_tunnel_id", "tunnel-id-1"); err != nil {
		t.Fatalf("set tunnel id: %v", err)
	}
	if err := repository.SetSetting(db, repository.SettingTunnelWebHost, testWebHost); err != nil {
		t.Fatalf("set web host: %v", err)
	}
	return r
}

type ingressRuleJSON struct {
	Hostname string `json:"hostname"`
	Service  string `json:"service"`
}

type ingressResponseJSON struct {
	TunnelID string            `json:"tunnel_id"`
	WebHost  string            `json:"web_host"`
	Service  string            `json:"service"`
	Ingress  []ingressRuleJSON `json:"ingress"`
}

type ingressErrorJSON struct {
	Error  string `json:"error"`
	Detail string `json:"detail"`
}

func postIngress(t *testing.T, r *gin.Engine, body string) (int, string) {
	t.Helper()
	return doJSON(t, r, http.MethodPost, "/api/admin/cloudflare/tunnel/ingress", "admin", body)
}

func TestCFTunnelIngressSetsHostOnEmptyConfig(t *testing.T) {
	stub := newIngressStub()
	r := setupIngress(t, stub)

	code, body := postIngress(t, r, `{}`)
	if code != http.StatusOK {
		t.Fatalf("status %d, ingin 200: %s", code, body)
	}
	var out ingressResponseJSON
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("decode response: %v (%s)", err, body)
	}
	if out.TunnelID != "tunnel-id-1" || out.WebHost != testWebHost || out.Service != "http://127.0.0.1:8099" {
		t.Fatalf("response = %+v", out)
	}
	if len(out.Ingress) != 2 {
		t.Fatalf("ingress = %+v, ingin hostname + catch-all", out.Ingress)
	}
	if out.Ingress[0].Hostname != testWebHost || out.Ingress[0].Service != "http://127.0.0.1:8099" {
		t.Fatalf("rule pertama = %+v", out.Ingress[0])
	}
	if out.Ingress[1].Hostname != "" || out.Ingress[1].Service != "http_status:404" {
		t.Fatalf("catch-all = %+v", out.Ingress[1])
	}
	stored := stub.ingressRules()
	if len(stored) != 2 {
		t.Fatalf("stored ingress = %+v", stored)
	}
	if got, _ := stored[0]["hostname"].(string); got != testWebHost {
		t.Fatalf("stored hostname = %q", got)
	}
	if got, _ := stored[1]["hostname"].(string); got != "" {
		t.Fatalf("stored catch-all hostname = %q", got)
	}
}

func TestCFTunnelIngressReplacesRuleAndKeepsOthers(t *testing.T) {
	stub := newIngressStub()
	stub.setIngress(
		map[string]any{"hostname": "other.example.invalid", "service": "http://10.0.0.5:9000"},
		map[string]any{"hostname": testWebHost, "service": "http://127.0.0.1:1"},
		map[string]any{"service": "http_status:404"},
	)
	r := setupIngress(t, stub)

	code, body := postIngress(t, r, `{"web_host":"`+testWebHost+`","port":"8123"}`)
	if code != http.StatusOK {
		t.Fatalf("status %d, ingin 200: %s", code, body)
	}
	var out ingressResponseJSON
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("decode response: %v (%s)", err, body)
	}
	if len(out.Ingress) != 3 {
		t.Fatalf("ingress = %+v, ingin 3 rule", out.Ingress)
	}
	if out.Ingress[0].Hostname != "other.example.invalid" || out.Ingress[0].Service != "http://10.0.0.5:9000" {
		t.Fatalf("rule lain berubah: %+v", out.Ingress[0])
	}
	if out.Ingress[1].Hostname != testWebHost || out.Ingress[1].Service != "http://127.0.0.1:8123" {
		t.Fatalf("rule tidak diganti di posisinya: %+v", out.Ingress[1])
	}
	if out.Ingress[2].Hostname != "" || out.Ingress[2].Service != "http_status:404" {
		t.Fatalf("catch-all berubah: %+v", out.Ingress[2])
	}
}

func TestCFTunnelIngressRejectsInvalidInput(t *testing.T) {
	cases := []struct{ name, body string }{
		{"port out of range", `{"web_host":"` + testWebHost + `","port":"70000"}`},
		{"port not digits", `{"web_host":"` + testWebHost + `","port":"80a"}`},
		{"hostname with scheme", `{"web_host":"https://` + testWebHost + `"}`},
		{"hostname uppercase", `{"web_host":"Mail.Example.Invalid"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stub := newIngressStub()
			r := setupIngress(t, stub)
			code, body := postIngress(t, r, tc.body)
			if code != http.StatusBadRequest {
				t.Fatalf("status %d, ingin 400: %s", code, body)
			}
			var out ingressErrorJSON
			if err := json.Unmarshal([]byte(body), &out); err != nil {
				t.Fatalf("decode response: %v (%s)", err, body)
			}
			if out.Error == "" {
				t.Fatalf("pesan error kosong: %s", body)
			}
			if stub.puts() != 0 {
				t.Fatalf("input tidak valid masih menulis ke Cloudflare")
			}
		})
	}
}

func TestCFTunnelIngressRejectsMissingTunnelID(t *testing.T) {
	stub := newIngressStub()
	r := setupIngress(t, stub)
	if _, err := database.Conn().Exec("DELETE FROM settings WHERE key = ?", "cf_tunnel_id"); err != nil {
		t.Fatalf("clear tunnel id: %v", err)
	}

	code, body := postIngress(t, r, `{"web_host":"`+testWebHost+`"}`)
	if code != http.StatusBadRequest {
		t.Fatalf("status %d, ingin 400: %s", code, body)
	}
	var out ingressErrorJSON
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("decode response: %v (%s)", err, body)
	}
	if !strings.Contains(out.Error, "tunnel") {
		t.Fatalf("pesan tidak menyebut tunnel: %q", out.Error)
	}
	if stub.puts() != 0 {
		t.Fatalf("tunnel id kosong masih menulis ke Cloudflare")
	}
}

func TestCFTunnelIngressForwardsCloudflareError(t *testing.T) {
	stub := newIngressStub()
	r := setupIngress(t, stub)
	stub.mu.Lock()
	stub.putError = "config ingress tidak valid"
	stub.mu.Unlock()

	code, body := postIngress(t, r, `{"web_host":"`+testWebHost+`"}`)
	if code != http.StatusBadGateway {
		t.Fatalf("status %d, ingin 502: %s", code, body)
	}
	var out ingressErrorJSON
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("decode response: %v (%s)", err, body)
	}
	if !strings.Contains(out.Detail, "config ingress tidak valid") {
		t.Fatalf("detail = %q, ingin pesan Cloudflare", out.Detail)
	}
}

// Aturan tunnel yang tidak kita kelola, mis. originRequest, tidak boleh hilang saat menulis:
// konfigurasi operator bisa memuat field per-aturan yang tidak dikelola aplikasi ini.
func TestCFTunnelIngressPreservesUnknownRuleFields(t *testing.T) {
	stub := newIngressStub()
	stub.ingress = []map[string]any{
		{"hostname": "lain.example.tld", "service": "http://127.0.0.1:9000", "originRequest": map[string]any{"noTLSVerify": true}},
		{"service": "http_status:404"},
	}
	r := setupIngress(t, stub)

	code, body := postIngress(t, r, `{"web_host":"mail.example.tld"}`)
	if code != http.StatusOK {
		t.Fatalf("status %d, ingin 200: %s", code, body)
	}

	stub.mu.Lock()
	defer stub.mu.Unlock()
	var kept map[string]any
	for _, rule := range stub.ingress {
		if rule["hostname"] == "lain.example.tld" {
			kept = rule
		}
	}
	if kept == nil {
		t.Fatalf("aturan hostname lain hilang: %+v", stub.ingress)
	}
	if _, ok := kept["originRequest"]; !ok {
		t.Fatalf("field originRequest ikut terhapus: %+v", kept)
	}
	if last := stub.ingress[len(stub.ingress)-1]; last["hostname"] != nil {
		t.Fatalf("catch-all tidak di akhir: %+v", stub.ingress)
	}
}

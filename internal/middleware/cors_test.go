package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"yukinoticer/internal/config"
)

func TestCORSMiddleware(t *testing.T) {
	mgr := NewCORSManager(config.CORSConfig{
		Enabled:           true,
		ApplyToAdmin:      true,
		ApplyToWebhook:    true,
		StrictOriginCheck: true,
		AllowedOrigins:    []string{"https://console.example.com", "https://*.sub.example.com"},
		AllowedMethods:    []string{"GET", "POST", "OPTIONS"},
		AllowedHeaders:    []string{"Content-Type", "Authorization"},
		AllowCredentials:  true,
		MaxAgeSec:         600,
	})

	okHandler := mgr.Middleware("admin")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// 1. Exact origin preflight
	req := httptest.NewRequest(http.MethodOptions, "/api/routes", nil)
	req.Header.Set("Origin", "https://console.example.com")
	req.Header.Set("Access-Control-Request-Method", "POST")
	rec := httptest.NewRecorder()
	okHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://console.example.com" {
		t.Fatalf("unexpected ACAO: %q", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Fatalf("expected credentials=true, got %q", got)
	}

	// 2. Wildcard subdomain allowed
	req = httptest.NewRequest(http.MethodGet, "/api/routes", nil)
	req.Header.Set("Origin", "https://app.sub.example.com")
	rec = httptest.NewRecorder()
	okHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for wildcard subdomain, got %d", rec.Code)
	}

	// 3. Disallowed origin blocked when StrictOriginCheck=true
	req = httptest.NewRequest(http.MethodGet, "/api/routes", nil)
	req.Header.Set("Origin", "https://evil.example.org")
	rec = httptest.NewRecorder()
	okHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for disallowed origin, got %d", rec.Code)
	}

	// 4. Hot-update to '*' with AllowCredentials echoes exact origin (never '*')
	mgr.Update(config.CORSConfig{
		Enabled:           true,
		ApplyToAdmin:      true,
		ApplyToWebhook:    true,
		StrictOriginCheck: true,
		AllowedOrigins:    []string{"*"},
		AllowedMethods:    []string{"GET"},
		AllowCredentials:  true,
	})
	req = httptest.NewRequest(http.MethodGet, "/api/routes", nil)
	req.Header.Set("Origin", "https://anywhere.dev")
	rec = httptest.NewRecorder()
	okHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 after hot-update, got %d", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://anywhere.dev" {
		t.Fatalf("expected echoed origin, got %q", got)
	}

	// 5. Same-origin request always passes even under strict_origin_check with empty allowlist
	mgr.Update(config.CORSConfig{
		Enabled:           true,
		ApplyToAdmin:      true,
		StrictOriginCheck: true,
		AllowedOrigins:    []string{},
	})
	req = httptest.NewRequest(http.MethodGet, "/api/routes", nil)
	req.Host = "127.0.0.1:8080"
	req.Header.Set("Origin", "http://127.0.0.1:8080")
	rec = httptest.NewRecorder()
	okHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected same-origin request to pass under strict CORS, got %d", rec.Code)
	}
}

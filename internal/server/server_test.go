package server

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"yukinoticer/internal/config"
	"yukinoticer/internal/db"
	"yukinoticer/internal/middleware"
	"yukinoticer/internal/onebot"
	"yukinoticer/internal/renderer"
	"yukinoticer/internal/webhook"
	webui "yukinoticer/web"
)

func TestSharedAndIsolatedWebhookPorts(t *testing.T) {
	ctx := context.Background()
	cfg := config.Default()
	cfg.Database.Driver = "sqlite"
	cfg.Database.DSN = filepath.Join(t.TempDir(), "srv.db")
	store, err := db.Open(cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateRoute(ctx, &db.Route{
		Code:        "r1",
		Path:        "p1",
		Token:       "tok1",
		VerifyToken: "join",
		Users:       []string{"10001"},
		Groups:      []string{},
		DMView:      true,
		Enabled:     true,
	}); err != nil {
		t.Fatal(err)
	}

	ob := onebot.NewManager(store, nil, 2*time.Second)
	defer ob.Shutdown()
	disp := webhook.NewDispatcher(store, ob, renderer.NewCardRenderer(""), cfg.Worker, nil)
	disp.Start()
	defer disp.Shutdown(context.Background())

	corsMgr := middleware.NewCORSManager(cfg.CORS)
	whHandler := webhook.NewHandler(store, disp, middleware.NewRateLimiter(), 1<<20)
	mgr := NewManager(cfg, store, corsMgr, whHandler, nil)

	adminStub := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	primary := mgr.BuildPrimaryHandler(adminStub, ob.HandleWSServer, ob.HandleHTTPPost, NewSPAHandler(""))
	webhookOnly := mgr.BuildWebhookOnlyHandler()

	// 1. Primary serves both /api and /webhook when shared=true
	rec := httptest.NewRecorder()
	primary.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/public/site", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("primary /api expected 200, got %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	primary.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/webhook/p1?token=tok1", bytes.NewBufferString(`{"k":"v"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("primary /webhook expected 200, got %d", rec.Code)
	}

	// 2. Webhook-only serves /webhook and rejects /api and /
	rec = httptest.NewRecorder()
	webhookOnly.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/webhook/p1?token=tok1", bytes.NewBufferString(`{"k":"v"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("webhook-only /webhook expected 200, got %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	webhookOnly.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/public/site", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("webhook-only /api expected 404, got %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	webhookOnly.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("webhook-only / expected 404, got %d", rec.Code)
	}

	// 3. Toggle share_webhook_on_admin=false -> primary blocks /webhook, webhook-only still works
	if err := mgr.SetShareWebhookOnAdmin(ctx, false); err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	primary.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/webhook/p1?token=tok1", bytes.NewBufferString(`{"k":"v"}`)))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("primary /webhook with share=false expected 404, got %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	webhookOnly.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/webhook/p1?token=tok1", bytes.NewBufferString(`{"k":"v"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("webhook-only /webhook expected 200 after primary disabled, got %d", rec.Code)
	}
}

func TestEmbeddedSPAHandler(t *testing.T) {
	h := NewSPAHandlerWithFS("", "", webui.DistFS())

	// Root index.html
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `<div id="root">`) {
		t.Fatalf("expected embedded index.html, got code=%d body=%s", rec.Code, rec.Body.String())
	}

	// Client-side SPA route fallback
	for _, spaPath := range []string{"/login", "/setup", "/routes", "/admin/settings"} {
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, spaPath, nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `<div id="root">`) {
			t.Fatalf("expected SPA fallback for %s, got code=%d", spaPath, rec.Code)
		}
	}

	// Static asset
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/favicon.svg", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Type"), "svg") {
		t.Fatalf("expected favicon.svg with svg content-type, got code=%d ct=%q", rec.Code, rec.Header().Get("Content-Type"))
	}

	// Wallpaper asset
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/wallpapers/default-auth.jpg", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Type"), "image") {
		t.Fatalf("expected wallpaper image, got code=%d ct=%q", rec.Code, rec.Header().Get("Content-Type"))
	}

	// API / backend prefixes must never return index.html
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/unknown", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for /api/unknown, got %d", rec.Code)
	}
}

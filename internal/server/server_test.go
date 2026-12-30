package server

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"yukinoticer/internal/config"
	"yukinoticer/internal/db"
	"yukinoticer/internal/middleware"
	"yukinoticer/internal/onebot"
	"yukinoticer/internal/renderer"
	"yukinoticer/internal/settings"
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
	policies, err := settings.New(ctx, store)
	if err != nil {
		t.Fatal(err)
	}
	disp := webhook.NewDispatcher(store, ob, renderer.NewCardRenderer(""), cfg.Worker, policies, nil)
	disp.Start()
	defer disp.Shutdown(context.Background())

	corsMgr := middleware.NewCORSManager(cfg.CORS)
	whHandler := webhook.NewHandler(store, disp, middleware.NewRateLimiter(), 1<<20)
	mgr := NewManager(cfg, store, corsMgr, whHandler, nil)
	if enabled, source := mgr.ShareWebhookStatus(); !enabled || source != "config" {
		t.Fatalf("initial source: %s", source)
	}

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
	if enabled, source := mgr.ShareWebhookStatus(); enabled || source != "database" {
		t.Fatalf("saved source: %s", source)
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

func TestWebhookSharingDeploymentLock(t *testing.T) {
	ctx := t.Context()
	cfg := config.Default()
	cfg.Database.DSN = ":memory:"
	store, err := db.Open(cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.SetSystemConfig(ctx, ShareWebhookConfigKey, "true"); err != nil {
		t.Fatal(err)
	}
	for _, cli := range []bool{false, true} {
		cfg.Server.ShareWebhookCLI = cli
		cfg.Server.ShareWebhookOnAdmin = !cli
		cfg.Server.ForceDisableAdminWebhook = !cli
		mgr := NewManager(cfg, store, nil, nil, nil)
		wantSource := "forced"
		if cli {
			wantSource = "cli"
		}
		if _, source := mgr.ShareWebhookStatus(); source != wantSource {
			t.Errorf("source = %s, want %s", source, wantSource)
		}
		if mgr.ShareWebhookOnAdmin() || !mgr.ShareWebhookLocked() {
			t.Fatal("stored true bypassed lock")
		}
		if err := mgr.SetShareWebhookOnAdmin(ctx, true); err == nil {
			t.Fatal("API bypassed lock")
		}
	}
	cfg.Server.ShareWebhookCLI = false
	if !NewManager(cfg, store, nil, nil, nil).ShareWebhookOnAdmin() {
		t.Fatal("stored value was not preserved")
	}
}

func TestEmbeddedSPAHandler(t *testing.T) {
	ui := webui.DistFS()
	if ui == nil {
		if _, err := os.Stat("../../web/ui.zip"); !os.IsNotExist(err) {
			t.Fatalf("WebUI archive exists but could not be opened: %v", err)
		}
		t.Skip("source-only checkout; CI runs this test again after building the UI")
	}
	h := NewSPAHandlerWithFS("", "", ui)

	// Root index.html
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `<div id="root">`) {
		t.Fatalf("expected embedded index.html, got code=%d body=%s", rec.Code, rec.Body.String())
	}

	// A shell without its JS/CSS is not a working WebUI.
	assets := regexp.MustCompile(`(?:src|href)="(/assets/[^"?]+[.](?:js|css))"`).FindAllStringSubmatch(rec.Body.String(), -1)
	seen := map[string]bool{}
	for _, match := range assets {
		asset := httptest.NewRecorder()
		h.ServeHTTP(asset, httptest.NewRequest(http.MethodGet, match[1], nil))
		if asset.Code != http.StatusOK || asset.Body.Len() == 0 || strings.Contains(asset.Header().Get("Content-Type"), "text/html") {
			t.Fatalf("cannot load %s", match[1])
		}
		seen[filepath.Ext(match[1])] = true
	}
	if !seen[".js"] || !seen[".css"] {
		t.Fatalf("missing WebUI entry assets: %v", assets)
	}
	missing := httptest.NewRecorder()
	h.ServeHTTP(missing, httptest.NewRequest(http.MethodGet, "/assets/stale.js", nil))
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing asset returned %d", missing.Code)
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

func TestSourceOnlySPA(t *testing.T) {
	h := NewSPAHandlerWithFS("", "", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "pnpm --dir web run build") {
		t.Fatal("missing instructions for source-only checkout")
	}
}

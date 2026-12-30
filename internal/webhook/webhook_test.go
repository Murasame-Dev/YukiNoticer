package webhook

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"yukinoticer/internal/config"
	"yukinoticer/internal/db"
	"yukinoticer/internal/middleware"
	"yukinoticer/internal/onebot"
	"yukinoticer/internal/renderer"
	"yukinoticer/internal/settings"
)

func TestRetryDelayCap(t *testing.T) {
	for attempt, want := range map[int]time.Duration{1: time.Second, 2: 2 * time.Second, 7: 64 * time.Second, 8: 2 * time.Minute, 1000: 2 * time.Minute} {
		if got := retryDelay(1000, attempt); got != want {
			t.Errorf("attempt %d: got %s, want %s", attempt, got, want)
		}
	}
}

func TestWebhookPipeline(t *testing.T) {
	ctx := context.Background()
	cfg := config.Default()
	cfg.Database.Driver = "sqlite"
	cfg.Database.DSN = filepath.Join(t.TempDir(), "wh.db")
	store, err := db.Open(cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}

	ob := onebot.NewManager(store, nil, 2*time.Second)
	defer ob.Shutdown()
	cards := renderer.NewCardRenderer("")
	policies, err := settings.New(ctx, store)
	if err != nil {
		t.Fatal(err)
	}
	disp := NewDispatcher(store, ob, cards, config.WorkerConfig{Concurrency: 2}, policies, nil)
	disp.Start()
	defer disp.Shutdown(context.Background())

	h := NewHandler(store, disp, middleware.NewRateLimiter(), 1<<20)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /webhook/{path}", h.HandleWebhook)

	rl := "2,1"
	route := &db.Route{
		Code:             "ci-hook",
		Path:             "ci-path",
		Token:            "my-token",
		VerifyToken:      "join",
		Users:            []string{"10001"},
		Groups:           []string{},
		Domains:          []string{"hooks.example.com"},
		DMView:           false,
		RateLimit:        &rl,
		AllowedTemplates: []string{"alert"},
		ForceTemplate:    true,
		Enabled:          true,
	}
	if err := store.CreateRoute(ctx, route); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateTemplate(ctx, &db.MessageTemplate{
		Name:    "alert",
		Content: "[{_code}] {msg}",
	}); err != nil {
		t.Fatal(err)
	}

	// Blocked domain
	req := httptest.NewRequest(http.MethodPost, "/webhook/ci-path?token=my-token", bytes.NewBufferString(`{"_template":"alert","msg":"hi"}`))
	req.Host = "bad.example.org"
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for blocked domain, got %d", rec.Code)
	}

	// Valid request (2nd hit against rate limit 2/min)
	req = httptest.NewRequest(http.MethodPost, "/webhook/ci-path?token=my-token", bytes.NewBufferString(`{"_template":"alert","msg":"hi"}`))
	req.Host = "hooks.example.com"
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid webhook, got %d body=%s", rec.Code, rec.Body.String())
	}

	// Rate limited (3rd hit)
	req = httptest.NewRequest(http.MethodPost, "/webhook/ci-path?token=my-token", bytes.NewBufferString(`{"_template":"alert","msg":"hi"}`))
	req.Host = "hooks.example.com"
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 rate limit, got %d", rec.Code)
	}

	// Enable secure_mode -> returns 503 on unknown route
	_ = store.SetSystemConfig(ctx, "secure_mode", "true")
	req = httptest.NewRequest(http.MethodPost, "/webhook/nonexistent", bytes.NewBufferString(`{}`))
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 in secure_mode, got %d", rec.Code)
	}

	// Trusted proxy CIDR validation
	rSpoof := httptest.NewRequest(http.MethodPost, "/", nil)
	rSpoof.RemoteAddr = "1.2.3.4:1234"
	rSpoof.Header.Set("X-Forwarded-For", "9.9.9.9")
	if got := ExtractClientIPWithTrust(rSpoof, true, []string{"127.0.0.1/8", "10.0.0.0/8"}); got != "1.2.3.4" {
		t.Fatalf("untrusted proxy spoofed IP! got %q", got)
	}
	rTrusted := httptest.NewRequest(http.MethodPost, "/", nil)
	rTrusted.RemoteAddr = "10.0.0.5:4321"
	rTrusted.Header.Set("X-Forwarded-For", "203.0.113.7, 10.0.0.5")
	if got := ExtractClientIPWithTrust(rTrusted, true, []string{"10.0.0.0/8"}); got != "203.0.113.7" {
		t.Fatalf("expected trusted XFF IP, got %q", got)
	}
}

package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"yukinoticer/internal/config"
)

func TestSiteAndPasskeyUseBuiltinDefaultsWithoutLegacyFallback(t *testing.T) {
	api, store, _, _ := newTestAdminAPI(t)
	ctx := context.Background()
	api.cfg.Brand.SiteName = "Legacy site"
	api.cfg.Brand.LogoURL = "https://legacy.example/logo.png"
	api.cfg.Auth.Passkey.Enabled = false
	api.cfg.Auth.Passkey.RPID = "legacy.example"
	if err := store.DeleteSystemConfig(ctx, passkeyConfigKey); err != nil {
		t.Fatal(err)
	}
	if got := api.loadPasskeyConfig(ctx); !reflect.DeepEqual(got, config.Default().Auth.Passkey) {
		t.Fatalf("unexpected Passkey defaults: %+v", got)
	}
	if err := store.DeleteSystemConfig(ctx, "site_name"); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	api.handleUpdateSiteSettings(rec, httptest.NewRequest(http.MethodPut, "/api/settings/site", strings.NewReader(`{"logoUrl":"","allowRegistration":true}`)))
	var site struct {
		SiteName          string `json:"siteName"`
		LogoURL           string `json:"logoUrl"`
		AllowRegistration bool   `json:"allowRegistration"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &site); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusOK || site.SiteName != config.Default().Brand.SiteName || site.LogoURL != "/brand-logo.svg" || !site.AllowRegistration {
		t.Fatalf("unexpected site response: %d %s", rec.Code, rec.Body.String())
	}
}

func TestSettingsWriteErrorsAndSiteRollback(t *testing.T) {
	api, store, _, _ := newTestAdminAPI(t)
	ctx := context.Background()
	if err := store.SetSystemConfig(ctx, "site_allow_registration", "false"); err != nil {
		t.Fatal(err)
	}
	// Reject only the later site write so a non-transactional update would leak the registration change.
	if _, err := store.Exec(ctx, `CREATE TRIGGER reject_settings BEFORE INSERT ON webhook_system_config
		WHEN NEW."key" IN ('site_name', 'site_logo_url', 'auth_wallpapers_meta')
		BEGIN SELECT RAISE(ABORT, 'test write failure'); END`); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path    string
		handler http.HandlerFunc
		body    string
	}{
		{"site", api.handleUpdateSiteSettings, `{"siteName":"changed","allowRegistration":true}`},
		{"wallpapers", api.handleUpdateWallpapers, `{"intervalSeconds":20}`},
		{"wallpapers/reset", api.handleResetWallpapers, ""},
		{"brand/reset", api.handleResetBrandLogo, ""},
	} {
		rec := httptest.NewRecorder()
		tc.handler(rec, httptest.NewRequest(http.MethodPost, "/api/settings/"+tc.path, strings.NewReader(tc.body)))
		if rec.Code != http.StatusInternalServerError {
			t.Errorf("%s: got %d, want write error: %s", tc.path, rec.Code, rec.Body.String())
		}
	}
	if got, err := store.GetSystemConfig(ctx, "site_allow_registration"); err != nil || got != "false" {
		t.Fatalf("failed update changed registration settings: %q, %v", got, err)
	}
}

func TestCorruptPasskeySettingsFailClosed(t *testing.T) {
	api, store, _, _ := newTestAdminAPI(t)
	for _, raw := range []string{"", "null", `{`, `{"enabled":true,"rp_origins":123}`, `{"enabled":true,"user_verification":"bad"}`} {
		if err := store.SetSystemConfig(context.Background(), passkeyConfigKey, raw); err != nil {
			t.Fatal(err)
		}
		login := httptest.NewRecorder()
		api.handlePasskeyLoginOptions(login, httptest.NewRequest(http.MethodPost, "/api/auth/passkey/login/options", nil))
		if login.Code != http.StatusForbidden {
			t.Errorf("%q: login returned %d, want disabled", raw, login.Code)
		}
		settings := httptest.NewRecorder()
		api.handleGetPasskeySettings(settings, httptest.NewRequest(http.MethodGet, "/api/settings/auth/passkey", nil))
		if settings.Code != http.StatusInternalServerError {
			t.Errorf("%q: settings returned %d, want read error", raw, settings.Code)
		}
	}
}

func TestLoadStoredCORSOnlyAppliesValidPolicy(t *testing.T) {
	api, store, _, _ := newTestAdminAPI(t)
	ctx := context.Background()
	if err := store.DeleteSystemConfig(ctx, corsConfigKey); err != nil {
		t.Fatal(err)
	}
	before := api.cors.Get()
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := LoadStoredCORS(canceled, store, api.cors); err == nil {
		t.Fatal("expected CORS read failure")
	}
	if err := LoadStoredCORS(ctx, store, api.cors); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{"", "null", `{`, `{"enabled":false,"allowed_origins":42}`} {
		if err := store.SetSystemConfig(ctx, corsConfigKey, raw); err != nil {
			t.Fatal(err)
		}
		if err := LoadStoredCORS(ctx, store, api.cors); err == nil {
			t.Errorf("expected invalid CORS policy %q to fail", raw)
		}
	}
	if !reflect.DeepEqual(before, api.cors.Get()) {
		t.Fatal("missing or invalid settings replaced the active policy")
	}
	if err := store.SetSystemConfig(ctx, corsConfigKey, `{"enabled":true,"allowed_origins":["https://example.org"]}`); err != nil {
		t.Fatal(err)
	}
	if err := LoadStoredCORS(ctx, store, api.cors); err != nil {
		t.Fatal(err)
	}
	if got := api.cors.Get(); !got.Enabled || !reflect.DeepEqual(got.AllowedOrigins, []string{"https://example.org"}) {
		t.Fatalf("unexpected restored policy: %+v", got)
	}
}

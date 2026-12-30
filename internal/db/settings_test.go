package db

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"yukinoticer/internal/config"
	"yukinoticer/internal/crypto"
)

func newSettingsDB(t *testing.T) (*Store, *config.Config) {
	t.Helper()
	cfg := config.Default()
	cfg.Storage.DataDir = ""
	cfg.Database.DSN = ":memory:"
	store, err := Open(cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	return store, cfg
}

func checkSetting(t *testing.T, s *Store, key, want string, present bool) {
	t.Helper()
	value, ok, err := s.LookupSystemConfig(t.Context(), key)
	if err != nil || ok != present || value != want {
		t.Fatalf("lookup %s = (%q, %t, %v), want (%q, %t, nil)", key, value, ok, err, want, present)
	}
}

func TestSeedLegacySettingsOnce(t *testing.T) {
	s, cfg := newSettingsDB(t)
	ctx := t.Context()
	cfg.Brand.SiteName = "My site"
	cfg.Brand.LogoURL = "legacy.svg"
	cfg.CORS.AllowedOrigins = []string{"https://example.com"}
	cfg.Auth.Passkey.Enabled = false
	cfg.Auth.Passkey.RPID = "example.com"
	cfg.Auth.Passkey.RPOrigins = cfg.CORS.AllowedOrigins
	cfg.Retention.LogRetentionDays = 0
	cfg.Retention.PruneIntervalMin = 13
	cfg.Worker.DeliveryRetries = 0
	cfg.Worker.RetryBackoffMs = 0
	if err := s.SetSystemConfigs(ctx, map[string]string{"site_logo_url": "", "log_max_rows": "45"}); err != nil {
		t.Fatal(err)
	}
	checkSetting(t, s, "site_name", "", false)
	if err := s.Seed(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	cors, _ := json.Marshal(cfg.CORS)
	passkey, _ := json.Marshal(cfg.Auth.Passkey)
	for key, want := range map[string]string{
		"legacy_config_migration_v1": "completed",
		"site_name":                  "My site", "site_logo_url": "",
		"cors_config": string(cors), "auth_passkey_config": string(passkey),
		"log_retention_days": "0", "log_max_rows": "45", "prune_interval_min": "13",
		"succeeded_job_retention_days": "7", "delivery_retries": "0", "retry_backoff_ms": "500",
	} {
		checkSetting(t, s, key, want, true)
	}
	checkSetting(t, s, "share_webhook_on_admin", "", false)
	if err := s.DeleteSystemConfig(ctx, "site_name"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Exec(ctx, `DELETE FROM yn_wallpapers`); err != nil {
		t.Fatal(err)
	}
	cfg.Brand.SiteName = "Changed"
	cfg.Worker.DeliveryRetries = 9
	if err := s.Seed(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	checkSetting(t, s, "site_name", "", false)
	checkSetting(t, s, "delivery_retries", "0", true)
	if n, err := s.CountWallpapers(ctx); err != nil || n != 1 {
		t.Fatalf("builtin wallpaper not restored: %d, %v", n, err)
	}
}

func TestLegacyResourcesPreserveExistingAndStayDeleted(t *testing.T) {
	s, cfg := newSettingsDB(t)
	ctx := t.Context()
	cipher, err := crypto.NewCipher("test-master-key")
	if err != nil {
		t.Fatal(err)
	}
	s.SetCipher(cipher)
	existing := &OneBotConnection{ID: "original", Name: "existing", Mode: "ws_server", IsDefault: true}
	if err := s.CreateOneBotConnection(ctx, existing); err != nil {
		t.Fatal(err)
	}
	cfg.OneBot.Connections = []config.OneBotSeedConnection{
		{ID: "original", Name: "changed", Mode: "ws_server"},
		{ID: "bot", Name: "bot", Mode: "ws_server", IsDefault: true, AccessToken: "abc"},
	}
	cfg.Channels = []config.ChannelSeedConfig{{ID: "send", Name: "send", Kind: "generic", Secret: "def"}}
	cfg.Auth.OAuth.Providers = []config.OAuthProviderSeed{{ID: "login", Name: "login", Kind: "oidc", ClientSecret: "ghi"}}
	if err := s.Seed(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	if c, err := s.GetOneBotConnection(ctx, "original"); err != nil || c.Name != "existing" || !c.IsDefault {
		t.Fatalf("original connection changed: %+v, %v", c, err)
	}
	if c, err := s.GetOneBotConnection(ctx, "bot"); err != nil || c.IsDefault || c.AccessToken != "abc" {
		t.Fatalf("imported bot: %+v, %v", c, err)
	}
	for _, query := range []string{
		`SELECT access_token FROM yn_onebot_connections WHERE id = 'bot'`,
		`SELECT secret FROM yn_notification_channels WHERE id = 'send'`,
		`SELECT client_secret FROM yn_oauth_providers WHERE id = 'login'`,
	} {
		var raw string
		if err := s.QueryRow(ctx, query).Scan(&raw); err != nil || !strings.HasPrefix(raw, "enc:v1:") {
			t.Fatalf("encrypted import failed: %s (%v)", query, err)
		}
	}
	if err := s.DeleteOneBotConnection(ctx, "bot"); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteNotificationChannel(ctx, "send"); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteOAuthProvider(ctx, "login"); err != nil {
		t.Fatal(err)
	}
	s.cache = newRuleCache() // Simulate a cold restart.
	if err := s.Seed(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetOneBotConnection(ctx, "bot"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("bot: %v", err)
	}
	if _, err := s.GetNotificationChannel(ctx, "send"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("channel: %v", err)
	}
	if _, err := s.GetOAuthProvider(ctx, "login"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("provider: %v", err)
	}
}

func TestFailedLegacyImportCanRetry(t *testing.T) {
	s, cfg := newSettingsDB(t)
	ctx := t.Context()
	cfg.Channels = []config.ChannelSeedConfig{{ID: "send", Name: "send", Kind: "generic"}}
	if _, err := s.Exec(ctx, `CREATE TRIGGER reject_setting BEFORE INSERT ON webhook_system_config
        WHEN NEW."key" = 'cors_config' BEGIN SELECT RAISE(ABORT, 'test failure'); END`); err != nil {
		t.Fatal(err)
	}
	if err := s.Seed(ctx, cfg); err == nil {
		t.Fatal("expected seed error")
	}
	checkSetting(t, s, "legacy_config_migration_v1", "", false)
	if _, err := s.GetNotificationChannel(ctx, "send"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("resource not rolled back: %v", err)
	}
	if _, err := s.Exec(ctx, `DROP TRIGGER reject_setting`); err != nil {
		t.Fatal(err)
	}
	if err := s.Seed(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	checkSetting(t, s, "legacy_config_migration_v1", "completed", true)
	if _, err := s.GetNotificationChannel(ctx, "send"); err != nil {
		t.Fatal(err)
	}
}

func TestSystemConfigBatchRollbackAndCache(t *testing.T) {
	s, _ := newSettingsDB(t)
	ctx := t.Context()
	checkSetting(t, s, "a", "", false)
	if err := s.SetSystemConfigs(ctx, map[string]string{"a": "", "b": "before"}); err != nil {
		t.Fatal(err)
	}
	checkSetting(t, s, "a", "", true)
	checkSetting(t, s, "b", "before", true)
	if _, err := s.Exec(ctx, `CREATE TRIGGER reject_batch BEFORE INSERT ON webhook_system_config
        WHEN NEW."key" = 'z' BEGIN SELECT RAISE(ABORT, 'test failure'); END`); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSystemConfigs(ctx, map[string]string{"a": "after", "b": "after", "z": "fail"}); err == nil {
		t.Fatal("expected batch error")
	}
	for _, db := range []*Store{s, {SQL: s.SQL, Dialect: s.Dialect}} { // Cached and uncached reads must agree.
		checkSetting(t, db, "a", "", true)
		checkSetting(t, db, "b", "before", true)
		checkSetting(t, db, "z", "", false)
	}
	if err := s.DeleteSystemConfig(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	checkSetting(t, s, "a", "", false)
	if _, err := s.Exec(ctx, `DROP TABLE webhook_system_config`); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.LookupSystemConfig(ctx, "uncached"); err == nil {
		t.Fatal("database errors must not be reported as missing keys")
	}
}

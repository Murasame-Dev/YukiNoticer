package config

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestAutoCreateDefaultConfig(t *testing.T) {
	tmp := t.TempDir()
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmp); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(origWD) }()

	t.Setenv("YUKI_CONFIG", "")

	cfg, cfgPath, err := Load(nil)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	expectedPath := filepath.Join("configs", "config.yaml")
	if cfgPath != expectedPath {
		t.Fatalf("expected auto-created path %q, got %q", expectedPath, cfgPath)
	}
	if _, err := os.Stat(expectedPath); err != nil {
		t.Fatalf("expected %q to exist on disk: %v", expectedPath, err)
	}
	if cfg.Database.Driver != "sqlite" || cfg.Server.Listen != "0.0.0.0:8080" {
		t.Fatalf("unexpected default config: %+v", cfg)
	}
}

func TestConfigFileAuthoritativeOverLegacyEnvVars(t *testing.T) {
	tmp := t.TempDir()
	cfgFile := filepath.Join(tmp, "custom.yaml")
	content := `
server:
  listen: "127.0.0.1:9090"
  webhook_ports:
    - "127.0.0.1:9091"
database:
  driver: "sqlite"
  dsn: "./custom.db"
security:
  master_key: "yaml-master-key"
  metrics_token: "yaml-metrics-token"
channels:
  - id: "fs-1"
    name: "Ops Feishu"
    kind: "feishu"
    webhook_url: "https://open.feishu.cn/open-apis/bot/v2/hook/test"
    extra:
      msg_type: "interactive"
      card_color: "red"
      at_all: true
`
	if err := os.WriteFile(cfgFile, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	// Ensure old scattered env vars DO NOT override config.yaml
	t.Setenv("YUKI_CONFIG", cfgFile)
	t.Setenv("YUKI_LISTEN", "0.0.0.0:1111")
	t.Setenv("YUKI_DB_DSN", "./evil-override.db")
	t.Setenv("YUKI_MASTER_KEY", "env-key-ignored")

	cfg, loadedPath, err := Load(nil)
	if err != nil {
		t.Fatalf("Load via YUKI_CONFIG failed: %v", err)
	}
	if loadedPath != cfgFile {
		t.Fatalf("expected loaded path %q, got %q", cfgFile, loadedPath)
	}
	if cfg.Server.Listen != "127.0.0.1:9090" {
		t.Fatalf("YUKI_LISTEN unexpectedly overrode config file: got %q", cfg.Server.Listen)
	}
	if cfg.Database.DSN != "./custom.db" {
		t.Fatalf("YUKI_DB_DSN unexpectedly overrode config file: got %q", cfg.Database.DSN)
	}
	if cfg.Security.MasterKey != "yaml-master-key" {
		t.Fatalf("YUKI_MASTER_KEY unexpectedly overrode config file: got %q", cfg.Security.MasterKey)
	}
	if len(cfg.Channels) != 1 || cfg.Channels[0].Kind != "feishu" || cfg.Channels[0].Extra["card_color"] != "red" {
		t.Fatalf("unexpected seeded channels: %+v", cfg.Channels)
	}

	// Explicit CLI flag still overrides YAML
	cfg2, _, err := Load([]string{"--config", cfgFile, "--listen", "127.0.0.1:9999"})
	if err != nil {
		t.Fatalf("Load with --listen override failed: %v", err)
	}
	if cfg2.Server.Listen != "127.0.0.1:9999" {
		t.Fatalf("expected CLI --listen to override YAML, got %q", cfg2.Server.Listen)
	}
}

func TestShareWebhookCLIAndForceDisable(t *testing.T) {
	file := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(file, []byte("server:\n  force_disable_admin_webhook: true\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Load([]string{"--config", file, "--share-webhook=true"}); err == nil {
		t.Fatal("expected conflicting deployment settings")
	}
	cfg, _, err := Load([]string{"--config", file, "--share-webhook=false"})
	if err != nil || !cfg.Server.ShareWebhookCLI || cfg.Server.ShareWebhookOnAdmin {
		t.Fatalf("CLI flag was not applied: %v", err)
	}
}

func TestWriteDefaultConfigNoOverwrite(t *testing.T) {
	tmp := t.TempDir()
	target := filepath.Join(tmp, "config.yaml")

	if _, err := WriteDefaultConfig(target, false); err != nil {
		t.Fatalf("initial write failed: %v", err)
	}
	if _, err := WriteDefaultConfig(target, false); !errors.Is(err, os.ErrExist) {
		t.Fatalf("expected os.ErrExist when overwrite=false, got %v", err)
	}
	if _, err := WriteDefaultConfig(target, true); err != nil {
		t.Fatalf("overwrite=true failed: %v", err)
	}
}

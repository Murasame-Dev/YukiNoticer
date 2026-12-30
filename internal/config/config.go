package config

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
	"yukinoticer/configs"
)

type Config struct {
	// Brand, CORS, Auth, Retention, OneBot and Channels are legacy inputs
	// imported once per database by Store.Seed, not live configuration.
	Brand     BrandConfig         `yaml:"brand" json:"brand"`
	Server    ServerConfig        `yaml:"server" json:"server"`
	Database  DatabaseConfig      `yaml:"database" json:"database"`
	Storage   StorageConfig       `yaml:"storage" json:"storage"`
	CORS      CORSConfig          `yaml:"cors" json:"cors"`
	Worker    WorkerConfig        `yaml:"worker" json:"worker"`
	Security  SecurityConfig      `yaml:"security" json:"security"`
	Auth      AuthConfig          `yaml:"auth" json:"auth"`
	Retention RetentionConfig     `yaml:"retention" json:"retention"`
	OneBot    OneBotSeedConfig    `yaml:"onebot" json:"onebot"`
	Channels  []ChannelSeedConfig `yaml:"channels" json:"channels"`
}

type BrandConfig struct {
	SiteName string `yaml:"site_name" json:"site_name"`
	LogoURL  string `yaml:"logo_url" json:"logo_url"`
}

type AuthConfig struct {
	Passkey PasskeyConfig      `yaml:"passkey" json:"passkey"`
	OAuth   OAuthConfigSection `yaml:"oauth" json:"oauth"`
}

type PasskeyConfig struct {
	Enabled          bool     `yaml:"enabled" json:"enabled"`
	RPDisplayName    string   `yaml:"rp_display_name" json:"rp_display_name"`
	RPID             string   `yaml:"rp_id" json:"rp_id"`
	RPOrigins        []string `yaml:"rp_origins" json:"rp_origins"`
	UserVerification string   `yaml:"user_verification" json:"user_verification"` // preferred | required | discouraged
}

type OAuthConfigSection struct {
	Providers []OAuthProviderSeed `yaml:"providers" json:"providers"`
}

type OAuthProviderSeed struct {
	ID              string   `yaml:"id" json:"id"`
	Name            string   `yaml:"name" json:"name"`
	Kind            string   `yaml:"kind" json:"kind"` // github | google | oidc | custom
	Enabled         *bool    `yaml:"enabled" json:"enabled"`
	ClientID        string   `yaml:"client_id" json:"client_id"`
	ClientSecret    string   `yaml:"client_secret" json:"client_secret"`
	IssuerURL       string   `yaml:"issuer_url" json:"issuer_url"`
	AuthURL         string   `yaml:"auth_url" json:"auth_url"`
	TokenURL        string   `yaml:"token_url" json:"token_url"`
	UserInfoURL     string   `yaml:"userinfo_url" json:"userinfo_url"`
	RedirectURL     string   `yaml:"redirect_url" json:"redirect_url"`
	Scopes          []string `yaml:"scopes" json:"scopes"`
	UsernameClaim   string   `yaml:"username_claim" json:"username_claim"`
	EmailClaim      string   `yaml:"email_claim" json:"email_claim"`
	AllowSignup     *bool    `yaml:"allow_signup" json:"allow_signup"`
	AutoLinkByEmail *bool    `yaml:"auto_link_by_email" json:"auto_link_by_email"`
	DefaultRole     string   `yaml:"default_role" json:"default_role"`
}

type ChannelSeedConfig struct {
	ID          string         `yaml:"id" json:"id"`
	Name        string         `yaml:"name" json:"name"`
	Kind        string         `yaml:"kind" json:"kind"`
	Enabled     *bool          `yaml:"enabled" json:"enabled"`
	WebhookURL  string         `yaml:"webhook_url" json:"webhook_url"`
	Secret      string         `yaml:"secret" json:"secret"`
	WorkspaceID string         `yaml:"workspace_id" json:"workspace_id"`
	Extra       map[string]any `yaml:"extra" json:"extra"`
	ExtraJSON   string         `yaml:"extra_json" json:"extra_json"`
}

type SecurityConfig struct {
	MasterKey    string `yaml:"master_key" json:"-"`
	MetricsToken string `yaml:"metrics_token" json:"-"`
}

type RetentionConfig struct {
	LogRetentionDays int `yaml:"log_retention_days" json:"log_retention_days"`
	LogMaxRows       int `yaml:"log_max_rows" json:"log_max_rows"`
	PruneIntervalMin int `yaml:"prune_interval_min" json:"prune_interval_min"`
}

type ServerConfig struct {
	Listen                   string   `yaml:"listen" json:"listen"`
	ShareWebhookOnAdmin      bool     `yaml:"share_webhook_on_admin" json:"share_webhook_on_admin"`
	ForceDisableAdminWebhook bool     `yaml:"force_disable_admin_webhook" json:"force_disable_admin_webhook"`
	ShareWebhookCLI          bool     `yaml:"-" json:"-"`
	WebhookPorts             []string `yaml:"webhook_ports" json:"webhook_ports"`
	WebDir                   string   `yaml:"web_dir" json:"web_dir"`
	WebProxy                 string   `yaml:"web_proxy" json:"web_proxy"`
	ReadTimeoutSec           int      `yaml:"read_timeout_sec" json:"read_timeout_sec"`
	WriteTimeoutSec          int      `yaml:"write_timeout_sec" json:"write_timeout_sec"`
	MaxBodyBytes             int64    `yaml:"max_body_bytes" json:"max_body_bytes"`
}

type DatabaseConfig struct {
	Driver       string `yaml:"driver" json:"driver"`
	DSN          string `yaml:"dsn" json:"dsn"`
	MaxOpenConns int    `yaml:"max_open_conns" json:"max_open_conns"`
	MaxIdleConns int    `yaml:"max_idle_conns" json:"max_idle_conns"`
}

type StorageConfig struct {
	DataDir    string `yaml:"data_dir" json:"data_dir"`
	FontsDir   string `yaml:"fonts_dir" json:"fonts_dir"`
	UploadsDir string `yaml:"uploads_dir" json:"uploads_dir"`
}

type CORSConfig struct {
	Enabled           bool     `yaml:"enabled" json:"enabled"`
	ApplyToAdmin      bool     `yaml:"apply_to_admin" json:"apply_to_admin"`
	ApplyToWebhook    bool     `yaml:"apply_to_webhook" json:"apply_to_webhook"`
	StrictOriginCheck bool     `yaml:"strict_origin_check" json:"strict_origin_check"`
	AllowedOrigins    []string `yaml:"allowed_origins" json:"allowed_origins"`
	AllowedMethods    []string `yaml:"allowed_methods" json:"allowed_methods"`
	AllowedHeaders    []string `yaml:"allowed_headers" json:"allowed_headers"`
	ExposeHeaders     []string `yaml:"expose_headers" json:"expose_headers"`
	AllowCredentials  bool     `yaml:"allow_credentials" json:"allow_credentials"`
	MaxAgeSec         int      `yaml:"max_age_sec" json:"max_age_sec"`
}

type WorkerConfig struct {
	Concurrency     int `yaml:"concurrency" json:"concurrency"`
	OneBotTimeoutMs int `yaml:"onebot_timeout_ms" json:"onebot_timeout_ms"`

	// Legacy one-time import fields. The durable queue has no in-memory queue_size.
	DeliveryRetries int `yaml:"delivery_retries" json:"delivery_retries"`
	RetryBackoffMs  int `yaml:"retry_backoff_ms" json:"retry_backoff_ms"`
}

type OneBotSeedConfig struct {
	Connections []OneBotSeedConnection `yaml:"connections" json:"connections"`
}

type OneBotSeedConnection struct {
	ID                string `yaml:"id" json:"id"`
	Name              string `yaml:"name" json:"name"`
	Mode              string `yaml:"mode" json:"mode"`
	Enabled           *bool  `yaml:"enabled" json:"enabled"`
	Endpoint          string `yaml:"endpoint" json:"endpoint"`
	AccessToken       string `yaml:"access_token" json:"access_token"`
	Secret            string `yaml:"secret" json:"secret"`
	SelfID            string `yaml:"self_id" json:"self_id"`
	HeartbeatInterval int    `yaml:"heartbeat_interval" json:"heartbeat_interval"`
	ReconnectInterval int    `yaml:"reconnect_interval" json:"reconnect_interval"`
	IsDefault         bool   `yaml:"is_default" json:"is_default"`
	WorkspaceID       string `yaml:"workspace_id" json:"workspace_id"`
}

func Default() *Config {
	return &Config{
		Brand: BrandConfig{
			SiteName: "YukiNoticer",
			LogoURL:  "",
		},
		Server: ServerConfig{
			Listen:              "0.0.0.0:8080",
			ShareWebhookOnAdmin: true,
			WebhookPorts:        []string{},
			WebDir:              "",
			WebProxy:            "",
			ReadTimeoutSec:      15,
			WriteTimeoutSec:     30,
			MaxBodyBytes:        2 * 1024 * 1024,
		},
		Database: DatabaseConfig{
			Driver:       "sqlite",
			DSN:          "./data/webhook.db",
			MaxOpenConns: 20,
			MaxIdleConns: 5,
		},
		Storage: StorageConfig{
			DataDir:    "./data",
			FontsDir:   "./fonts",
			UploadsDir: "./data/uploads",
		},
		CORS: CORSConfig{
			Enabled:           true,
			ApplyToAdmin:      true,
			ApplyToWebhook:    true,
			StrictOriginCheck: false,
			AllowedOrigins: []string{
				"http://localhost:5173",
				"http://127.0.0.1:5173",
			},
			AllowedMethods: []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
			AllowedHeaders: []string{
				"Content-Type",
				"Authorization",
				"Token",
				"X-Webhook-Token",
				"X-Signature",
				"X-Webhook-Signature",
			},
			ExposeHeaders:    []string{},
			AllowCredentials: true,
			MaxAgeSec:        600,
		},
		Worker: WorkerConfig{
			Concurrency:     16,
			DeliveryRetries: 2,
			RetryBackoffMs:  500,
			OneBotTimeoutMs: 15000,
		},
		Retention: RetentionConfig{
			LogRetentionDays: 30,
			LogMaxRows:       50000,
			PruneIntervalMin: 360,
		},
		Auth: AuthConfig{
			Passkey: PasskeyConfig{
				Enabled:          true,
				RPDisplayName:    "YukiNoticer",
				RPID:             "",
				RPOrigins:        []string{},
				UserVerification: "preferred",
			},
			OAuth: OAuthConfigSection{
				Providers: []OAuthProviderSeed{},
			},
		},
	}
}

// WriteDefaultConfig writes the embedded default config.example.yaml template to path.
// If path is empty, it defaults to configs/config.yaml.
func WriteDefaultConfig(path string, overwrite bool) (string, error) {
	target := strings.TrimSpace(path)
	if target == "" {
		target = filepath.Join("configs", "config.yaml")
	}
	if !overwrite {
		if _, err := os.Stat(target); err == nil {
			return target, fmt.Errorf("config file %q already exists: %w", target, os.ErrExist)
		}
	}
	dir := filepath.Dir(target)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return target, fmt.Errorf("create config directory %q: %w", dir, err)
		}
	}
	if err := os.WriteFile(target, configs.DefaultYAML, 0o644); err != nil {
		return target, fmt.Errorf("write default config %q: %w", target, err)
	}
	return target, nil
}

func Load(args []string) (*Config, string, error) {
	cfg := Default()

	fs := flag.NewFlagSet("yukinoticer", flag.ContinueOnError)
	configPath := fs.String("config", "", "path to YAML config file")
	noAutoConfig := fs.Bool("no-auto-config", false, "do not auto-generate configs/config.yaml when missing")
	listen := fs.String("listen", "", "primary listen address (e.g. 0.0.0.0:8080)")
	shareWebhook := fs.String("share-webhook", "", "share webhook endpoint on admin port (true/false)")
	webhookPorts := fs.String("webhook-ports", "", "comma-separated extra webhook-only listen addresses")
	webDir := fs.String("web-dir", "", "optional path to override embedded WebUI from disk")
	webProxy := fs.String("web-proxy", "", "optional dev server URL to proxy WebUI requests (e.g. http://127.0.0.1:5173)")
	dbDriver := fs.String("db-driver", "", "database driver (sqlite/mysql/postgres)")
	dbDSN := fs.String("db-dsn", "", "database DSN or SQLite file path")
	dataDir := fs.String("data-dir", "", "data directory")
	fontsDir := fs.String("fonts-dir", "", "fonts directory for image card rendering")
	if err := fs.Parse(args); err != nil {
		return nil, "", err
	}

	// Config file resolution priority:
	// 1. --config flag (must exist)
	// 2. YUKI_CONFIG env var (optional single pointer; must exist if set)
	// 3. ./configs/config.yaml
	// 4. ./config.yaml
	// 5. Auto-create ./configs/config.yaml (unless --no-auto-config is set)
	resolvedCfgPath := strings.TrimSpace(*configPath)
	if resolvedCfgPath == "" {
		resolvedCfgPath = strings.TrimSpace(os.Getenv("YUKI_CONFIG"))
	}
	if resolvedCfgPath == "" {
		for _, candidate := range []string{filepath.Join("configs", "config.yaml"), "config.yaml"} {
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
				resolvedCfgPath = candidate
				break
			}
		}
	}
	if resolvedCfgPath == "" && !*noAutoConfig {
		if created, err := WriteDefaultConfig(filepath.Join("configs", "config.yaml"), false); err == nil {
			resolvedCfgPath = created
		}
	}

	if resolvedCfgPath != "" {
		raw, err := os.ReadFile(resolvedCfgPath)
		if err != nil {
			return nil, "", fmt.Errorf("read config %q: %w", resolvedCfgPath, err)
		}
		if err := yaml.Unmarshal(raw, cfg); err != nil {
			return nil, "", fmt.Errorf("parse config %q: %w", resolvedCfgPath, err)
		}
	}

	// Explicit CLI flag overrides (highest precedence)
	if *listen != "" {
		cfg.Server.Listen = strings.TrimSpace(*listen)
	}
	if *shareWebhook != "" {
		b, err := strconv.ParseBool(strings.TrimSpace(*shareWebhook))
		if err != nil {
			return nil, "", fmt.Errorf("invalid --share-webhook %q: %w", *shareWebhook, err)
		}
		cfg.Server.ShareWebhookOnAdmin = b
		cfg.Server.ShareWebhookCLI = true
	}
	if *webhookPorts != "" {
		cfg.Server.WebhookPorts = splitCSV(*webhookPorts)
	}
	if *webDir != "" {
		cfg.Server.WebDir = strings.TrimSpace(*webDir)
	}
	if *webProxy != "" {
		cfg.Server.WebProxy = strings.TrimSpace(*webProxy)
	}
	if *dbDriver != "" {
		cfg.Database.Driver = strings.TrimSpace(*dbDriver)
	}
	if *dbDSN != "" {
		cfg.Database.DSN = strings.TrimSpace(*dbDSN)
	}
	if *dataDir != "" {
		cfg.Storage.DataDir = strings.TrimSpace(*dataDir)
	}
	if *fontsDir != "" {
		cfg.Storage.FontsDir = strings.TrimSpace(*fontsDir)
	}

	cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		return nil, "", err
	}
	return cfg, resolvedCfgPath, nil
}

func (c *Config) Normalize() {
	c.Database.Driver = strings.ToLower(strings.TrimSpace(c.Database.Driver))
	if c.Database.Driver == "postgresql" {
		c.Database.Driver = "postgres"
	}
	if c.Server.Listen == "" {
		c.Server.Listen = "0.0.0.0:8080"
	}
	if c.Server.ReadTimeoutSec <= 0 {
		c.Server.ReadTimeoutSec = 15
	}
	if c.Server.WriteTimeoutSec <= 0 {
		c.Server.WriteTimeoutSec = 30
	}
	if c.Server.MaxBodyBytes <= 0 {
		c.Server.MaxBodyBytes = 2 * 1024 * 1024
	}
	if c.Database.MaxOpenConns <= 0 {
		c.Database.MaxOpenConns = 20
	}
	if c.Database.MaxIdleConns < 0 {
		c.Database.MaxIdleConns = 5
	}
	if c.Storage.DataDir == "" {
		c.Storage.DataDir = "./data"
	}
	if c.Storage.FontsDir == "" {
		c.Storage.FontsDir = "./fonts"
	}
	if c.Storage.UploadsDir == "" {
		c.Storage.UploadsDir = filepath.Join(c.Storage.DataDir, "uploads")
	}
	if c.Worker.Concurrency <= 0 {
		c.Worker.Concurrency = 16
	}
	if c.Worker.DeliveryRetries < 0 {
		c.Worker.DeliveryRetries = 0
	}
	if c.Worker.RetryBackoffMs < 0 {
		c.Worker.RetryBackoffMs = 500
	}
	if c.Worker.OneBotTimeoutMs <= 0 {
		c.Worker.OneBotTimeoutMs = 15000
	}
	if c.Retention.LogRetentionDays < 0 {
		c.Retention.LogRetentionDays = 0
	}
	if c.Retention.LogMaxRows < 0 {
		c.Retention.LogMaxRows = 0
	}
	if c.Retention.PruneIntervalMin <= 0 {
		c.Retention.PruneIntervalMin = 360
	}
	if c.CORS.MaxAgeSec < 0 {
		c.CORS.MaxAgeSec = 600
	}
	if c.CORS.AllowedOrigins == nil {
		c.CORS.AllowedOrigins = []string{}
	}
	if c.CORS.AllowedMethods == nil {
		c.CORS.AllowedMethods = []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"}
	}
	if c.CORS.AllowedHeaders == nil {
		c.CORS.AllowedHeaders = []string{"Content-Type", "Authorization", "Token", "X-Webhook-Token"}
	}
	if c.CORS.ExposeHeaders == nil {
		c.CORS.ExposeHeaders = []string{}
	}
	if strings.TrimSpace(c.Auth.Passkey.RPDisplayName) == "" {
		c.Auth.Passkey.RPDisplayName = "YukiNoticer"
	}
	uv := strings.ToLower(strings.TrimSpace(c.Auth.Passkey.UserVerification))
	if uv != "required" && uv != "discouraged" {
		uv = "preferred"
	}
	c.Auth.Passkey.UserVerification = uv
	if c.Auth.Passkey.RPOrigins == nil {
		c.Auth.Passkey.RPOrigins = []string{}
	}
	c.Auth.Passkey.RPOrigins = dedupeStrings(c.Auth.Passkey.RPOrigins)
	c.Server.WebhookPorts = dedupeStrings(c.Server.WebhookPorts)
}

func (c *Config) Validate() error {
	if c.Server.ShareWebhookCLI && c.Server.ShareWebhookOnAdmin && c.Server.ForceDisableAdminWebhook {
		return errors.New("--share-webhook=true conflicts with server.force_disable_admin_webhook")
	}
	switch c.Database.Driver {
	case "sqlite", "mysql", "postgres":
	default:
		return fmt.Errorf("unsupported database driver %q (expected sqlite, mysql, or postgres)", c.Database.Driver)
	}
	if strings.TrimSpace(c.Database.DSN) == "" {
		return errors.New("database dsn must not be empty")
	}
	return nil
}

func splitCSV(v string) []string {
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func dedupeStrings(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, item := range in {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	return out
}

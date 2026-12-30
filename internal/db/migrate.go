package db

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"yukinoticer/internal/config"
)

type colDef struct {
	name   string
	sqlite string
	mysql  string
	pg     string
}

func (s *Store) autoIDType() string {
	switch s.Dialect {
	case DialectMySQL:
		return "BIGINT PRIMARY KEY AUTO_INCREMENT"
	case DialectPostgres:
		return "BIGSERIAL PRIMARY KEY"
	default:
		return "INTEGER PRIMARY KEY AUTOINCREMENT"
	}
}

func (s *Store) boolType(def bool) string {
	switch s.Dialect {
	case DialectSQLite:
		if def {
			return "BOOLEAN DEFAULT 1"
		}
		return "BOOLEAN DEFAULT 0"
	case DialectMySQL:
		if def {
			return "TINYINT(1) DEFAULT 1"
		}
		return "TINYINT(1) DEFAULT 0"
	default:
		if def {
			return "BOOLEAN DEFAULT TRUE"
		}
		return "BOOLEAN DEFAULT FALSE"
	}
}

func (s *Store) timeType() string {
	switch s.Dialect {
	case DialectPostgres:
		return "TIMESTAMPTZ"
	default:
		return "DATETIME"
	}
}

func (s *Store) tableSuffix() string {
	if s.Dialect == DialectMySQL {
		return " ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci"
	}
	return ""
}

func (s *Store) Migrate(ctx context.Context) error {
	idCol := s.autoIDType()
	ts := s.timeType()
	boolTrue := s.boolType(true)
	boolFalse := s.boolType(false)
	sfx := s.tableSuffix()

	stmts := []string{
		// Exact compatible core tables
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS webhook_templates (
			id %s,
			name VARCHAR(255) NOT NULL UNIQUE,
			description VARCHAR(255) NULL,
			content TEXT NOT NULL,
			created_at %s,
			updated_at %s
		)%s`, idCol, ts, ts, sfx),

		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS webhook_routes (
			id %s,
			code VARCHAR(255) NOT NULL UNIQUE,
			name VARCHAR(255) NULL,
			path VARCHAR(255) NOT NULL UNIQUE,
			token VARCHAR(255) NOT NULL,
			verify_token VARCHAR(50) DEFAULT 'join',
			users TEXT DEFAULT '[]',
			%s TEXT DEFAULT '[]',
			domains TEXT DEFAULT '[]',
			dmview %s,
			ratelimit VARCHAR(50) NULL,
			template TEXT NULL,
			allowed_templates TEXT NULL,
			force_template VARCHAR(5) NULL,
			send_as_image %s,
			image_style VARCHAR(50) DEFAULT 'mac-light',
			total_calls INTEGER DEFAULT 0,
			failed_calls INTEGER DEFAULT 0,
			created_at %s,
			updated_at %s
		)%s`, idCol, s.quoteIdent("groups"), boolTrue, boolFalse, ts, ts, sfx),

		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS webhook_audit_logs (
			id %s,
			route_code VARCHAR(255) NOT NULL,
			payload TEXT NOT NULL,
			status VARCHAR(50) NOT NULL,
			message TEXT NULL,
			client_ip VARCHAR(50) NULL,
			called_at %s
		)%s`, idCol, ts, sfx),

		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS webhook_system_config (
			%s VARCHAR(255) PRIMARY KEY,
			value TEXT NOT NULL
		)%s`, s.quoteIdent("key"), sfx),

		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS webhook_field_maps (
			id %s,
			raw_field VARCHAR(255) NOT NULL UNIQUE,
			mapped_field VARCHAR(255) NOT NULL
		)%s`, idCol, sfx),

		// Companion tables for YukiNoticer features
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS yn_blackwords (
			id %s,
			word VARCHAR(255) NOT NULL UNIQUE,
			mapped TEXT NOT NULL,
			match_type VARCHAR(20) DEFAULT '模糊',
			created_at %s
		)%s`, idCol, ts, sfx),

		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS yn_users (
			id VARCHAR(64) PRIMARY KEY,
			username VARCHAR(100) NOT NULL UNIQUE,
			display_name VARCHAR(100) NOT NULL,
			email VARCHAR(255) NULL,
			password_hash VARCHAR(255) NOT NULL,
			role VARCHAR(20) NOT NULL DEFAULT 'user',
			status VARCHAR(20) NOT NULL DEFAULT 'active',
			department VARCHAR(100) NOT NULL DEFAULT '默认团队',
			last_active_at %s NULL,
			created_at %s,
			updated_at %s
		)%s`, ts, ts, ts, sfx),

		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS yn_sessions (
			id VARCHAR(128) PRIMARY KEY,
			user_id VARCHAR(64) NOT NULL,
			ip VARCHAR(64) NOT NULL DEFAULT '',
			user_agent VARCHAR(512) NOT NULL DEFAULT '',
			expires_at %s NOT NULL,
			created_at %s NOT NULL
		)%s`, ts, ts, sfx),

		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS yn_onebot_connections (
			id VARCHAR(64) PRIMARY KEY,
			name VARCHAR(128) NOT NULL,
			mode VARCHAR(32) NOT NULL,
			enabled %s,
			endpoint VARCHAR(512) NOT NULL DEFAULT '',
			access_token VARCHAR(255) NOT NULL DEFAULT '',
			secret VARCHAR(255) NOT NULL DEFAULT '',
			self_id VARCHAR(64) NOT NULL DEFAULT '',
			heartbeat_interval INTEGER NOT NULL DEFAULT 30,
			reconnect_interval INTEGER NOT NULL DEFAULT 5,
			is_default %s,
			workspace_id VARCHAR(64) NOT NULL DEFAULT 'default',
			created_at %s,
			updated_at %s
		)%s`, boolTrue, boolFalse, ts, ts, sfx),

		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS yn_route_extensions (
			route_code VARCHAR(255) PRIMARY KEY,
			enabled %s,
			description TEXT NULL,
			tags TEXT DEFAULT '[]',
			onebot_conn_ids TEXT DEFAULT '[]',
			extra_channel_ids TEXT DEFAULT '[]',
			workspace_id VARCHAR(64) DEFAULT '',
			hmac_secret VARCHAR(255) DEFAULT '',
			updated_at %s
		)%s`, boolTrue, ts, sfx),

		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS yn_delivery_jobs (
			id %s,
			route_code VARCHAR(255) NOT NULL,
			payload TEXT NOT NULL,
			template_content TEXT NULL,
			client_ip VARCHAR(64) NOT NULL DEFAULT '',
			status VARCHAR(32) NOT NULL DEFAULT 'pending',
			attempts INTEGER NOT NULL DEFAULT 0,
			max_attempts INTEGER NOT NULL DEFAULT 3,
			next_run_at %s NOT NULL,
			last_error TEXT NOT NULL DEFAULT '',
			created_at %s NOT NULL,
			updated_at %s NOT NULL
		)%s`, idCol, ts, ts, ts, sfx),

		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS yn_notification_channels (
			id VARCHAR(64) PRIMARY KEY,
			name VARCHAR(128) NOT NULL,
			kind VARCHAR(32) NOT NULL,
			enabled %s,
			webhook_url TEXT NOT NULL,
			secret TEXT NOT NULL,
			extra_json TEXT NOT NULL,
			workspace_id VARCHAR(64) NOT NULL DEFAULT 'default',
			created_at %s NOT NULL,
			updated_at %s NOT NULL
		)%s`, boolTrue, ts, ts, sfx),

		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS yn_workspaces (
			id VARCHAR(64) PRIMARY KEY,
			name VARCHAR(128) NOT NULL,
			description TEXT NOT NULL,
			is_default %s,
			created_at %s
		)%s`, boolFalse, ts, sfx),

		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS yn_wallpapers (
			id VARCHAR(64) PRIMARY KEY,
			label VARCHAR(255) NOT NULL,
			source VARCHAR(32) NOT NULL DEFAULT 'url',
			url TEXT NOT NULL,
			filename VARCHAR(255) NULL,
			sort_order INTEGER NOT NULL DEFAULT 0,
			created_at %s
		)%s`, ts, sfx),

		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS yn_passkey_credentials (
			id VARCHAR(512) PRIMARY KEY,
			user_id VARCHAR(64) NOT NULL,
			name VARCHAR(255) NOT NULL DEFAULT '',
			aaguid VARCHAR(64) NOT NULL DEFAULT '',
			device_type VARCHAR(32) NOT NULL DEFAULT '',
			backed_up %s,
			transports TEXT NOT NULL DEFAULT '[]',
			sign_count BIGINT NOT NULL DEFAULT 0,
			credential_json TEXT NOT NULL,
			created_at %s NOT NULL,
			last_used_at %s NULL
		)%s`, boolFalse, ts, ts, sfx),

		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS yn_oauth_providers (
			id VARCHAR(64) PRIMARY KEY,
			name VARCHAR(128) NOT NULL,
			kind VARCHAR(32) NOT NULL,
			enabled %s,
			client_id VARCHAR(512) NOT NULL DEFAULT '',
			client_secret TEXT NOT NULL,
			issuer_url TEXT NOT NULL,
			auth_url TEXT NOT NULL,
			token_url TEXT NOT NULL,
			userinfo_url TEXT NOT NULL,
			redirect_url TEXT NOT NULL,
			scopes TEXT NOT NULL DEFAULT '[]',
			username_claim VARCHAR(128) NOT NULL DEFAULT '',
			email_claim VARCHAR(128) NOT NULL DEFAULT '',
			allow_signup %s,
			auto_link_by_email %s,
			default_role VARCHAR(32) NOT NULL DEFAULT 'user',
			created_at %s NOT NULL,
			updated_at %s NOT NULL
		)%s`, boolTrue, boolTrue, boolTrue, ts, ts, sfx),

		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS yn_user_oauth_identities (
			id VARCHAR(64) PRIMARY KEY,
			user_id VARCHAR(64) NOT NULL,
			provider_id VARCHAR(64) NOT NULL,
			subject VARCHAR(255) NOT NULL,
			email VARCHAR(255) NOT NULL DEFAULT '',
			username VARCHAR(255) NOT NULL DEFAULT '',
			created_at %s NOT NULL,
			updated_at %s NOT NULL
		)%s`, ts, ts, sfx),
	}

	for _, stmt := range stmts {
		if _, err := s.SQL.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("migrate create table failed: %w\nSQL: %s", err, stmt)
		}
	}

	// Non-destructive column additions for older existing tables
	routeCols := []colDef{
		{name: "name", sqlite: "VARCHAR(255) NULL", mysql: "VARCHAR(255) NULL", pg: "VARCHAR(255) NULL"},
		{name: "verify_token", sqlite: "VARCHAR(50) DEFAULT 'join'", mysql: "VARCHAR(50) DEFAULT 'join'", pg: "VARCHAR(50) DEFAULT 'join'"},
		{name: "domains", sqlite: "TEXT DEFAULT '[]'", mysql: "TEXT NULL", pg: "TEXT DEFAULT '[]'"},
		{name: "dmview", sqlite: "BOOLEAN DEFAULT 1", mysql: "TINYINT(1) DEFAULT 1", pg: "BOOLEAN DEFAULT TRUE"},
		{name: "ratelimit", sqlite: "VARCHAR(50) NULL", mysql: "VARCHAR(50) NULL", pg: "VARCHAR(50) NULL"},
		{name: "template", sqlite: "TEXT NULL", mysql: "TEXT NULL", pg: "TEXT NULL"},
		{name: "allowed_templates", sqlite: "TEXT NULL", mysql: "TEXT NULL", pg: "TEXT NULL"},
		{name: "force_template", sqlite: "VARCHAR(5) NULL", mysql: "VARCHAR(5) NULL", pg: "VARCHAR(5) NULL"},
		{name: "send_as_image", sqlite: "BOOLEAN DEFAULT 0", mysql: "TINYINT(1) DEFAULT 0", pg: "BOOLEAN DEFAULT FALSE"},
		{name: "image_style", sqlite: "VARCHAR(50) DEFAULT 'mac-light'", mysql: "VARCHAR(50) DEFAULT 'mac-light'", pg: "VARCHAR(50) DEFAULT 'mac-light'"},
	}
	if err := s.ensureColumns(ctx, "webhook_routes", routeCols); err != nil {
		return err
	}

	auditCols := []colDef{
		{name: "client_ip", sqlite: "VARCHAR(50) NULL", mysql: "VARCHAR(50) NULL", pg: "VARCHAR(50) NULL"},
	}
	if err := s.ensureColumns(ctx, "webhook_audit_logs", auditCols); err != nil {
		return err
	}

	extCols := []colDef{
		{name: "extra_channel_ids", sqlite: "TEXT DEFAULT '[]'", mysql: "TEXT NULL", pg: "TEXT DEFAULT '[]'"},
	}
	if err := s.ensureColumns(ctx, "yn_route_extensions", extCols); err != nil {
		return err
	}

	wsCols := []colDef{
		{name: "workspace_id", sqlite: "VARCHAR(64) NOT NULL DEFAULT 'default'", mysql: "VARCHAR(64) NOT NULL DEFAULT 'default'", pg: "VARCHAR(64) NOT NULL DEFAULT 'default'"},
	}
	if err := s.ensureColumns(ctx, "yn_onebot_connections", wsCols); err != nil {
		return err
	}
	if err := s.ensureColumns(ctx, "yn_notification_channels", wsCols); err != nil {
		return err
	}

	// Ensure helpful indexes exist
	s.ensureIndex(ctx, "idx_webhook_audit_logs_route_code", "webhook_audit_logs", "route_code")
	s.ensureIndex(ctx, "idx_yn_sessions_user_id", "yn_sessions", "user_id")
	s.ensureIndex(ctx, "idx_yn_delivery_jobs_status_next", "yn_delivery_jobs", "status, next_run_at")
	s.ensureIndex(ctx, "idx_yn_passkey_user_id", "yn_passkey_credentials", "user_id")
	s.ensureIndex(ctx, "idx_yn_oauth_identity_user", "yn_user_oauth_identities", "user_id")
	s.ensureUniqueIndex(ctx, "idx_yn_oauth_identity_provider_sub", "yn_user_oauth_identities", "provider_id, subject")

	return nil
}

func (s *Store) ensureColumns(ctx context.Context, table string, defs []colDef) error {
	existing, err := s.listColumns(ctx, table)
	if err != nil {
		return err
	}
	for _, d := range defs {
		if existing[strings.ToLower(d.name)] {
			continue
		}
		var colType string
		switch s.Dialect {
		case DialectMySQL:
			colType = d.mysql
		case DialectPostgres:
			colType = d.pg
		default:
			colType = d.sqlite
		}
		alter := fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", table, s.quoteIdent(d.name), colType)
		if _, err := s.SQL.ExecContext(ctx, alter); err != nil {
			return fmt.Errorf("alter %s add column %s: %w", table, d.name, err)
		}
	}
	return nil
}

func (s *Store) listColumns(ctx context.Context, table string) (map[string]bool, error) {
	cols := make(map[string]bool)
	switch s.Dialect {
	case DialectSQLite:
		rows, err := s.SQL.QueryContext(ctx, fmt.Sprintf("PRAGMA table_info(%s)", table))
		if err != nil {
			return nil, fmt.Errorf("pragma table_info(%s): %w", table, err)
		}
		defer rows.Close()
		for rows.Next() {
			var (
				cid     int
				name    string
				ctype   string
				notnull int
				dflt    any
				pk      int
			)
			if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
				return nil, err
			}
			cols[strings.ToLower(name)] = true
		}
		return cols, rows.Err()
	case DialectMySQL:
		rows, err := s.SQL.QueryContext(ctx,
			`SELECT COLUMN_NAME FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = ?`, table)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				return nil, err
			}
			cols[strings.ToLower(name)] = true
		}
		return cols, rows.Err()
	default:
		rows, err := s.Query(ctx,
			`SELECT column_name FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = ?`, table)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				return nil, err
			}
			cols[strings.ToLower(name)] = true
		}
		return cols, rows.Err()
	}
}

func (s *Store) ensureIndex(ctx context.Context, indexName, table, column string) {
	switch s.Dialect {
	case DialectMySQL:
		var count int
		_ = s.SQL.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM information_schema.statistics WHERE table_schema = DATABASE() AND table_name = ? AND index_name = ?`,
			table, indexName).Scan(&count)
		if count == 0 {
			_, _ = s.SQL.ExecContext(ctx, fmt.Sprintf("CREATE INDEX %s ON %s (%s)", indexName, table, column))
		}
	default:
		_, _ = s.SQL.ExecContext(ctx, fmt.Sprintf("CREATE INDEX IF NOT EXISTS %s ON %s (%s)", indexName, table, column))
	}
}

func (s *Store) ensureUniqueIndex(ctx context.Context, indexName, table, columns string) {
	switch s.Dialect {
	case DialectMySQL:
		var count int
		_ = s.SQL.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM information_schema.statistics WHERE table_schema = DATABASE() AND table_name = ? AND index_name = ?`,
			table, indexName).Scan(&count)
		if count == 0 {
			_, _ = s.SQL.ExecContext(ctx, fmt.Sprintf("CREATE UNIQUE INDEX %s ON %s (%s)", indexName, table, columns))
		}
	default:
		_, _ = s.SQL.ExecContext(ctx, fmt.Sprintf("CREATE UNIQUE INDEX IF NOT EXISTS %s ON %s (%s)", indexName, table, columns))
	}
}

func (s *Store) quoteIdent(ident string) string {
	if s.Dialect == DialectMySQL {
		return "`" + ident + "`"
	}
	return `"` + ident + `"`
}

func (s *Store) Seed(ctx context.Context, cfg *config.Config) error {
	// 1. Import optional field_maps.json without overwriting existing DB entries
	if cfg.Storage.DataDir != "" {
		jsonPath := filepath.Join(cfg.Storage.DataDir, "field_maps.json")
		if err := s.importFieldMapsJSON(ctx, jsonPath); err != nil {
			return fmt.Errorf("import field_maps.json: %w", err)
		}
	}

	// 2. If yn_users is empty and existing system config already holds PBKDF2 hash/salt, seed root admin
	userCount, err := s.CountUsers(ctx)
	if err != nil {
		return err
	}
	if userCount == 0 {
		pwHash, _ := s.GetSystemConfig(ctx, "webui_password_hash")
		pwSalt, _ := s.GetSystemConfig(ctx, "webui_password_salt")
		if pwHash != "" && pwSalt != "" {
			now := NowUTC()
			combined := FormatPBKDF2Hash(pwSalt, pwHash)
			_, err := s.Exec(ctx, `INSERT INTO yn_users
				(id, username, display_name, email, password_hash, role, status, department, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				"root-admin", "admin", "Admin", nil, combined, "root", "active", "平台运维", now, now)
			if err != nil && !IsUniqueViolation(err) {
				return fmt.Errorf("seed root user from system config: %w", err)
			}
		}
	}

	// 3. Seed default workspace if none exist
	wsCount, err := s.CountWorkspaces(ctx)
	if err != nil {
		return err
	}
	if wsCount == 0 {
		now := NowUTC()
		_, err := s.Exec(ctx, `INSERT INTO yn_workspaces (id, name, description, is_default, created_at)
			VALUES (?, ?, ?, ?, ?)`,
			"default", "默认空间", "默认 Webhook 路由工作空间", FlexBool(true), now)
		if err != nil && !IsUniqueViolation(err) {
			return err
		}
	}

	// 4. Seed default builtin wallpaper if none exist
	wpCount, err := s.CountWallpapers(ctx)
	if err != nil {
		return err
	}
	if wpCount == 0 {
		now := NowUTC()
		_, err := s.Exec(ctx, `INSERT INTO yn_wallpapers (id, label, source, url, filename, sort_order, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			"default", "Default Wallpaper", "builtin", "/wallpapers/default-auth.jpg", nil, 0, now)
		if err != nil && !IsUniqueViolation(err) {
			return err
		}
	}

	return s.migrateLegacyConfig(ctx, cfg)
}

const legacyConfigMigrationKey = "legacy_config_migration_v1"

func (s *Store) migrateLegacyConfig(ctx context.Context, cfg *config.Config) error {
	if _, done, err := s.LookupSystemConfig(ctx, legacyConfigMigrationKey); err != nil || done {
		return err
	}
	if s.cache != nil {
		s.cache.sysMu.Lock()
		defer s.cache.sysMu.Unlock()
		// Forget cached misses and retain any existing values that won conflicts in the DB.
		defer clear(s.cache.sysConfig)
	}
	tx, err := s.SQL.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Claim this version in the same transaction as all imports. The marker is
	// visible only on success; a simultaneous startup waits on its primary key.
	k := s.quoteIdent("key")
	query := `INSERT INTO webhook_system_config (` + k + `, value) VALUES (?, ?)`
	if _, err := tx.ExecContext(ctx, s.Rebind(query), legacyConfigMigrationKey, "completed"); err != nil {
		if IsUniqueViolation(err) {
			return nil
		}
		return fmt.Errorf("claim legacy config migration: %w", err)
	}
	if err := s.importLegacyResources(ctx, tx, cfg); err != nil {
		return err
	}
	cors, err := json.Marshal(cfg.CORS)
	if err != nil {
		return err
	}
	passkey, err := json.Marshal(cfg.Auth.Passkey)
	if err != nil {
		return err
	}
	backoff := cfg.Worker.RetryBackoffMs
	if backoff <= 0 {
		backoff = 500
	}
	settings := map[string]string{
		"site_name":                    strings.TrimSpace(cfg.Brand.SiteName),
		"site_logo_url":                strings.TrimSpace(cfg.Brand.LogoURL),
		"cors_config":                  string(cors),
		"auth_passkey_config":          string(passkey),
		"log_retention_days":           strconv.Itoa(cfg.Retention.LogRetentionDays),
		"log_max_rows":                 strconv.Itoa(cfg.Retention.LogMaxRows),
		"prune_interval_min":           strconv.Itoa(cfg.Retention.PruneIntervalMin),
		"succeeded_job_retention_days": "7",
		"delivery_retries":             strconv.Itoa(cfg.Worker.DeliveryRetries),
		"retry_backoff_ms":             strconv.Itoa(backoff),
	}
	insert := s.insertMissing(tx, k)
	for key, value := range settings {
		if _, err := insert(ctx, query, key, value); err != nil {
			return fmt.Errorf("migrate setting %q: %w", key, err)
		}
	}
	return tx.Commit()
}

// insertMissing never replaces an existing row, even if its value is empty.
func (s *Store) insertMissing(tx *sql.Tx, key string) insertFunc {
	suffix := ` ON CONFLICT (` + key + `) DO NOTHING`
	if s.Dialect == DialectMySQL {
		suffix = ` ON DUPLICATE KEY UPDATE ` + key + ` = ` + key
	}
	return func(ctx context.Context, query string, args ...any) (sql.Result, error) {
		return tx.ExecContext(ctx, s.Rebind(query+suffix), args...)
	}
}

func (s *Store) importLegacyResources(ctx context.Context, tx *sql.Tx, cfg *config.Config) error {
	insert := s.insertMissing(tx, "id")
	for _, seed := range cfg.OneBot.Connections {
		if strings.TrimSpace(seed.Name) == "" || strings.TrimSpace(seed.Mode) == "" {
			continue
		}
		id := strings.TrimSpace(seed.ID)
		if id == "" {
			id = "seed-" + slugifyID(seed.Name)
		}
		enabled := true
		if seed.Enabled != nil {
			enabled = *seed.Enabled
		}
		conn := &OneBotConnection{
			ID:                id,
			Name:              strings.TrimSpace(seed.Name),
			Mode:              strings.TrimSpace(seed.Mode),
			Enabled:           enabled,
			Endpoint:          strings.TrimSpace(seed.Endpoint),
			AccessToken:       seed.AccessToken,
			Secret:            seed.Secret,
			SelfID:            strings.TrimSpace(seed.SelfID),
			HeartbeatInterval: seed.HeartbeatInterval,
			ReconnectInterval: seed.ReconnectInterval,
			IsDefault:         seed.IsDefault,
			WorkspaceID:       strings.TrimSpace(seed.WorkspaceID),
		}
		// An imported default must never demote an existing connection.
		if conn.IsDefault {
			var count int
			if err := tx.QueryRowContext(ctx, s.Rebind(`SELECT COUNT(*) FROM yn_onebot_connections WHERE is_default = ?`), FlexBool(true)).Scan(&count); err != nil {
				return err
			}
			conn.IsDefault = count == 0
		}
		if err := s.insertOneBotConnection(ctx, conn, insert); err != nil {
			return fmt.Errorf("seed onebot connection %q: %w", conn.Name, err)
		}
	}

	supportedChannelKinds := map[string]bool{
		"feishu": true, "dingtalk": true, "wecom": true,
		"discord": true, "telegram": true, "bark": true, "generic": true,
	}
	for _, seed := range cfg.Channels {
		name := strings.TrimSpace(seed.Name)
		kind := strings.ToLower(strings.TrimSpace(seed.Kind))
		if name == "" || kind == "" || !supportedChannelKinds[kind] {
			continue
		}
		id := strings.TrimSpace(seed.ID)
		if id == "" {
			id = "seed-ch-" + slugifyID(name)
		}
		enabled := true
		if seed.Enabled != nil {
			enabled = *seed.Enabled
		}
		extraJSON := "{}"
		if len(seed.Extra) > 0 {
			b, err := json.Marshal(seed.Extra)
			if err != nil {
				return fmt.Errorf("marshal channel %q: %w", name, err)
			}
			extraJSON = string(b)
		} else if trimmed := strings.TrimSpace(seed.ExtraJSON); trimmed != "" {
			extraJSON = trimmed
		}
		ch := &NotificationChannel{
			ID:          id,
			Name:        name,
			Kind:        kind,
			Enabled:     enabled,
			WebhookURL:  strings.TrimSpace(seed.WebhookURL),
			Secret:      strings.TrimSpace(seed.Secret),
			ExtraJSON:   extraJSON,
			WorkspaceID: strings.TrimSpace(seed.WorkspaceID),
		}
		if err := s.insertNotificationChannel(ctx, ch, insert); err != nil {
			return fmt.Errorf("seed notification channel %q: %w", ch.Name, err)
		}
	}

	supportedOAuthKinds := map[string]bool{
		"github": true, "google": true, "oidc": true, "custom": true,
	}
	for _, seed := range cfg.Auth.OAuth.Providers {
		name := strings.TrimSpace(seed.Name)
		kind := strings.ToLower(strings.TrimSpace(seed.Kind))
		if name == "" || !supportedOAuthKinds[kind] {
			continue
		}
		id := strings.TrimSpace(seed.ID)
		if id == "" {
			id = slugifyID(name)
		}
		enabled := true
		if seed.Enabled != nil {
			enabled = *seed.Enabled
		}
		allowSignup := true
		if seed.AllowSignup != nil {
			allowSignup = *seed.AllowSignup
		}
		autoLink := true
		if seed.AutoLinkByEmail != nil {
			autoLink = *seed.AutoLinkByEmail
		}
		role := strings.TrimSpace(seed.DefaultRole)
		if role != "admin" {
			role = "user"
		}
		p := &OAuthProvider{
			ID:              id,
			Name:            name,
			Kind:            kind,
			Enabled:         enabled,
			ClientID:        strings.TrimSpace(seed.ClientID),
			ClientSecret:    strings.TrimSpace(seed.ClientSecret),
			IssuerURL:       strings.TrimSpace(seed.IssuerURL),
			AuthURL:         strings.TrimSpace(seed.AuthURL),
			TokenURL:        strings.TrimSpace(seed.TokenURL),
			UserInfoURL:     strings.TrimSpace(seed.UserInfoURL),
			RedirectURL:     strings.TrimSpace(seed.RedirectURL),
			Scopes:          seed.Scopes,
			UsernameClaim:   strings.TrimSpace(seed.UsernameClaim),
			EmailClaim:      strings.TrimSpace(seed.EmailClaim),
			AllowSignup:     allowSignup,
			AutoLinkByEmail: autoLink,
			DefaultRole:     role,
		}
		if err := s.insertOAuthProvider(ctx, p, insert); err != nil {
			return fmt.Errorf("seed oauth provider %q: %w", p.Name, err)
		}
	}

	return nil
}

type legacyFieldMapsFile struct {
	MapWord   map[string]string `json:"map_word"`
	BlackWord []struct {
		Word      string `json:"word"`
		Mapped    string `json:"mapped"`
		MatchType string `json:"match_type"`
	} `json:"blackword"`
}

func (s *Store) importFieldMapsJSON(ctx context.Context, path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var parsed legacyFieldMapsFile
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil // ignore malformed JSON cleanly
	}
	for k, v := range parsed.MapWord {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		var exists int
		if err := s.QueryRow(ctx, `SELECT COUNT(*) FROM webhook_field_maps WHERE raw_field = ?`, k).Scan(&exists); err == nil && exists == 0 {
			_, _ = s.Exec(ctx, `INSERT INTO webhook_field_maps (raw_field, mapped_field) VALUES (?, ?)`, k, v)
		}
	}
	now := NowUTC()
	for _, bw := range parsed.BlackWord {
		w := strings.TrimSpace(bw.Word)
		if w == "" {
			continue
		}
		mt := strings.TrimSpace(bw.MatchType)
		if mt != "严格" && mt != "模糊" {
			mt = "模糊"
		}
		var exists int
		if err := s.QueryRow(ctx, `SELECT COUNT(*) FROM yn_blackwords WHERE word = ?`, w).Scan(&exists); err == nil && exists == 0 {
			_, _ = s.Exec(ctx, `INSERT INTO yn_blackwords (word, mapped, match_type, created_at) VALUES (?, ?, ?, ?)`, w, bw.Mapped, mt, now)
		}
	}
	return nil
}

func newID(prefix string) string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return prefix + "-" + hex.EncodeToString(b)
}

func slugifyID(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else if r == '-' || r == '_' || r == ' ' {
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return hex.EncodeToString([]byte(name)[:min(4, len(name))])
	}
	if len(out) > 48 {
		out = out[:48]
	}
	return out
}

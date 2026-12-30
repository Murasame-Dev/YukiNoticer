package db

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/pbkdf2"
	"yukinoticer/internal/config"
	"yukinoticer/internal/crypto"
)

func TestLegacySQLAlchemySchemaCompatibility(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "webhook.db")

	// Create exact SQLAlchemy-style legacy database before YukiNoticer touches it
	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open raw sqlite: %v", err)
	}
	legacyDDL := `
	CREATE TABLE webhook_templates (
		id INTEGER NOT NULL PRIMARY KEY,
		name VARCHAR(255) NOT NULL UNIQUE,
		description VARCHAR(255),
		content TEXT NOT NULL,
		created_at DATETIME,
		updated_at DATETIME
	);
	CREATE TABLE webhook_routes (
		id INTEGER NOT NULL PRIMARY KEY,
		code VARCHAR(255) NOT NULL UNIQUE,
		name VARCHAR(255),
		path VARCHAR(255) NOT NULL UNIQUE,
		token VARCHAR(255) NOT NULL,
		verify_token VARCHAR(50),
		users TEXT,
		groups TEXT,
		domains TEXT,
		dmview BOOLEAN,
		total_calls INTEGER,
		failed_calls INTEGER,
		created_at DATETIME,
		updated_at DATETIME
	);
	CREATE TABLE webhook_audit_logs (
		id INTEGER NOT NULL PRIMARY KEY,
		route_code VARCHAR(255) NOT NULL,
		payload TEXT NOT NULL,
		status VARCHAR(50) NOT NULL,
		message TEXT,
		client_ip VARCHAR(50),
		called_at DATETIME
	);
	CREATE TABLE webhook_system_config (
		"key" VARCHAR(255) NOT NULL PRIMARY KEY,
		value TEXT NOT NULL
	);
	CREATE TABLE webhook_field_maps (
		id INTEGER NOT NULL PRIMARY KEY,
		raw_field VARCHAR(255) NOT NULL UNIQUE,
		mapped_field VARCHAR(255) NOT NULL
	);
	`
	if _, err := rawDB.Exec(legacyDDL); err != nil {
		t.Fatalf("exec legacy DDL: %v", err)
	}

	// Insert legacy PBKDF2-SHA256 root password matching Python hashlib.pbkdf2_hmac("sha256", ..., 100_000)
	salt := "0123456789abcdef0123456789abcdef"
	plainPwd := "secret-prod-pass"
	hashHex := hex.EncodeToString(pbkdf2.Key([]byte(plainPwd), []byte(salt), 100_000, 32, sha256.New))

	_, err = rawDB.Exec(`
		INSERT INTO webhook_routes (code, name, path, token, verify_token, users, groups, domains, dmview, total_calls, failed_calls, created_at, updated_at)
		VALUES ('prod-alert', 'Production Alert', 'p-123', 'tok-abc', 'header', '["10001"]', '["20002"]', '["hooks.example.com"]', 0, 42, 3, '2026-03-01 10:20:30.123456', '2026-03-02 11:22:33');
		INSERT INTO webhook_templates (name, description, content, created_at, updated_at)
		VALUES ('deploy', 'Deploy notice', '[{_code}] {title}', '2026-03-01 08:00:00.654321', '2026-03-01 09:00:00');
		INSERT INTO webhook_audit_logs (route_code, payload, status, message, client_ip, called_at)
		VALUES ('prod-alert', '{"title":"ok"}', 'success', '0/2 fails', '10.0.0.1', '2026-03-02 12:00:00.000123');
		INSERT INTO webhook_system_config ("key", value) VALUES ('secure_mode', 'true');
		INSERT INTO webhook_system_config ("key", value) VALUES ('nginx_mode', 'true');
		INSERT INTO webhook_system_config ("key", value) VALUES ('webui_password_salt', '`+salt+`');
		INSERT INTO webhook_system_config ("key", value) VALUES ('webui_password_hash', '`+hashHex+`');
		INSERT INTO webhook_field_maps (raw_field, mapped_field) VALUES ('title', '标题');
	`)
	if err != nil {
		t.Fatalf("insert legacy rows: %v", err)
	}
	_ = rawDB.Close()

	// Write legacy field_maps.json
	jsonData := map[string]any{
		"map_word": map[string]string{
			"title":   "不应该覆盖DB里的",
			"message": "内容",
		},
		"blackword": []map[string]string{
			{"word": "badword", "mapped": "***", "match_type": "模糊"},
			{"word": "exact", "mapped": "REPLACED", "match_type": "严格"},
		},
	}
	rawJSON, _ := json.Marshal(jsonData)
	if err := os.WriteFile(filepath.Join(tmpDir, "field_maps.json"), rawJSON, 0o644); err != nil {
		t.Fatalf("write field_maps.json: %v", err)
	}

	// Open with YukiNoticer Store + Migrate + Seed
	cfg := config.Default()
	cfg.Database.Driver = "sqlite"
	cfg.Database.DSN = dbPath
	cfg.Storage.DataDir = tmpDir

	store, err := Open(cfg.Database)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer store.Close()

	ctx := context.Background()
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if err := store.Seed(ctx, cfg); err != nil {
		t.Fatalf("Seed: %v", err)
	}

	// Verify route reading + missing legacy columns migrated cleanly
	route, err := store.GetRouteByCode(ctx, "prod-alert")
	if err != nil {
		t.Fatalf("GetRouteByCode: %v", err)
	}
	if route.DMView {
		t.Fatalf("expected dmview=false, got true")
	}
	if route.VerifyToken != "header" || route.TotalCalls != 42 || route.FailedCalls != 3 {
		t.Fatalf("unexpected route fields: %+v", route)
	}
	if !route.Enabled {
		t.Fatalf("expected default extension enabled=true for legacy route")
	}
	if route.CreatedAt.Year() != 2026 || route.CreatedAt.Month() != 3 {
		t.Fatalf("unexpected parsed created_at: %v", route.CreatedAt)
	}

	// Verify force_template stays string in SQLite/MySQL/Postgres
	route.ForceTemplate = true
	if err := store.UpdateRoute(ctx, route.Code, route); err != nil {
		t.Fatalf("UpdateRoute: %v", err)
	}
	var rawForce string
	if err := store.QueryRow(ctx, `SELECT force_template FROM webhook_routes WHERE code = 'prod-alert'`).Scan(&rawForce); err != nil {
		t.Fatalf("scan force_template raw: %v", err)
	}
	if rawForce != "true" {
		t.Fatalf("expected force_template stored as 'true', got %q", rawForce)
	}

	// Verify atomic counter increment
	if err := store.IncrementRouteCalls(ctx, "prod-alert", 2, 1); err != nil {
		t.Fatalf("IncrementRouteCalls: %v", err)
	}
	updated, _ := store.GetRouteByCode(ctx, "prod-alert")
	if updated.TotalCalls != 44 || updated.FailedCalls != 4 {
		t.Fatalf("expected 44/4 calls, got %d/%d", updated.TotalCalls, updated.FailedCalls)
	}

	// Verify field_maps.json import didn't overwrite DB row
	fmaps, err := store.GetFieldMapsDict(ctx)
	if err != nil {
		t.Fatalf("GetFieldMapsDict: %v", err)
	}
	if fmaps["title"] != "标题" || fmaps["message"] != "内容" {
		t.Fatalf("unexpected field maps: %+v", fmaps)
	}

	// Verify blackwords imported
	bws, err := store.ListBlackWords(ctx)
	if err != nil || len(bws) != 2 {
		t.Fatalf("expected 2 blackwords, got %d (err=%v)", len(bws), err)
	}

	// Verify legacy PBKDF2 root password works immediately
	admin, err := store.GetUserByUsername(ctx, "admin")
	if err != nil {
		t.Fatalf("expected seeded admin user: %v", err)
	}
	if !VerifyPassword(admin.PasswordHash, plainPwd) {
		t.Fatalf("legacy PBKDF2 password verification failed")
	}
	if VerifyPassword(admin.PasswordHash, "wrong-password") {
		t.Fatalf("wrong password unexpectedly verified")
	}

	// Verify templates & audit logs
	tpl, err := store.GetTemplateByName(ctx, "deploy")
	if err != nil || tpl.Content != "[{_code}] {title}" {
		t.Fatalf("unexpected template: %+v err=%v", tpl, err)
	}
	logs, total, err := store.ListAuditLogs(ctx, AuditLogFilter{Page: 1, PageSize: 10})
	if err != nil || total != 1 || logs[0].RouteCode != "prod-alert" {
		t.Fatalf("unexpected logs: total=%d err=%v", total, err)
	}
	if !store.GetSystemBool(ctx, "secure_mode", false) {
		t.Fatalf("expected secure_mode=true")
	}
}

func TestEncryptionCacheJobsChannelsAndPruning(t *testing.T) {
	ctx := context.Background()
	cfg := config.Default()
	cfg.Database.Driver = "sqlite"
	cfg.Database.DSN = filepath.Join(t.TempDir(), "opt.db")
	store, err := Open(cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}

	c, err := crypto.NewCipher("test-master-key")
	if err != nil {
		t.Fatal(err)
	}
	store.SetCipher(c)

	// 1. Secret encryption at rest for notification channel
	ch := &NotificationChannel{
		Name:       "Feishu Ops",
		Kind:       "feishu",
		Enabled:    true,
		WebhookURL: "https://open.feishu.cn/open-apis/bot/v2/hook/abc",
		Secret:     "feishu-hmac-secret",
	}
	if err := store.CreateNotificationChannel(ctx, ch); err != nil {
		t.Fatal(err)
	}
	var rawSec string
	if err := store.QueryRow(ctx, `SELECT secret FROM yn_notification_channels WHERE id = ?`, ch.ID).Scan(&rawSec); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(rawSec, "enc:v1:") {
		t.Fatalf("expected encrypted secret in DB, got %q", rawSec)
	}
	gotCh, err := store.GetNotificationChannel(ctx, ch.ID)
	if err != nil || gotCh.Secret != "feishu-hmac-secret" || !gotCh.HasSecret {
		t.Fatalf("decrypted channel mismatch: %+v err=%v", gotCh, err)
	}

	// 2. Cache invalidation for field maps
	_ = store.UpsertFieldMap(ctx, "k1", "v1")
	m1, _ := store.GetFieldMapsDict(ctx)
	if m1["k1"] != "v1" {
		t.Fatalf("expected k1=v1, got %+v", m1)
	}
	_ = store.UpsertFieldMap(ctx, "k1", "v2")
	m2, _ := store.GetFieldMapsDict(ctx)
	if m2["k1"] != "v2" {
		t.Fatalf("expected cache invalidated k1=v2, got %+v", m2)
	}

	// 3. Persistent delivery job lifecycle + crash recovery + replay
	j := &DeliveryJob{RouteCode: "r1", Payload: `{"msg":"hi"}`, MaxAttempts: 2}
	if err := store.CreateDeliveryJob(ctx, j); err != nil {
		t.Fatal(err)
	}
	claimed, err := store.ClaimDueJobs(ctx, 10)
	if err != nil || len(claimed) != 1 || claimed[0].Attempts != 1 {
		t.Fatalf("expected 1 claimed job attempt=1, got %+v err=%v", claimed, err)
	}
	// Simulate crash recovery
	recovered, err := store.RecoverStuckJobs(ctx)
	if err != nil || recovered != 1 {
		t.Fatalf("expected 1 recovered job, got %d err=%v", recovered, err)
	}
	if err := store.MarkJobDeadLetter(ctx, j.ID, "offline"); err != nil {
		t.Fatal(err)
	}
	dlCount, _ := store.CountDeliveryJobsByStatus(ctx, JobStatusDeadLetter)
	if dlCount != 1 {
		t.Fatalf("expected 1 dead_letter job, got %d", dlCount)
	}
	if err := store.ReplayDeliveryJob(ctx, j.ID); err != nil {
		t.Fatal(err)
	}
	gotJ, _ := store.GetDeliveryJob(ctx, j.ID)
	if gotJ.Status != JobStatusPending || gotJ.Attempts != 0 {
		t.Fatalf("expected replayed job pending attempts=0, got %+v", gotJ)
	}

	// 4. Audit log retention pruning
	oldTime := time.Now().UTC().AddDate(0, 0, -40)
	_ = store.InsertAuditLog(ctx, &AuditLog{RouteCode: "r1", Payload: "{}", Status: "success", CalledAt: oldTime})
	_ = store.InsertAuditLog(ctx, &AuditLog{RouteCode: "r1", Payload: "{}", Status: "success", CalledAt: time.Now().UTC()})
	_ = store.InsertAuditLog(ctx, &AuditLog{RouteCode: "r1", Payload: "{}", Status: "success", CalledAt: time.Now().UTC()})
	deleted, err := store.PruneAuditLogs(ctx, 30, 1)
	if err != nil || deleted != 2 {
		t.Fatalf("expected 2 pruned logs, got %d err=%v", deleted, err)
	}
}

func TestWorkspaceChannelsAndOneBot(t *testing.T) {
	ctx := context.Background()
	cfg := config.Default()
	cfg.Database.Driver = "sqlite"
	cfg.Database.DSN = filepath.Join(t.TempDir(), "ws_channels.db")
	cfg.Storage.DataDir = t.TempDir()

	store, err := Open(cfg.Database)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := store.Seed(ctx, cfg); err != nil {
		t.Fatalf("seed: %v", err)
	}

	ws := &Workspace{ID: "ops-ws", Name: "Ops Workspace", Description: "Ops"}
	if err := store.CreateWorkspace(ctx, ws); err != nil {
		t.Fatalf("create workspace: %v", err)
	}

	ob := &OneBotConnection{
		ID:          "ob-ops",
		Name:        "Ops Bot",
		Mode:        "ws_server",
		Enabled:     true,
		WorkspaceID: "ops-ws",
	}
	if err := store.CreateOneBotConnection(ctx, ob); err != nil {
		t.Fatalf("create onebot: %v", err)
	}

	ch := &NotificationChannel{
		ID:          "ch-ops",
		Name:        "Ops Feishu",
		Kind:        "feishu",
		Enabled:     true,
		WebhookURL:  "https://example.com/hook",
		WorkspaceID: "ops-ws",
	}
	if err := store.CreateNotificationChannel(ctx, ch); err != nil {
		t.Fatalf("create channel: %v", err)
	}

	gotOB, err := store.GetOneBotConnection(ctx, "ob-ops")
	if err != nil || gotOB.WorkspaceID != "ops-ws" {
		t.Fatalf("expected onebot workspace ops-ws, got %+v err=%v", gotOB, err)
	}
	gotCh, err := store.GetNotificationChannel(ctx, "ch-ops")
	if err != nil || gotCh.WorkspaceID != "ops-ws" {
		t.Fatalf("expected channel workspace ops-ws, got %+v err=%v", gotCh, err)
	}

	workspaces, err := store.ListWorkspaces(ctx)
	if err != nil {
		t.Fatalf("list workspaces: %v", err)
	}
	var found bool
	for _, item := range workspaces {
		if item.ID == "ops-ws" {
			found = true
			if item.ItemCount != 2 {
				t.Fatalf("expected ops-ws ItemCount=2, got %d", item.ItemCount)
			}
		}
	}
	if !found {
		t.Fatalf("ops-ws not found in ListWorkspaces")
	}

	if err := store.DeleteWorkspace(ctx, "ops-ws"); err != nil {
		t.Fatalf("delete workspace: %v", err)
	}
	gotOB, err = store.GetOneBotConnection(ctx, "ob-ops")
	if err != nil || gotOB.WorkspaceID != "default" {
		t.Fatalf("expected onebot reset to default, got %+v err=%v", gotOB, err)
	}
	gotCh, err = store.GetNotificationChannel(ctx, "ch-ops")
	if err != nil || gotCh.WorkspaceID != "default" {
		t.Fatalf("expected channel reset to default, got %+v err=%v", gotCh, err)
	}
}

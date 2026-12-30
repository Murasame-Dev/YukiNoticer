package admin

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"yukinoticer/internal/db"
	"yukinoticer/internal/settings"
	"yukinoticer/internal/webhook"
)

func TestRuntimeLimitsReflectSQLiteAndExcludeSecrets(t *testing.T) {
	api, store, h, cookie := newTestAdminAPI(t)
	api.dispatcher = webhook.NewDispatcherWithNotifier(store, nil, nil, nil, api.cfg.Worker.Concurrency, api.settings, nil)
	api.cfg.Security.MasterKey = "never-echo-key"
	api.cfg.Security.MetricsToken = "never-echo-token"
	api.cfg.Database.DSN = "never-echo-dsn"
	req := httptest.NewRequest(http.MethodGet, "/api/settings/system", nil)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "never-echo-") {
		t.Fatal("runtime response failed or included secrets")
	}
	var result struct {
		Runtime runtimeLimits `json:"runtime"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	limits := result.Runtime
	if limits.Workers != 4 || limits.ConfiguredWorkers != 16 || limits.Connections != 1 || limits.ConfiguredConnections != 20 || limits.MaxBodyBytes != 2097152 || limits.NotificationTimeoutMs != 15000 {
		t.Errorf("runtime limits = %+v", limits)
	}
}

func TestSystemPolicyPatchAndDelivery(t *testing.T) {
	api, store, h, cookie := newTestAdminAPI(t)
	ctx := t.Context()
	patch := func(body string, status int) settings.Policy {
		t.Helper()
		req := httptest.NewRequest(http.MethodPatch, "/api/settings/system", strings.NewReader(body))
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("got %d want %d: %s", rec.Code, status, rec.Body.String())
		}
		var p settings.Policy
		if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	disp := webhook.NewDispatcherWithNotifier(store, nil, nil, nil, 1, api.settings, nil)
	submit := func() *db.DeliveryJob {
		t.Helper()
		j, err := disp.Submit(ctx, webhook.DeliveryJob{RouteCode: "test", RawPayloadJSON: "{}"})
		if err != nil {
			t.Fatal(err)
		}
		return j
	}
	first := submit()
	got := patch(`{"delivery_retries":0,"retry_backoff_ms":200,"log_retention_days":0,"log_max_rows":0,"prune_interval_min":5,"succeeded_job_retention_days":2}`, 200)
	want := settings.Policy{RetryBackoffMs: 200, PruneIntervalMin: 5, SucceededJobRetentionDays: 2}
	if got != want || api.settings.Snapshot() != want {
		t.Fatalf("unexpected policy: %+v", got)
	}
	if got := patch(`{"font_en":"Arial"}`, 200); got != want {
		t.Fatalf("unrelated patch changed policy: %+v", got)
	}
	for _, body := range []string{`{"delivery_retries":31,"font_en":"bad"}`, `{"log_max_rows":-1}`, `{"retry_backoff_ms":0}`, `{"prune_interval_min":0}`, `{"succeeded_job_retention_days":0}`} {
		patch(body, 400)
	}
	if v, err := store.GetSystemConfig(ctx, "font_en"); err != nil || v != "Arial" {
		t.Fatalf("invalid patch leaked: %q %v", v, err)
	}
	old, err := store.GetDeliveryJob(ctx, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if next := submit(); old.MaxAttempts != 3 || next.MaxAttempts != 1 {
		t.Fatalf("old/new attempts: %d/%d", old.MaxAttempts, next.MaxAttempts)
	}
	if _, err := store.Exec(ctx, `UPDATE yn_delivery_jobs SET status = ?, updated_at = ? WHERE id = ?`, db.JobStatusSucceeded, db.FlexTime{Time: time.Now().UTC().AddDate(0, 0, -3)}, first.ID); err != nil {
		t.Fatal(err)
	}
	if _, jobs, err := api.settings.Prune(ctx); err != nil || jobs != 1 {
		t.Fatalf("pruned jobs=%d err=%v", jobs, err)
	}
	if _, err := store.Exec(ctx, `CREATE TRIGGER reject_policy BEFORE INSERT ON webhook_system_config WHEN NEW."key" = 'retry_backoff_ms' BEGIN SELECT RAISE(ABORT, 'test'); END`); err != nil {
		t.Fatal(err)
	}
	patch(`{"delivery_retries":3,"retry_backoff_ms":1000}`, 500)
	reload, err := settings.New(ctx, store)
	if err != nil {
		t.Fatal(err)
	}
	if reload.Snapshot() != want || api.settings.Snapshot() != want {
		t.Fatal("failed write changed policy")
	}
}

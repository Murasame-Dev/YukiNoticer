package settings

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"yukinoticer/internal/config"
	"yukinoticer/internal/db"
)

func TestUpgradeAndReopenWithOldYAML(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "legacy.yaml")
	// The obsolete queue_size field must not block upgrades.
	if err := os.WriteFile(file, []byte(`worker:
  queue_size: 2048
  delivery_retries: 3
  retry_backoff_ms: 1000
retention:
  log_retention_days: 90
  log_max_rows: 0
  prune_interval_min: 20
`), 0600); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	open := func() *Manager {
		t.Helper()
		cfg, _, err := config.Load([]string{"--config", file, "--db-dsn", filepath.Join(dir, "test.db"), "--data-dir", dir})
		if err != nil {
			t.Fatal(err)
		}
		store, err := db.Open(cfg.Database)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = store.Close() })
		if err := store.Migrate(ctx); err != nil {
			t.Fatal(err)
		}
		if err := store.Seed(ctx, cfg); err != nil {
			t.Fatal(err)
		}
		m, err := New(ctx, store)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	m := open()
	want := Policy{DeliveryRetries: 3, RetryBackoffMs: 1000, LogRetentionDays: 90, LogMaxRows: 0, PruneIntervalMin: 20, SucceededJobRetentionDays: 7}
	if got := m.Snapshot(); got != want {
		t.Fatalf("after migration: %+v", got)
	}
	want.DeliveryRetries = 0
	want.PruneIntervalMin = 10
	if err := m.Update(ctx, Patch{DeliveryRetries: &want.DeliveryRetries, PruneIntervalMin: &want.PruneIntervalMin}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-m.intervalChanged:
	default:
		t.Fatal("missing timer reset")
	}
	if err := m.store.Close(); err != nil {
		t.Fatal(err)
	}
	if got := open().Snapshot(); got != want {
		t.Fatalf("after restart: %+v", got)
	}
}

func TestCleanerReschedules(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := &Manager{intervalChanged: make(chan struct{}, 1)}
		m.current.Store(&Policy{PruneIntervalMin: 360})
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		calls := 0
		go m.RunCleaner(ctx, func() { calls++ })
		synctest.Wait()
		if calls != 1 {
			t.Fatal("expected startup cleanup")
		}
		m.current.Store(&Policy{PruneIntervalMin: 2})
		m.intervalChanged <- struct{}{}
		synctest.Wait()
		time.Sleep(121 * time.Second)
		synctest.Wait()
		if calls != 2 {
			t.Fatalf("expected reschedule, got %d cleanups", calls)
		}
	})
}

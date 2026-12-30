// Package settings owns the live delivery and retention policy for one process.
package settings

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"yukinoticer/internal/config"
	"yukinoticer/internal/db"
)

type Policy struct {
	LogRetentionDays          int `json:"log_retention_days"`
	LogMaxRows                int `json:"log_max_rows"`
	PruneIntervalMin          int `json:"prune_interval_min"`
	SucceededJobRetentionDays int `json:"succeeded_job_retention_days"`
	DeliveryRetries           int `json:"delivery_retries"`
	RetryBackoffMs            int `json:"retry_backoff_ms"`
}

type Patch struct {
	LogRetentionDays          *int    `json:"log_retention_days"`
	LogMaxRows                *int    `json:"log_max_rows"`
	PruneIntervalMin          *int    `json:"prune_interval_min"`
	SucceededJobRetentionDays *int    `json:"succeeded_job_retention_days"`
	DeliveryRetries           *int    `json:"delivery_retries"`
	RetryBackoffMs            *int    `json:"retry_backoff_ms"`
	SecureMode                *bool   `json:"secure_mode"`
	NginxMode                 *bool   `json:"nginx_mode"`
	FontEN                    *string `json:"font_en"`
	FontZH                    *string `json:"font_zh"`
	TrustedProxies            *string `json:"trusted_proxies"`
}

type field struct {
	key           string
	value, update *int
	min, max      int
}

func (p *Policy) fields(u Patch) []field {
	return []field{
		{"log_retention_days", &p.LogRetentionDays, u.LogRetentionDays, 0, 36500},
		{"log_max_rows", &p.LogMaxRows, u.LogMaxRows, 0, 2147483647},
		{"prune_interval_min", &p.PruneIntervalMin, u.PruneIntervalMin, 1, 525600},
		{"succeeded_job_retention_days", &p.SucceededJobRetentionDays, u.SucceededJobRetentionDays, 1, 36500},
		{"delivery_retries", &p.DeliveryRetries, u.DeliveryRetries, 0, 30},
		{"retry_backoff_ms", &p.RetryBackoffMs, u.RetryBackoffMs, 1, 120000},
	}
}

var ErrInvalid = errors.New("invalid system setting")

type Manager struct {
	store           *db.Store
	mu              sync.Mutex
	current         atomic.Pointer[Policy]
	intervalChanged chan struct{}
}

func New(ctx context.Context, store *db.Store) (*Manager, error) {
	defaults := config.Default()
	p := Policy{
		LogRetentionDays:          defaults.Retention.LogRetentionDays,
		LogMaxRows:                defaults.Retention.LogMaxRows,
		PruneIntervalMin:          defaults.Retention.PruneIntervalMin,
		SucceededJobRetentionDays: 7,
		DeliveryRetries:           defaults.Worker.DeliveryRetries,
		RetryBackoffMs:            defaults.Worker.RetryBackoffMs,
	}
	for _, f := range p.fields(Patch{}) {
		raw, found, err := store.LookupSystemConfig(ctx, f.key)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", f.key, err)
		}
		if !found {
			continue
		}
		n, err := strconv.Atoi(strings.TrimSpace(raw))
		// Do not silently shorten an existing retention window. Older versions
		// did not enforce the WebUI upper limits, so preserve larger values.
		if err != nil || n < f.min || (f.key == "prune_interval_min" && n > int((1<<63-1)/time.Minute)) {
			return nil, fmt.Errorf("%w: stored %s", ErrInvalid, f.key)
		}
		*f.value = n
	}
	m := &Manager{store: store, intervalChanged: make(chan struct{}, 1)}
	m.current.Store(&p)
	return m, nil
}

func (m *Manager) Snapshot() Policy { return *m.current.Load() }

// Update serializes read-modify-write, committing the whole PATCH before
// publishing it to workers. A missing field is distinct from an explicit zero.
func (m *Manager) Update(ctx context.Context, u Patch) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	next := m.Snapshot()
	oldInterval := next.PruneIntervalMin
	values := make(map[string]string)
	for _, f := range next.fields(u) {
		if f.update == nil {
			continue
		}
		n := *f.update
		if n < f.min || n > f.max {
			return fmt.Errorf("%w: %s must be between %d and %d", ErrInvalid, f.key, f.min, f.max)
		}
		*f.value = n
		values[f.key] = strconv.Itoa(n)
	}
	if u.SecureMode != nil {
		values["secure_mode"] = strconv.FormatBool(*u.SecureMode)
	}
	if u.NginxMode != nil {
		values["nginx_mode"] = strconv.FormatBool(*u.NginxMode)
	}
	if u.FontEN != nil {
		values["font_en"] = strings.TrimSpace(*u.FontEN)
	}
	if u.FontZH != nil {
		values["font_zh"] = strings.TrimSpace(*u.FontZH)
	}
	if u.TrustedProxies != nil {
		values["trusted_proxies"] = strings.TrimSpace(*u.TrustedProxies)
	}
	if len(values) == 0 {
		return nil
	}
	if err := m.store.SetSystemConfigs(ctx, values); err != nil {
		return err
	}
	m.current.Store(&next)
	if next.PruneIntervalMin != oldInterval {
		select {
		case m.intervalChanged <- struct{}{}:
		default:
		}
	}
	return nil
}

func (m *Manager) Prune(ctx context.Context) (logs, jobs int64, err error) {
	p := m.Snapshot()
	logs, err = m.store.PruneAuditLogs(ctx, p.LogRetentionDays, p.LogMaxRows)
	if err != nil {
		return logs, 0, err
	}
	jobs, err = m.store.PruneOldJobs(ctx, p.SucceededJobRetentionDays)
	return logs, jobs, err
}

// RunCleaner runs once at startup, then resets the schedule on interval changes.
func (m *Manager) RunCleaner(ctx context.Context, run func()) {
	interval := func() time.Duration { return time.Duration(m.Snapshot().PruneIntervalMin) * time.Minute }
	run()
	ticker := time.NewTicker(interval())
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-m.intervalChanged:
			ticker.Reset(interval())
		case <-ticker.C:
			run()
		}
	}
}

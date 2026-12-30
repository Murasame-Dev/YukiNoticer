package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"yukinoticer/internal/config"
	"yukinoticer/internal/db"
	"yukinoticer/internal/middleware"
	"yukinoticer/internal/webhook"
)

const ExtraPortsConfigKey = "extra_webhook_ports"
const ShareWebhookConfigKey = "share_webhook_on_admin"

type ListenerInfo struct {
	ID        string `json:"id"`
	Addr      string `json:"addr"`
	Role      string `json:"role"`   // "primary" | "webhook_only"
	Source    string `json:"source"` // "config" | "managed"
	Enabled   bool   `json:"enabled"`
	Listening bool   `json:"listening"`
	Error     string `json:"error,omitempty"`
}

type managedPortConfig struct {
	ID      string `json:"id"`
	Addr    string `json:"addr"`
	Enabled bool   `json:"enabled"`
}

type extraListener struct {
	id      string
	addr    string
	source  string
	enabled bool
	srv     *http.Server
	ln      net.Listener
	err     string
}

type Manager struct {
	cfg     *config.Config
	store   *db.Store
	cors    *middleware.CORSManager
	webhook *webhook.Handler
	logger  *slog.Logger

	shareWebhook atomic.Bool
	shareSource  string // protected by mu; read together with the active value
	primarySrv   *http.Server
	primaryLn    net.Listener

	mu          sync.Mutex
	extras      map[string]*extraListener
	metricsHdlr http.Handler
	version     string
}

func (m *Manager) SetMetricsHandler(h http.Handler) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.metricsHdlr = h
}

func (m *Manager) SetVersion(v string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v = strings.TrimSpace(v)
	if v == "" {
		v = "dev"
	}
	m.version = v
}

func NewManager(cfg *config.Config, store *db.Store, cors *middleware.CORSManager, wh *webhook.Handler, logger *slog.Logger) *Manager {
	if logger == nil {
		logger = slog.Default()
	}
	m := &Manager{
		cfg:     cfg,
		store:   store,
		cors:    cors,
		webhook: wh,
		logger:  logger,
		extras:  make(map[string]*extraListener),
	}
	share := cfg.Server.ShareWebhookOnAdmin
	m.shareSource = "config"
	if cfg.Server.ForceDisableAdminWebhook {
		share = false
		m.shareSource = "forced"
	} else if cfg.Server.ShareWebhookCLI {
		m.shareSource = "cli"
	} else if store != nil {
		if raw, err := store.GetSystemConfig(context.Background(), ShareWebhookConfigKey); err != nil {
			logger.Error("cannot load webhook sharing policy; disabling ingestion on admin port", "err", err)
			share = false
			m.shareSource = "unavailable"
		} else if strings.TrimSpace(raw) != "" {
			m.shareSource = "database"
			share = strings.EqualFold(strings.TrimSpace(raw), "true") || strings.TrimSpace(raw) == "1"
		}
	}
	m.shareWebhook.Store(share)
	return m
}

func (m *Manager) ShareWebhookOnAdmin() bool {
	return m.shareWebhook.Load()
}

func (m *Manager) ShareWebhookStatus() (enabled bool, source string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.shareWebhook.Load(), m.shareSource
}

func (m *Manager) ShareWebhookLocked() bool {
	return m.cfg.Server.ShareWebhookCLI || m.cfg.Server.ForceDisableAdminWebhook
}

func (m *Manager) SetShareWebhookOnAdmin(ctx context.Context, share bool) error {
	if m.ShareWebhookLocked() {
		return errors.New("webhook sharing is locked by deployment settings")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	val := "false"
	if share {
		val = "true"
	}
	if err := m.store.SetSystemConfig(ctx, ShareWebhookConfigKey, val); err != nil {
		return err
	}
	m.shareSource = "database"
	m.shareWebhook.Store(share)
	return nil
}

func (m *Manager) BuildPrimaryHandler(adminHandler http.Handler, wsHandler http.HandlerFunc, httpPostHandler http.HandlerFunc, spaHandler http.Handler) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		m.mu.Lock()
		ver := m.version
		m.mu.Unlock()
		if ver == "" {
			ver = "dev"
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"status":  "ok",
			"service": "yukinoticer",
			"version": ver,
		})
	})

	// Admin plane API wrapped with admin CORS middleware
	mux.Handle("/api/", m.cors.Middleware("admin")(adminHandler))

	// Optional Prometheus metrics endpoint (primary port only)
	m.mu.Lock()
	mh := m.metricsHdlr
	m.mu.Unlock()
	if mh != nil {
		mux.Handle("GET /metrics", mh)
	}

	// OneBot v11 transport endpoints
	mux.HandleFunc("GET /onebot/v11/ws", wsHandler)
	mux.HandleFunc("GET /onebot/v11/ws/{id}", wsHandler)
	mux.HandleFunc("POST /onebot/v11/http", httpPostHandler)
	mux.HandleFunc("POST /onebot/v11/http/{id}", httpPostHandler)

	// Conditional webhook endpoint on shared primary port
	whCORS := m.cors.Middleware("webhook")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !m.shareWebhook.Load() {
			m.webhook.HandleNotFound(w, r)
			return
		}
		m.webhook.HandleWebhook(w, r)
	}))
	mux.Handle("/webhook/{path}", whCORS)

	// SPA fallback
	mux.Handle("/", spaHandler)
	return mux
}

func (m *Manager) BuildWebhookOnlyHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /webhook/{path}", m.webhook.HandleWebhook)
	mux.HandleFunc("OPTIONS /webhook/{path}", func(w http.ResponseWriter, r *http.Request) {
		// Handled by CORS middleware
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if m.store.GetSystemBool(r.Context(), "secure_mode", false) {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok","role":"webhook_only"}`))
	})
	mux.HandleFunc("/", m.webhook.HandleNotFound)
	return m.cors.Middleware("webhook")(mux)
}

func (m *Manager) StartPrimary(handler http.Handler) error {
	ln, err := net.Listen("tcp", m.cfg.Server.Listen)
	if err != nil {
		return fmt.Errorf("listen primary %q: %w", m.cfg.Server.Listen, err)
	}
	srv := &http.Server{
		Addr:         ln.Addr().String(),
		Handler:      handler,
		ReadTimeout:  time.Duration(m.cfg.Server.ReadTimeoutSec) * time.Second,
		WriteTimeout: time.Duration(m.cfg.Server.WriteTimeoutSec) * time.Second,
	}
	m.mu.Lock()
	m.primaryLn = ln
	m.primarySrv = srv
	m.mu.Unlock()

	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			m.logger.Error("primary server error", "addr", ln.Addr().String(), "err", err)
		}
	}()
	return nil
}

func (m *Manager) PrimaryAddr() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.primaryLn != nil {
		return m.primaryLn.Addr().String()
	}
	return m.cfg.Server.Listen
}

func (m *Manager) StartExtras(ctx context.Context) error {
	// 1. From config file / CLI flags
	for i, addr := range m.cfg.Server.WebhookPorts {
		addr = strings.TrimSpace(addr)
		if addr == "" || addr == m.cfg.Server.Listen {
			continue
		}
		id := fmt.Sprintf("cfg-%d", i+1)
		m.mu.Lock()
		ex := &extraListener{id: id, addr: addr, source: "config", enabled: true}
		m.extras[id] = ex
		m.startExtraLocked(ex)
		m.mu.Unlock()
	}

	// 2. From DB managed extra ports
	managed, err := m.loadManagedPorts(ctx)
	if err != nil {
		return err
	}
	m.mu.Lock()
	for _, mc := range managed {
		if mc.Addr == "" || mc.Addr == m.cfg.Server.Listen {
			continue
		}
		ex := &extraListener{id: mc.ID, addr: mc.Addr, source: "managed", enabled: mc.Enabled}
		m.extras[mc.ID] = ex
		if mc.Enabled {
			m.startExtraLocked(ex)
		}
	}
	m.mu.Unlock()
	return nil
}

func (m *Manager) startExtraLocked(ex *extraListener) {
	if ex.srv != nil {
		return
	}
	ln, err := net.Listen("tcp", ex.addr)
	if err != nil {
		ex.err = err.Error()
		m.logger.Error("webhook-only listener bind failed", "id", ex.id, "addr", ex.addr, "err", err)
		return
	}
	srv := &http.Server{
		Addr:         ln.Addr().String(),
		Handler:      m.BuildWebhookOnlyHandler(),
		ReadTimeout:  time.Duration(m.cfg.Server.ReadTimeoutSec) * time.Second,
		WriteTimeout: time.Duration(m.cfg.Server.WriteTimeoutSec) * time.Second,
	}
	ex.ln = ln
	ex.srv = srv
	ex.err = ""
	go func(id string, addr string) {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			m.mu.Lock()
			if cur, ok := m.extras[id]; ok {
				cur.err = err.Error()
				cur.srv = nil
				cur.ln = nil
			}
			m.mu.Unlock()
			m.logger.Error("webhook-only listener error", "id", id, "addr", addr, "err", err)
		}
	}(ex.id, ln.Addr().String())
}

func (m *Manager) stopExtraLocked(ex *extraListener) {
	if ex.srv == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = ex.srv.Shutdown(ctx)
	ex.srv = nil
	ex.ln = nil
}

func (m *Manager) ListListeners() []ListenerInfo {
	m.mu.Lock()
	defer m.mu.Unlock()

	primaryAddr := m.cfg.Server.Listen
	primaryListening := m.primarySrv != nil
	if m.primaryLn != nil {
		primaryAddr = m.primaryLn.Addr().String()
	}

	out := []ListenerInfo{
		{
			ID:        "primary",
			Addr:      primaryAddr,
			Role:      "primary",
			Source:    "config",
			Enabled:   true,
			Listening: primaryListening,
		},
	}

	for _, ex := range m.extras {
		addr := ex.addr
		if ex.ln != nil {
			addr = ex.ln.Addr().String()
		}
		out = append(out, ListenerInfo{
			ID:        ex.id,
			Addr:      addr,
			Role:      "webhook_only",
			Source:    ex.source,
			Enabled:   ex.enabled,
			Listening: ex.srv != nil,
			Error:     ex.err,
		})
	}
	return out
}

func (m *Manager) ActiveWebhookPortCount() int {
	n := 0
	for _, info := range m.ListListeners() {
		if info.Role == "primary" && m.shareWebhook.Load() && info.Listening {
			n++
		} else if info.Role == "webhook_only" && info.Listening {
			n++
		}
	}
	return n
}

func (m *Manager) AddManagedListener(ctx context.Context, addr string) (*ListenerInfo, error) {
	addr = normalizeListenAddr(addr)
	if addr == "" {
		return nil, errors.New("listen address must not be empty")
	}
	if addr == m.cfg.Server.Listen {
		return nil, errors.New("address conflicts with primary server")
	}

	m.mu.Lock()
	for _, ex := range m.extras {
		if ex.addr == addr {
			m.mu.Unlock()
			return nil, errors.New("listener address already exists")
		}
	}
	id := fmt.Sprintf("wl-%d", time.Now().UnixNano())
	ex := &extraListener{id: id, addr: addr, source: "managed", enabled: true}
	m.extras[id] = ex
	m.startExtraLocked(ex)
	info := ListenerInfo{
		ID:        ex.id,
		Addr:      ex.addr,
		Role:      "webhook_only",
		Source:    ex.source,
		Enabled:   ex.enabled,
		Listening: ex.srv != nil,
		Error:     ex.err,
	}
	if ex.ln != nil {
		info.Addr = ex.ln.Addr().String()
	}
	err := m.saveManagedPortsLocked(ctx)
	m.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return &info, nil
}

func (m *Manager) ToggleManagedListener(ctx context.Context, id string, enabled bool) (*ListenerInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ex, ok := m.extras[id]
	if !ok {
		return nil, db.ErrNotFound
	}
	if ex.source != "managed" {
		return nil, errors.New("config-defined listener cannot be modified via UI")
	}
	ex.enabled = enabled
	if enabled {
		m.startExtraLocked(ex)
	} else {
		m.stopExtraLocked(ex)
	}
	if err := m.saveManagedPortsLocked(ctx); err != nil {
		return nil, err
	}
	info := ListenerInfo{
		ID:        ex.id,
		Addr:      ex.addr,
		Role:      "webhook_only",
		Source:    ex.source,
		Enabled:   ex.enabled,
		Listening: ex.srv != nil,
		Error:     ex.err,
	}
	if ex.ln != nil {
		info.Addr = ex.ln.Addr().String()
	}
	return &info, nil
}

func (m *Manager) RemoveManagedListener(ctx context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	ex, ok := m.extras[id]
	if !ok {
		return db.ErrNotFound
	}
	if ex.source != "managed" {
		return errors.New("config-defined listener cannot be removed via UI")
	}
	m.stopExtraLocked(ex)
	delete(m.extras, id)
	return m.saveManagedPortsLocked(ctx)
}

func (m *Manager) ShutdownAll(ctx context.Context) {
	m.mu.Lock()
	primary := m.primarySrv
	m.primarySrv = nil
	extras := make([]*extraListener, 0, len(m.extras))
	for _, ex := range m.extras {
		extras = append(extras, ex)
	}
	m.mu.Unlock()

	if primary != nil {
		_ = primary.Shutdown(ctx)
	}
	for _, ex := range extras {
		if ex.srv != nil {
			_ = ex.srv.Shutdown(ctx)
		}
	}
}

func (m *Manager) loadManagedPorts(ctx context.Context) ([]managedPortConfig, error) {
	raw, err := m.store.GetSystemConfig(ctx, ExtraPortsConfigKey)
	if err != nil || strings.TrimSpace(raw) == "" {
		return nil, err
	}
	var out []managedPortConfig
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil, nil
	}
	return out, nil
}

func (m *Manager) saveManagedPortsLocked(ctx context.Context) error {
	var list []managedPortConfig
	for _, ex := range m.extras {
		if ex.source == "managed" {
			list = append(list, managedPortConfig{
				ID:      ex.id,
				Addr:    ex.addr,
				Enabled: ex.enabled,
			})
		}
	}
	if list == nil {
		list = []managedPortConfig{}
	}
	b, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return m.store.SetSystemConfig(ctx, ExtraPortsConfigKey, string(b))
}

func normalizeListenAddr(addr string) string {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return ""
	}
	if !strings.Contains(addr, ":") {
		return "0.0.0.0:" + addr
	}
	return addr
}

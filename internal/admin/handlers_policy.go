package admin

import (
	"errors"
	"net/http"
	"strings"

	"yukinoticer/internal/settings"
)

// Only expose the non-sensitive limits, never the DSN, tokens, or raw config.
type runtimeLimits struct {
	ConfiguredWorkers     int   `json:"configured_workers"`
	Workers               int   `json:"workers"`
	ConfiguredConnections int   `json:"configured_connections"`
	Connections           int   `json:"connections"`
	MaxBodyBytes          int64 `json:"max_body_bytes"`
	NotificationTimeoutMs int   `json:"notification_timeout_ms"`
}

func (a *API) handleGetSystemSettings(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var result struct {
		settings.Policy
		Runtime                *runtimeLimits `json:"runtime,omitempty"`
		SecureMode             bool           `json:"secure_mode"`
		NginxMode              bool           `json:"nginx_mode"`
		FontEN                 string         `json:"font_en"`
		FontZH                 string         `json:"font_zh"`
		TrustedProxies         string         `json:"trusted_proxies"`
		DBDriver               string         `json:"db_driver"`
		EncryptionEnabled      bool           `json:"encryption_enabled"`
		MetricsTokenConfigured bool           `json:"metrics_token_configured"`
	}
	result.Policy = a.settings.Snapshot()
	if a.dispatcher != nil {
		result.Runtime = &runtimeLimits{
			ConfiguredWorkers:     a.cfg.Worker.Concurrency,
			Workers:               a.dispatcher.Concurrency(),
			ConfiguredConnections: a.cfg.Database.MaxOpenConns,
			Connections:           a.store.SQL.Stats().MaxOpenConnections,
			MaxBodyBytes:          a.cfg.Server.MaxBodyBytes,
			NotificationTimeoutMs: a.cfg.Worker.OneBotTimeoutMs,
		}
	}
	for key, dst := range map[string]*string{"font_en": &result.FontEN, "font_zh": &result.FontZH, "trusted_proxies": &result.TrustedProxies} {
		v, err := a.store.GetSystemConfig(ctx, key)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "Cannot load system settings")
			return
		}
		*dst = v
	}
	for key, dst := range map[string]*bool{"secure_mode": &result.SecureMode, "nginx_mode": &result.NginxMode} {
		v, err := a.store.ReadSystemBool(ctx, key, false)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "Cannot load system settings")
			return
		}
		*dst = v
	}
	result.DBDriver = a.cfg.Database.Driver
	result.EncryptionEnabled = a.store.EncryptionEnabled()
	result.MetricsTokenConfigured = strings.TrimSpace(a.cfg.Security.MetricsToken) != ""
	writeJSON(w, http.StatusOK, result)
}

func (a *API) handleUpdateSystemSettings(w http.ResponseWriter, r *http.Request) {
	var body settings.Patch
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	if err := a.settings.Update(r.Context(), body); err != nil {
		if errors.Is(err, settings.ErrInvalid) {
			writeErr(w, http.StatusBadRequest, err.Error())
		} else {
			writeErr(w, http.StatusInternalServerError, "Cannot save system settings")
		}
		return
	}
	a.handleGetSystemSettings(w, r)
}

package admin

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"yukinoticer/internal/db"
	"yukinoticer/internal/notifier"
	"yukinoticer/internal/webhook"
)

// Persistent delivery queue & dead-letter replay
func (a *API) handleListJobs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	pageSize, _ := strconv.Atoi(q.Get("page_size"))
	items, total, err := a.store.ListDeliveryJobs(r.Context(), db.DeliveryJobFilter{
		Status:    q.Get("status"),
		RouteCode: q.Get("route_code"),
		Page:      page,
		PageSize:  pageSize,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	deadCount, _ := a.store.CountDeliveryJobsByStatus(r.Context(), db.JobStatusDeadLetter)
	pendingCount, _ := a.store.CountDeliveryJobsByStatus(r.Context(), db.JobStatusPending)
	writeJSON(w, http.StatusOK, map[string]any{
		"total":         total,
		"page":          page,
		"page_size":     pageSize,
		"dead_count":    deadCount,
		"pending_count": pendingCount,
		"items":         items,
	})
}

func (a *API) handleReplayJob(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, "Invalid job ID")
		return
	}
	if err := a.store.ReplayDeliveryJob(r.Context(), id); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "Job not found")
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	a.dispatcher.WakeUp()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *API) handleDeleteJob(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, "Invalid job ID")
		return
	}
	if err := a.store.DeleteDeliveryJob(r.Context(), id); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "Job not found")
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *API) handleReplayAuditLog(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, "Invalid log ID")
		return
	}
	logRow, err := a.store.GetAuditLogByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "Audit log not found")
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	job, err := a.dispatcher.Submit(r.Context(), webhook.DeliveryJob{
		RouteCode:      logRow.RouteCode,
		RawPayloadJSON: logRow.Payload,
		ClientIP:       "manual-replay",
		ReceivedAt:     time.Now(),
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "job_id": job.ID})
}

func (a *API) handlePruneLogs(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	days := a.cfg.Retention.LogRetentionDays
	if raw, err := a.store.GetSystemConfig(ctx, "log_retention_days"); err == nil && strings.TrimSpace(raw) != "" {
		if n, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil && n >= 0 {
			days = n
		}
	}
	maxRows := a.cfg.Retention.LogMaxRows
	if raw, err := a.store.GetSystemConfig(ctx, "log_max_rows"); err == nil && strings.TrimSpace(raw) != "" {
		if n, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil && n >= 0 {
			maxRows = n
		}
	}
	deletedLogs, err := a.store.PruneAuditLogs(ctx, days, maxRows)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	deletedJobs, _ := a.store.PruneOldJobs(ctx, 7)
	writeJSON(w, http.StatusOK, map[string]any{
		"deleted_logs": deletedLogs,
		"deleted_jobs": deletedJobs,
	})
}

// External notification channels CRUD & test
var allowedChannelKinds = map[string]bool{
	"feishu": true, "dingtalk": true, "wecom": true,
	"discord": true, "telegram": true, "bark": true, "generic": true,
}

func (a *API) handleListChannels(w http.ResponseWriter, r *http.Request) {
	list, err := a.store.ListNotificationChannels(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	wsFilter := strings.TrimSpace(r.URL.Query().Get("workspace_id"))
	if wsFilter != "" && wsFilter != "all" {
		filtered := make([]db.NotificationChannel, 0, len(list))
		for _, ch := range list {
			ws := strings.TrimSpace(ch.WorkspaceID)
			if ws == "" {
				ws = "default"
			}
			if ws == wsFilter {
				filtered = append(filtered, ch)
			}
		}
		list = filtered
	}
	for i := range list {
		list[i].Secret = ""
	}
	writeJSON(w, http.StatusOK, list)
}

func (a *API) handleCreateChannel(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name        string `json:"name"`
		Kind        string `json:"kind"`
		Enabled     *bool  `json:"enabled"`
		WebhookURL  string `json:"webhook_url"`
		Secret      string `json:"secret"`
		ExtraJSON   string `json:"extra_json"`
		WorkspaceID string `json:"workspace_id"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	name := strings.TrimSpace(body.Name)
	kind := strings.ToLower(strings.TrimSpace(body.Kind))
	if name == "" || !allowedChannelKinds[kind] {
		writeErr(w, http.StatusBadRequest, "Valid name and kind required")
		return
	}
	webhookURL := strings.TrimSpace(body.WebhookURL)
	secret := strings.TrimSpace(body.Secret)
	extraJSON := strings.TrimSpace(body.ExtraJSON)
	if extraJSON != "" && !json.Valid([]byte(extraJSON)) {
		writeErr(w, http.StatusBadRequest, "Invalid extra_json")
		return
	}
	if kind == "telegram" {
		if webhookURL == "" && secret == "" {
			writeErr(w, http.StatusBadRequest, "Telegram requires bot token (secret) or webhook_url")
			return
		}
	} else if webhookURL == "" {
		writeErr(w, http.StatusBadRequest, "webhook_url is required")
		return
	}
	enabled := true
	if body.Enabled != nil {
		enabled = *body.Enabled
	}
	ch := &db.NotificationChannel{
		Name:        name,
		Kind:        kind,
		Enabled:     enabled,
		WebhookURL:  webhookURL,
		Secret:      secret,
		ExtraJSON:   extraJSON,
		WorkspaceID: strings.TrimSpace(body.WorkspaceID),
	}
	if err := a.store.CreateNotificationChannel(r.Context(), ch); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	ch.Secret = ""
	writeJSON(w, http.StatusCreated, ch)
}

func (a *API) handleUpdateChannel(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	ch, err := a.store.GetNotificationChannel(ctx, r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "Channel not found")
		return
	}
	var body struct {
		Name        *string `json:"name"`
		Kind        *string `json:"kind"`
		Enabled     *bool   `json:"enabled"`
		WebhookURL  *string `json:"webhook_url"`
		Secret      *string `json:"secret"`
		ClearSecret bool    `json:"clear_secret"`
		ExtraJSON   *string `json:"extra_json"`
		WorkspaceID *string `json:"workspace_id"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	if body.Name != nil && strings.TrimSpace(*body.Name) != "" {
		ch.Name = strings.TrimSpace(*body.Name)
	}
	if body.Kind != nil {
		k := strings.ToLower(strings.TrimSpace(*body.Kind))
		if !allowedChannelKinds[k] {
			writeErr(w, http.StatusBadRequest, "Unsupported channel kind")
			return
		}
		ch.Kind = k
	}
	if body.Enabled != nil {
		ch.Enabled = *body.Enabled
	}
	if body.WebhookURL != nil {
		ch.WebhookURL = strings.TrimSpace(*body.WebhookURL)
	}
	if body.ClearSecret {
		ch.Secret = ""
	} else if body.Secret != nil && strings.TrimSpace(*body.Secret) != "" {
		ch.Secret = strings.TrimSpace(*body.Secret)
	}
	if body.ExtraJSON != nil {
		extraJSON := strings.TrimSpace(*body.ExtraJSON)
		if extraJSON != "" && !json.Valid([]byte(extraJSON)) {
			writeErr(w, http.StatusBadRequest, "Invalid extra_json")
			return
		}
		ch.ExtraJSON = extraJSON
	}
	if body.WorkspaceID != nil {
		ws := strings.TrimSpace(*body.WorkspaceID)
		if ws == "" {
			ws = "default"
		}
		ch.WorkspaceID = ws
	}
	if ch.Kind == "telegram" {
		if ch.WebhookURL == "" && ch.Secret == "" {
			writeErr(w, http.StatusBadRequest, "Telegram requires bot token (secret) or webhook_url")
			return
		}
	} else if ch.WebhookURL == "" {
		writeErr(w, http.StatusBadRequest, "webhook_url is required")
		return
	}
	if err := a.store.UpdateNotificationChannel(ctx, ch); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	ch.Secret = ""
	writeJSON(w, http.StatusOK, ch)
}

func (a *API) handleDeleteChannel(w http.ResponseWriter, r *http.Request) {
	if err := a.store.DeleteNotificationChannel(r.Context(), r.PathValue("id")); err != nil {
		writeErr(w, http.StatusNotFound, "Channel not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *API) handleTestChannel(w http.ResponseWriter, r *http.Request) {
	ch, err := a.store.GetNotificationChannel(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "Channel not found")
		return
	}
	var body struct {
		Title   string         `json:"title"`
		Text    string         `json:"text"`
		Payload map[string]any `json:"payload"`
	}
	_ = readJSON(r, &body)
	if strings.TrimSpace(body.Text) == "" {
		body.Text = "YukiNoticer channel test notification"
	}
	if err := a.notifier.SendChannelMessage(r.Context(), ch, notifier.ChannelMessage{
		RouteCode: "test",
		Title:     body.Title,
		Text:      body.Text,
		Payload:   body.Payload,
	}); err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

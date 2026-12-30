package admin

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"yukinoticer/internal/db"
	"yukinoticer/internal/renderer"
	"yukinoticer/internal/webhook"
)

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func validateRateLimit(val string) (string, error) {
	parts := strings.Split(val, ",")
	if len(parts) != 2 {
		return "", errors.New("ratelimit format must be 'count,minutes'")
	}
	c, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	m, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil || c <= 0 || m <= 0 {
		return "", errors.New("ratelimit count and minutes must be > 0")
	}
	return fmt.Sprintf("%d,%d", c, m), nil
}

func cleanSlice(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func (a *API) handleListRoutes(w http.ResponseWriter, r *http.Request) {
	ws := r.URL.Query().Get("workspace")
	routes, err := a.store.ListRoutes(r.Context(), ws)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	for i := range routes {
		routes[i].HMACSecret = ""
	}
	writeJSON(w, http.StatusOK, routes)
}

func (a *API) handleGetRoute(w http.ResponseWriter, r *http.Request) {
	route, err := a.store.GetRouteByCode(r.Context(), r.PathValue("code"))
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "Route not found")
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	route.HMACSecret = ""
	writeJSON(w, http.StatusOK, route)
}

func (a *API) handleCreateRoute(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Code             string   `json:"code"`
		Name             *string  `json:"name"`
		Path             string   `json:"path"`
		Token            string   `json:"token"`
		VerifyToken      string   `json:"verify_token"`
		Users            []string `json:"users"`
		Groups           []string `json:"groups"`
		Domains          []string `json:"domains"`
		DMView           *bool    `json:"dmview"`
		RateLimit        *string  `json:"ratelimit"`
		AllowedTemplates []string `json:"allowed_templates"`
		ForceTemplate    bool     `json:"force_template"`
		SendAsImage      bool     `json:"send_as_image"`
		ImageStyle       string   `json:"image_style"`
		Enabled          *bool    `json:"enabled"`
		Description      string   `json:"description"`
		Tags             []string `json:"tags"`
		OneBotConnIDs    []string `json:"onebot_conn_ids"`
		ExtraChannelIDs  []string `json:"extra_channel_ids"`
		WorkspaceID      string   `json:"workspace_id"`
		HMACSecret       string   `json:"hmac_secret"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	code := strings.TrimSpace(body.Code)
	if code == "" {
		writeErr(w, http.StatusBadRequest, "Route code is required")
		return
	}
	users := cleanSlice(body.Users)
	groups := cleanSlice(body.Groups)
	extraChannels := cleanSlice(body.ExtraChannelIDs)
	if len(users) == 0 && len(groups) == 0 && len(extraChannels) == 0 {
		writeErr(w, http.StatusBadRequest, "At least one user, group, or external channel is required")
		return
	}

	path := strings.TrimSpace(body.Path)
	if path == "" {
		path = randomHex(16)
	}
	token := strings.TrimSpace(body.Token)
	if token == "" {
		token = randomHex(8)
	}
	vt := body.VerifyToken
	if vt != "header" {
		vt = "join"
	}
	dmview := true
	if body.DMView != nil {
		dmview = *body.DMView
	}
	enabled := true
	if body.Enabled != nil {
		enabled = *body.Enabled
	}
	var rlPtr *string
	if body.RateLimit != nil && strings.TrimSpace(*body.RateLimit) != "" {
		v, err := validateRateLimit(*body.RateLimit)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		rlPtr = &v
	}
	imgStyle := strings.TrimSpace(body.ImageStyle)
	if imgStyle == "" {
		imgStyle = "mac-light"
	}
	wsID := strings.TrimSpace(body.WorkspaceID)
	if wsID == "" {
		wsID = "default"
	}

	route := &db.Route{
		Code:             code,
		Name:             body.Name,
		Path:             path,
		Token:            token,
		VerifyToken:      vt,
		Users:            users,
		Groups:           groups,
		Domains:          cleanSlice(body.Domains),
		DMView:           dmview,
		RateLimit:        rlPtr,
		AllowedTemplates: cleanSlice(body.AllowedTemplates),
		ForceTemplate:    body.ForceTemplate,
		SendAsImage:      body.SendAsImage,
		ImageStyle:       imgStyle,
		Enabled:          enabled,
		Description:      strings.TrimSpace(body.Description),
		Tags:             cleanSlice(body.Tags),
		OneBotConnIDs:    cleanSlice(body.OneBotConnIDs),
		ExtraChannelIDs:  extraChannels,
		WorkspaceID:      wsID,
		HMACSecret:       strings.TrimSpace(body.HMACSecret),
	}
	if err := a.store.CreateRoute(r.Context(), route); err != nil {
		if errors.Is(err, db.ErrConflict) {
			writeErr(w, http.StatusConflict, "Route code or path already exists")
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, route)
}

func (a *API) handleUpdateRoute(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	oldCode := r.PathValue("code")
	route, err := a.store.GetRouteByCode(ctx, oldCode)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "Route not found")
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	var body struct {
		Code             *string  `json:"code"`
		Name             *string  `json:"name"`
		Path             *string  `json:"path"`
		Token            *string  `json:"token"`
		VerifyToken      *string  `json:"verify_token"`
		Users            []string `json:"users"`
		Groups           []string `json:"groups"`
		Domains          []string `json:"domains"`
		DMView           *bool    `json:"dmview"`
		RateLimit        *string  `json:"ratelimit"`
		ClearRateLimit   bool     `json:"clear_ratelimit"`
		AllowedTemplates []string `json:"allowed_templates"`
		ForceTemplate    *bool    `json:"force_template"`
		SendAsImage      *bool    `json:"send_as_image"`
		ImageStyle       *string  `json:"image_style"`
		Enabled          *bool    `json:"enabled"`
		Description      *string  `json:"description"`
		Tags             []string `json:"tags"`
		OneBotConnIDs    []string `json:"onebot_conn_ids"`
		ExtraChannelIDs  []string `json:"extra_channel_ids"`
		WorkspaceID      *string  `json:"workspace_id"`
		HMACSecret       *string  `json:"hmac_secret"`
		ClearHMACSecret  bool     `json:"clear_hmac_secret"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}

	if body.Code != nil && strings.TrimSpace(*body.Code) != "" {
		route.Code = strings.TrimSpace(*body.Code)
	}
	if body.Name != nil {
		v := strings.TrimSpace(*body.Name)
		if v == "" {
			route.Name = nil
		} else {
			route.Name = &v
		}
	}
	if body.Path != nil && strings.TrimSpace(*body.Path) != "" {
		route.Path = strings.TrimSpace(*body.Path)
	}
	if body.Token != nil && strings.TrimSpace(*body.Token) != "" {
		route.Token = strings.TrimSpace(*body.Token)
	}
	if body.VerifyToken != nil {
		if *body.VerifyToken != "join" && *body.VerifyToken != "header" {
			writeErr(w, http.StatusBadRequest, "verify_token must be 'join' or 'header'")
			return
		}
		route.VerifyToken = *body.VerifyToken
	}
	if body.Users != nil {
		route.Users = cleanSlice(body.Users)
	}
	if body.Groups != nil {
		route.Groups = cleanSlice(body.Groups)
	}
	if body.ExtraChannelIDs != nil {
		route.ExtraChannelIDs = cleanSlice(body.ExtraChannelIDs)
	}
	if len(route.Users) == 0 && len(route.Groups) == 0 && len(route.ExtraChannelIDs) == 0 {
		writeErr(w, http.StatusBadRequest, "At least one user, group, or external channel is required")
		return
	}
	if body.Domains != nil {
		route.Domains = cleanSlice(body.Domains)
	}
	if body.DMView != nil {
		route.DMView = *body.DMView
	}
	if body.ClearRateLimit {
		route.RateLimit = nil
	} else if body.RateLimit != nil {
		if strings.TrimSpace(*body.RateLimit) == "" {
			route.RateLimit = nil
		} else {
			v, err := validateRateLimit(*body.RateLimit)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			route.RateLimit = &v
		}
	}
	if body.AllowedTemplates != nil {
		route.AllowedTemplates = cleanSlice(body.AllowedTemplates)
	}
	if body.ForceTemplate != nil {
		route.ForceTemplate = *body.ForceTemplate
	}
	if body.SendAsImage != nil {
		route.SendAsImage = *body.SendAsImage
	}
	if body.ImageStyle != nil && strings.TrimSpace(*body.ImageStyle) != "" {
		route.ImageStyle = strings.TrimSpace(*body.ImageStyle)
	}
	if body.Enabled != nil {
		route.Enabled = *body.Enabled
	}
	if body.Description != nil {
		route.Description = strings.TrimSpace(*body.Description)
	}
	if body.Tags != nil {
		route.Tags = cleanSlice(body.Tags)
	}
	if body.OneBotConnIDs != nil {
		route.OneBotConnIDs = cleanSlice(body.OneBotConnIDs)
	}
	if body.WorkspaceID != nil {
		ws := strings.TrimSpace(*body.WorkspaceID)
		if ws == "" {
			ws = "default"
		}
		route.WorkspaceID = ws
	}
	if body.ClearHMACSecret {
		route.HMACSecret = ""
	} else if body.HMACSecret != nil && strings.TrimSpace(*body.HMACSecret) != "" {
		route.HMACSecret = strings.TrimSpace(*body.HMACSecret)
	}

	if err := a.store.UpdateRoute(ctx, oldCode, route); err != nil {
		if errors.Is(err, db.ErrConflict) {
			writeErr(w, http.StatusConflict, "Route code or path already exists")
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	route.HMACSecret = ""
	writeJSON(w, http.StatusOK, route)
}

func (a *API) handleDeleteRoute(w http.ResponseWriter, r *http.Request) {
	if err := a.store.DeleteRoute(r.Context(), r.PathValue("code")); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "Route not found")
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *API) handleTestRoute(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	code := r.PathValue("code")
	var body struct {
		Payload  json.RawMessage `json:"payload"`
		Template string          `json:"template"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	raw := body.Payload
	if len(raw) == 0 {
		raw = json.RawMessage(`{"title":"Test Alert","message":"Hello from YukiNoticer"}`)
	}
	pairs, m, err := renderer.ParseOrderedJSONObject(raw)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "Payload must be valid JSON")
		return
	}

	var tplContent *string
	if name := strings.TrimSpace(body.Template); name != "" {
		tpl, err := a.store.GetTemplateByName(ctx, name)
		if err != nil {
			writeErr(w, http.StatusNotFound, "Template not found")
			return
		}
		c := tpl.Content
		tplContent = &c
	}

	res := a.dispatcher.ExecuteSync(ctx, webhook.DeliveryJob{
		RouteCode:       code,
		Pairs:           pairs,
		PayloadMap:      m,
		RawPayloadJSON:  string(raw),
		ClientIP:        "webui-test",
		TemplateContent: tplContent,
		ReceivedAt:      time.Now(),
	})
	writeJSON(w, http.StatusOK, res)
}

// Templates
func (a *API) handleListTemplates(w http.ResponseWriter, r *http.Request) {
	list, err := a.store.ListTemplates(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (a *API) handleGetTemplate(w http.ResponseWriter, r *http.Request) {
	tpl, err := a.store.GetTemplateByName(r.Context(), r.PathValue("name"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "Template not found")
		return
	}
	writeJSON(w, http.StatusOK, tpl)
}

func (a *API) handleCreateTemplate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name        string  `json:"name"`
		Description *string `json:"description"`
		Content     string  `json:"content"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" || strings.TrimSpace(body.Content) == "" {
		writeErr(w, http.StatusBadRequest, "Template name and content are required")
		return
	}
	tpl := &db.MessageTemplate{
		Name:        name,
		Description: body.Description,
		Content:     body.Content,
	}
	if err := a.store.CreateTemplate(r.Context(), tpl); err != nil {
		if errors.Is(err, db.ErrConflict) {
			writeErr(w, http.StatusConflict, "Template name already exists")
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, tpl)
}

func (a *API) handleUpdateTemplate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	oldName := r.PathValue("name")
	tpl, err := a.store.GetTemplateByName(ctx, oldName)
	if err != nil {
		writeErr(w, http.StatusNotFound, "Template not found")
		return
	}
	var body struct {
		Name        *string `json:"name"`
		Description *string `json:"description"`
		Content     *string `json:"content"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	if body.Name != nil && strings.TrimSpace(*body.Name) != "" {
		tpl.Name = strings.TrimSpace(*body.Name)
	}
	if body.Description != nil {
		v := strings.TrimSpace(*body.Description)
		if v == "" {
			tpl.Description = nil
		} else {
			tpl.Description = &v
		}
	}
	if body.Content != nil {
		if strings.TrimSpace(*body.Content) == "" {
			writeErr(w, http.StatusBadRequest, "Template content cannot be empty")
			return
		}
		tpl.Content = *body.Content
	}
	if err := a.store.UpdateTemplate(ctx, oldName, tpl); err != nil {
		if errors.Is(err, db.ErrConflict) {
			writeErr(w, http.StatusConflict, "Template name already exists")
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, tpl)
}

func (a *API) handleDeleteTemplate(w http.ResponseWriter, r *http.Request) {
	if err := a.store.DeleteTemplate(r.Context(), r.PathValue("name")); err != nil {
		writeErr(w, http.StatusNotFound, "Template not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *API) handlePreviewTemplate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Content string          `json:"content"`
		Payload json.RawMessage `json:"payload"`
		Code    string          `json:"code"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	raw := body.Payload
	if len(raw) == 0 {
		raw = json.RawMessage(`{"title":"Build Succeeded","branch":"main"}`)
	}
	_, m, err := renderer.ParseOrderedJSONObject(raw)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "Payload must be valid JSON")
		return
	}
	bws, _ := a.store.ListBlackWords(r.Context())
	code := strings.TrimSpace(body.Code)
	if code == "" {
		code = "demo"
	}
	out, err := renderer.RenderTemplateStrict(body.Content, m, code, 1, time.Now(), "127.0.0.1", bws)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"rendered": out})
}

// Field maps & Blackwords
func (a *API) handleListMapWords(w http.ResponseWriter, r *http.Request) {
	list, err := a.store.ListFieldMaps(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (a *API) handleUpsertMapWord(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Raw    string `json:"raw"`
		Mapped string `json:"mapped"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	if strings.TrimSpace(body.Raw) == "" {
		writeErr(w, http.StatusBadRequest, "raw field is required")
		return
	}
	if err := a.store.UpsertFieldMap(r.Context(), body.Raw, body.Mapped); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *API) handleDeleteMapWord(w http.ResponseWriter, r *http.Request) {
	if err := a.store.DeleteFieldMap(r.Context(), r.PathValue("raw")); err != nil {
		writeErr(w, http.StatusNotFound, "Field map not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *API) handleListBlackWords(w http.ResponseWriter, r *http.Request) {
	list, err := a.store.ListBlackWords(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (a *API) handleUpsertBlackWord(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Word      string `json:"word"`
		Mapped    string `json:"mapped"`
		MatchType string `json:"match_type"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	if strings.TrimSpace(body.Word) == "" {
		writeErr(w, http.StatusBadRequest, "word is required")
		return
	}
	if err := a.store.UpsertBlackWord(r.Context(), body.Word, body.Mapped, body.MatchType); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *API) handleDeleteBlackWord(w http.ResponseWriter, r *http.Request) {
	if err := a.store.DeleteBlackWord(r.Context(), r.PathValue("word")); err != nil {
		writeErr(w, http.StatusNotFound, "Blackword not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// Logs & Stats
func (a *API) handleListLogs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	pageSize, _ := strconv.Atoi(q.Get("page_size"))
	items, total, err := a.store.ListAuditLogs(r.Context(), db.AuditLogFilter{
		Page:      page,
		PageSize:  pageSize,
		RouteCode: q.Get("route_code"),
		Status:    q.Get("status"),
		Search:    q.Get("search"),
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
	writeJSON(w, http.StatusOK, map[string]any{
		"total":     total,
		"page":      page,
		"page_size": pageSize,
		"items":     items,
	})
}

func (a *API) handleStats(w http.ResponseWriter, r *http.Request) {
	period, _ := strconv.Atoi(r.URL.Query().Get("period"))
	stats, err := a.store.GetDashboardStats(r.Context(), period)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"route_count":           stats.RouteCount,
		"enabled_routes":        stats.EnabledRoutes,
		"total_calls":           stats.TotalCalls,
		"failed_calls":          stats.FailedCalls,
		"success_rate":          stats.SuccessRate,
		"trend":                 stats.Trend,
		"top_routes":            stats.TopRoutes,
		"recent_logs":           stats.RecentLogs,
		"onebot_online":         a.onebot.OnlineCount(),
		"onebot_total":          len(a.onebot.ListStatuses()),
		"active_webhook_ports":  a.srvMgr.ActiveWebhookPortCount(),
		"share_webhook_primary": a.srvMgr.ShareWebhookOnAdmin(),
	})
}

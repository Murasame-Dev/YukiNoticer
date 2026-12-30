package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"yukinoticer/internal/config"
	"yukinoticer/internal/db"
	"yukinoticer/internal/middleware"
	"yukinoticer/internal/onebot"
)

const corsConfigKey = "cors_config"
const wallpapersMetaKey = "auth_wallpapers_meta"

type wallpaperMeta struct {
	RotationEnabled bool   `json:"rotationEnabled"`
	IntervalSeconds int    `json:"intervalSeconds"`
	Order           string `json:"order"`
	BlurStrength    int    `json:"blurStrength"`
}

func defaultWallpaperMeta() wallpaperMeta {
	return wallpaperMeta{
		RotationEnabled: true,
		IntervalSeconds: 8,
		Order:           "sequential",
		BlurStrength:    24,
	}
}

// OneBot v11 Connections
func (a *API) handleListOneBot(w http.ResponseWriter, r *http.Request) {
	list := a.onebot.ListStatuses()
	wsFilter := strings.TrimSpace(r.URL.Query().Get("workspace_id"))
	if wsFilter != "" && wsFilter != "all" {
		filtered := make([]onebot.ConnectionRuntimeStatus, 0, len(list))
		for _, st := range list {
			ws := strings.TrimSpace(st.WorkspaceID)
			if ws == "" {
				ws = "default"
			}
			if ws == wsFilter {
				filtered = append(filtered, st)
			}
		}
		list = filtered
	}
	writeJSON(w, http.StatusOK, list)
}

func (a *API) handleCreateOneBot(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name              string `json:"name"`
		Mode              string `json:"mode"`
		Enabled           *bool  `json:"enabled"`
		Endpoint          string `json:"endpoint"`
		AccessToken       string `json:"access_token"`
		Secret            string `json:"secret"`
		SelfID            string `json:"self_id"`
		HeartbeatInterval int    `json:"heartbeat_interval"`
		ReconnectInterval int    `json:"reconnect_interval"`
		IsDefault         bool   `json:"is_default"`
		WorkspaceID       string `json:"workspace_id"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	name := strings.TrimSpace(body.Name)
	mode := strings.TrimSpace(body.Mode)
	if name == "" {
		writeErr(w, http.StatusBadRequest, "Connection name is required")
		return
	}
	if mode != onebot.ModeWSServer && mode != onebot.ModeWSClient && mode != onebot.ModeHTTPPost {
		writeErr(w, http.StatusBadRequest, "Mode must be ws_server, ws_client, or http_post")
		return
	}
	if mode == onebot.ModeWSClient && strings.TrimSpace(body.Endpoint) == "" {
		writeErr(w, http.StatusBadRequest, "Endpoint URL is required for ws_client mode")
		return
	}
	enabled := true
	if body.Enabled != nil {
		enabled = *body.Enabled
	}
	conn := &db.OneBotConnection{
		Name:              name,
		Mode:              mode,
		Enabled:           enabled,
		Endpoint:          strings.TrimSpace(body.Endpoint),
		AccessToken:       body.AccessToken,
		Secret:            body.Secret,
		SelfID:            strings.TrimSpace(body.SelfID),
		HeartbeatInterval: body.HeartbeatInterval,
		ReconnectInterval: body.ReconnectInterval,
		IsDefault:         body.IsDefault,
		WorkspaceID:       strings.TrimSpace(body.WorkspaceID),
	}
	if err := a.store.CreateOneBotConnection(r.Context(), conn); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = a.onebot.Reload(r.Context())
	writeJSON(w, http.StatusCreated, conn)
}

func (a *API) handleUpdateOneBot(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	conn, err := a.store.GetOneBotConnection(ctx, id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "Connection not found")
		return
	}
	var body struct {
		Name              *string `json:"name"`
		Mode              *string `json:"mode"`
		Enabled           *bool   `json:"enabled"`
		Endpoint          *string `json:"endpoint"`
		AccessToken       *string `json:"access_token"`
		Secret            *string `json:"secret"`
		SelfID            *string `json:"self_id"`
		HeartbeatInterval *int    `json:"heartbeat_interval"`
		ReconnectInterval *int    `json:"reconnect_interval"`
		IsDefault         *bool   `json:"is_default"`
		WorkspaceID       *string `json:"workspace_id"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	if body.Name != nil && strings.TrimSpace(*body.Name) != "" {
		conn.Name = strings.TrimSpace(*body.Name)
	}
	if body.Mode != nil {
		if *body.Mode != onebot.ModeWSServer && *body.Mode != onebot.ModeWSClient && *body.Mode != onebot.ModeHTTPPost {
			writeErr(w, http.StatusBadRequest, "Invalid OneBot mode")
			return
		}
		conn.Mode = *body.Mode
	}
	if body.Enabled != nil {
		conn.Enabled = *body.Enabled
	}
	if body.Endpoint != nil {
		conn.Endpoint = strings.TrimSpace(*body.Endpoint)
	}
	if body.AccessToken != nil {
		conn.AccessToken = *body.AccessToken
	}
	if body.Secret != nil {
		conn.Secret = *body.Secret
	}
	if body.SelfID != nil {
		conn.SelfID = strings.TrimSpace(*body.SelfID)
	}
	if body.HeartbeatInterval != nil && *body.HeartbeatInterval > 0 {
		conn.HeartbeatInterval = *body.HeartbeatInterval
	}
	if body.ReconnectInterval != nil && *body.ReconnectInterval > 0 {
		conn.ReconnectInterval = *body.ReconnectInterval
	}
	if body.IsDefault != nil {
		conn.IsDefault = *body.IsDefault
	}
	if body.WorkspaceID != nil {
		ws := strings.TrimSpace(*body.WorkspaceID)
		if ws == "" {
			ws = "default"
		}
		conn.WorkspaceID = ws
	}
	if err := a.store.UpdateOneBotConnection(ctx, conn); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = a.onebot.Reload(ctx)
	writeJSON(w, http.StatusOK, conn)
}

func (a *API) handleDeleteOneBot(w http.ResponseWriter, r *http.Request) {
	if err := a.store.DeleteOneBotConnection(r.Context(), r.PathValue("id")); err != nil {
		writeErr(w, http.StatusNotFound, "Connection not found")
		return
	}
	_ = a.onebot.Reload(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *API) handleProbeOneBot(w http.ResponseWriter, r *http.Request) {
	res := a.onebot.Probe(r.Context(), r.PathValue("id"))
	writeJSON(w, http.StatusOK, res)
}

func (a *API) handleReconnectOneBot(w http.ResponseWriter, r *http.Request) {
	if err := a.onebot.TriggerReconnect(r.PathValue("id")); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *API) handleTestSendOneBot(w http.ResponseWriter, r *http.Request) {
	var body struct {
		TargetType string `json:"target_type"` // "private" | "group"
		TargetID   string `json:"target_id"`
		Message    string `json:"message"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	if strings.TrimSpace(body.TargetID) == "" || strings.TrimSpace(body.Message) == "" {
		writeErr(w, http.StatusBadRequest, "target_id and message are required")
		return
	}
	if err := a.onebot.TestSend(r.Context(), r.PathValue("id"), body.TargetType, body.TargetID, body.Message); err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// Workspaces
func (a *API) handleListWorkspaces(w http.ResponseWriter, r *http.Request) {
	list, err := a.store.ListWorkspaces(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (a *API) handleCreateWorkspace(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		IsDefault   bool   `json:"isDefault"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	if strings.TrimSpace(body.Name) == "" {
		writeErr(w, http.StatusBadRequest, "Workspace name is required")
		return
	}
	ws := &db.Workspace{
		Name:        strings.TrimSpace(body.Name),
		Description: strings.TrimSpace(body.Description),
		IsDefault:   body.IsDefault,
	}
	if err := a.store.CreateWorkspace(r.Context(), ws); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, ws)
}

func (a *API) handleUpdateWorkspace(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		IsDefault   *bool  `json:"isDefault"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	ws, err := a.store.UpdateWorkspace(r.Context(), r.PathValue("id"), body.Name, body.Description, body.IsDefault)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, ws)
}

func (a *API) handleDeleteWorkspace(w http.ResponseWriter, r *http.Request) {
	if err := a.store.DeleteWorkspace(r.Context(), r.PathValue("id")); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "Workspace not found")
			return
		}
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// Site settings & Wallpapers (backend persisted — replaces browser localStorage)
func (a *API) buildAuthWallpapersConfig(r *http.Request) map[string]any {
	ctx := r.Context()
	items, err := a.store.ListWallpapers(ctx)
	if err != nil || len(items) == 0 {
		items = []db.Wallpaper{{
			ID:      "default",
			Label:   "Default Wallpaper",
			Source:  "builtin",
			URL:     "/wallpapers/default-auth.jpg",
			Builtin: true,
		}}
	}
	meta := defaultWallpaperMeta()
	if raw, err := a.store.GetSystemConfig(ctx, wallpapersMetaKey); err == nil && strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &meta)
	}
	if meta.IntervalSeconds < 3 || meta.IntervalSeconds > 300 {
		meta.IntervalSeconds = 8
	}
	if meta.Order != "random" {
		meta.Order = "sequential"
	}
	if meta.BlurStrength < 0 || meta.BlurStrength > 48 {
		meta.BlurStrength = 24
	}
	return map[string]any{
		"items":           items,
		"rotationEnabled": meta.RotationEnabled,
		"intervalSeconds": meta.IntervalSeconds,
		"order":           meta.Order,
		"blurStrength":    meta.BlurStrength,
	}
}

func (a *API) resolveSiteLogoURL(ctx context.Context) string {
	if raw, err := a.store.GetSystemConfig(ctx, "site_logo_url"); err == nil && strings.TrimSpace(raw) != "" {
		return strings.TrimSpace(raw)
	}
	if strings.TrimSpace(a.cfg.Brand.LogoURL) != "" {
		return strings.TrimSpace(a.cfg.Brand.LogoURL)
	}
	return "/brand-logo.svg"
}

func (a *API) handleGetPublicSite(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	siteName, _ := a.store.GetSystemConfig(ctx, "site_name")
	if strings.TrimSpace(siteName) == "" {
		siteName = strings.TrimSpace(a.cfg.Brand.SiteName)
	}
	if siteName == "" {
		siteName = "YukiNoticer"
	}
	toastPos, _ := a.store.GetSystemConfig(ctx, "site_toast_position")
	if strings.TrimSpace(toastPos) == "" {
		toastPos = "bottom-right"
	}
	locale, _ := a.store.GetSystemConfig(ctx, "site_locale")
	if locale != "en-US" {
		locale = "zh-CN"
	}
	allowReg := a.store.GetSystemBool(ctx, "site_allow_registration", false)

	writeJSON(w, http.StatusOK, map[string]any{
		"siteName":          siteName,
		"logoUrl":           a.resolveSiteLogoURL(ctx),
		"allowRegistration": allowReg,
		"toastPosition":     toastPos,
		"locale":            locale,
		"authWallpapers":    a.buildAuthWallpapersConfig(r),
	})
}

func (a *API) handleUpdateSiteSettings(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var body struct {
		SiteName          *string `json:"siteName"`
		LogoURL           *string `json:"logoUrl"`
		AllowRegistration *bool   `json:"allowRegistration"`
		ToastPosition     *string `json:"toastPosition"`
		Locale            *string `json:"locale"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	if body.SiteName != nil {
		name := strings.TrimSpace(*body.SiteName)
		if name == "" {
			name = "YukiNoticer"
		}
		_ = a.store.SetSystemConfig(ctx, "site_name", name)
	}
	if body.LogoURL != nil {
		_ = a.store.SetSystemConfig(ctx, "site_logo_url", strings.TrimSpace(*body.LogoURL))
	}
	if body.AllowRegistration != nil {
		val := "false"
		if *body.AllowRegistration {
			val = "true"
		}
		_ = a.store.SetSystemConfig(ctx, "site_allow_registration", val)
	}
	if body.ToastPosition != nil && strings.TrimSpace(*body.ToastPosition) != "" {
		_ = a.store.SetSystemConfig(ctx, "site_toast_position", strings.TrimSpace(*body.ToastPosition))
	}
	if body.Locale != nil && (*body.Locale == "zh-CN" || *body.Locale == "en-US") {
		_ = a.store.SetSystemConfig(ctx, "site_locale", *body.Locale)
	}
	a.handleGetPublicSite(w, r)
}

func (a *API) handleGetWallpapers(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.buildAuthWallpapersConfig(r))
}

func (a *API) handleUpdateWallpapers(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var body struct {
		Items           []db.Wallpaper `json:"items"`
		RotationEnabled bool           `json:"rotationEnabled"`
		IntervalSeconds int            `json:"intervalSeconds"`
		Order           string         `json:"order"`
		BlurStrength    int            `json:"blurStrength"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	if len(body.Items) > 0 {
		if err := a.store.ReplaceWallpapers(ctx, body.Items); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	meta := wallpaperMeta{
		RotationEnabled: body.RotationEnabled,
		IntervalSeconds: body.IntervalSeconds,
		Order:           body.Order,
		BlurStrength:    body.BlurStrength,
	}
	if meta.IntervalSeconds < 3 || meta.IntervalSeconds > 300 {
		meta.IntervalSeconds = 8
	}
	if meta.Order != "random" {
		meta.Order = "sequential"
	}
	if meta.BlurStrength < 0 || meta.BlurStrength > 48 {
		meta.BlurStrength = 24
	}
	raw, _ := json.Marshal(meta)
	_ = a.store.SetSystemConfig(ctx, wallpapersMetaKey, string(raw))
	writeJSON(w, http.StatusOK, a.buildAuthWallpapersConfig(r))
}

func (a *API) handleUploadWallpaper(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(12 << 20); err != nil {
		writeErr(w, http.StatusBadRequest, "Failed to parse multipart form (max 10MB)")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "Missing 'file' field")
		return
	}
	defer file.Close()

	ext := strings.ToLower(filepath.Ext(header.Filename))
	allowed := map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".gif": true, ".avif": true}
	if !allowed[ext] {
		writeErr(w, http.StatusBadRequest, "Unsupported image format")
		return
	}

	dir := filepath.Join(a.cfg.Storage.UploadsDir, "wallpapers")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	filename := fmt.Sprintf("wp-%d-%s%s", time.Now().Unix(), randomHex(4), ext)
	dstPath := filepath.Join(dir, filename)
	out, err := os.Create(dstPath)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if _, err := io.Copy(out, io.LimitReader(file, 10<<20)); err != nil {
		_ = out.Close()
		_ = os.Remove(dstPath)
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = out.Close()

	label := strings.TrimSuffix(header.Filename, filepath.Ext(header.Filename))
	if strings.TrimSpace(label) == "" {
		label = "Uploaded Wallpaper"
	}
	fn := filename
	wp := &db.Wallpaper{
		Label:    label,
		Source:   "upload",
		URL:      "/api/assets/wallpapers/" + filename,
		Filename: &fn,
	}
	if err := a.store.AddWallpaper(r.Context(), wp); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, wp)
}

func (a *API) handleResetWallpapers(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if _, err := a.store.ResetWallpapers(ctx); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	meta := defaultWallpaperMeta()
	raw, _ := json.Marshal(meta)
	_ = a.store.SetSystemConfig(ctx, wallpapersMetaKey, string(raw))
	writeJSON(w, http.StatusOK, a.buildAuthWallpapersConfig(r))
}

func (a *API) handleServeWallpaper(w http.ResponseWriter, r *http.Request) {
	filename := filepath.Base(r.PathValue("filename"))
	if filename == "" || filename == "." || filename == ".." {
		http.NotFound(w, r)
		return
	}
	full := filepath.Join(a.cfg.Storage.UploadsDir, "wallpapers", filename)
	if info, err := os.Stat(full); err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, full)
}

func (a *API) handleUploadBrandLogo(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(4 << 20); err != nil {
		writeErr(w, http.StatusBadRequest, "Failed to parse multipart form (max 2MB)")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "Missing 'file' field")
		return
	}
	defer file.Close()

	ext := strings.ToLower(filepath.Ext(header.Filename))
	allowed := map[string]bool{".svg": true, ".png": true, ".jpg": true, ".jpeg": true, ".webp": true, ".ico": true, ".avif": true}
	if !allowed[ext] {
		writeErr(w, http.StatusBadRequest, "Unsupported logo image format")
		return
	}

	dir := filepath.Join(a.cfg.Storage.UploadsDir, "brand")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	filename := fmt.Sprintf("logo-%d-%s%s", time.Now().Unix(), randomHex(4), ext)
	dstPath := filepath.Join(dir, filename)
	out, err := os.Create(dstPath)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if _, err := io.Copy(out, io.LimitReader(file, 2<<20)); err != nil {
		_ = out.Close()
		_ = os.Remove(dstPath)
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = out.Close()

	logoURL := "/api/assets/brand/" + filename
	_ = a.store.SetSystemConfig(r.Context(), "site_logo_url", logoURL)
	writeJSON(w, http.StatusCreated, map[string]string{"logoUrl": logoURL})
}

func (a *API) handleResetBrandLogo(w http.ResponseWriter, r *http.Request) {
	_ = a.store.SetSystemConfig(r.Context(), "site_logo_url", "")
	writeJSON(w, http.StatusOK, map[string]string{"logoUrl": "/brand-logo.svg"})
}

func (a *API) handleServeBrandAsset(w http.ResponseWriter, r *http.Request) {
	filename := filepath.Base(r.PathValue("filename"))
	if filename == "" || filename == "." || filename == ".." {
		http.NotFound(w, r)
		return
	}
	full := filepath.Join(a.cfg.Storage.UploadsDir, "brand", filename)
	if info, err := os.Stat(full); err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, full)
}

// System settings & CORS
func (a *API) handleGetSystemSettings(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	fontEN, _ := a.store.GetSystemConfig(ctx, "font_en")
	fontZH, _ := a.store.GetSystemConfig(ctx, "font_zh")
	trustedProxies, _ := a.store.GetSystemConfig(ctx, "trusted_proxies")
	retDays := a.cfg.Retention.LogRetentionDays
	if raw, err := a.store.GetSystemConfig(ctx, "log_retention_days"); err == nil && strings.TrimSpace(raw) != "" {
		if n, err := fmt.Sscanf(strings.TrimSpace(raw), "%d", &retDays); n == 0 || err != nil {
			retDays = a.cfg.Retention.LogRetentionDays
		}
	}
	maxRows := a.cfg.Retention.LogMaxRows
	if raw, err := a.store.GetSystemConfig(ctx, "log_max_rows"); err == nil && strings.TrimSpace(raw) != "" {
		if n, err := fmt.Sscanf(strings.TrimSpace(raw), "%d", &maxRows); n == 0 || err != nil {
			maxRows = a.cfg.Retention.LogMaxRows
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"secure_mode":              a.store.GetSystemBool(ctx, "secure_mode", false),
		"nginx_mode":               a.store.GetSystemBool(ctx, "nginx_mode", false),
		"font_en":                  fontEN,
		"font_zh":                  fontZH,
		"trusted_proxies":          trustedProxies,
		"log_retention_days":       retDays,
		"log_max_rows":             maxRows,
		"db_driver":                a.cfg.Database.Driver,
		"encryption_enabled":       a.store.EncryptionEnabled(),
		"metrics_token_configured": strings.TrimSpace(a.cfg.Security.MetricsToken) != "",
	})
}

func (a *API) handleUpdateSystemSettings(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var body struct {
		SecureMode       *bool   `json:"secure_mode"`
		NginxMode        *bool   `json:"nginx_mode"`
		FontEN           *string `json:"font_en"`
		FontZH           *string `json:"font_zh"`
		TrustedProxies   *string `json:"trusted_proxies"`
		LogRetentionDays *int    `json:"log_retention_days"`
		LogMaxRows       *int    `json:"log_max_rows"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	if body.SecureMode != nil {
		v := "false"
		if *body.SecureMode {
			v = "true"
		}
		_ = a.store.SetSystemConfig(ctx, "secure_mode", v)
	}
	if body.NginxMode != nil {
		v := "false"
		if *body.NginxMode {
			v = "true"
		}
		_ = a.store.SetSystemConfig(ctx, "nginx_mode", v)
	}
	if body.FontEN != nil {
		_ = a.store.SetSystemConfig(ctx, "font_en", strings.TrimSpace(*body.FontEN))
	}
	if body.FontZH != nil {
		_ = a.store.SetSystemConfig(ctx, "font_zh", strings.TrimSpace(*body.FontZH))
	}
	if body.TrustedProxies != nil {
		_ = a.store.SetSystemConfig(ctx, "trusted_proxies", strings.TrimSpace(*body.TrustedProxies))
	}
	if body.LogRetentionDays != nil && *body.LogRetentionDays >= 0 {
		_ = a.store.SetSystemConfig(ctx, "log_retention_days", fmt.Sprintf("%d", *body.LogRetentionDays))
	}
	if body.LogMaxRows != nil && *body.LogMaxRows >= 0 {
		_ = a.store.SetSystemConfig(ctx, "log_max_rows", fmt.Sprintf("%d", *body.LogMaxRows))
	}
	a.handleGetSystemSettings(w, r)
}

func (a *API) handleListFonts(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.cards.ListFonts())
}

func (a *API) handleListFontFiles(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.cards.ListFontFiles())
}

func (a *API) handleUploadFont(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(34 << 20); err != nil {
		writeErr(w, http.StatusBadRequest, "Failed to parse multipart form (max 32MB)")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "Missing 'file' field")
		return
	}
	defer file.Close()

	const maxFontBytes = 32 << 20
	raw, err := io.ReadAll(io.LimitReader(file, maxFontBytes+1))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if len(raw) > maxFontBytes {
		writeErr(w, http.StatusBadRequest, "Font file exceeds 32MB limit")
		return
	}
	info, err := a.cards.SaveFont(header.Filename, raw)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"file":  info,
		"fonts": a.cards.ListFonts(),
		"files": a.cards.ListFontFiles(),
	})
}

func (a *API) handleDeleteFont(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	name := r.PathValue("name")
	if err := a.cards.DeleteFont(name); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeErr(w, http.StatusNotFound, "Font file not found")
			return
		}
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if curEN, err := a.store.GetSystemConfig(ctx, "font_en"); err == nil && curEN == name {
		_ = a.store.SetSystemConfig(ctx, "font_en", "")
	}
	if curZH, err := a.store.GetSystemConfig(ctx, "font_zh"); err == nil && curZH == name {
		_ = a.store.SetSystemConfig(ctx, "font_zh", "")
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":    true,
		"fonts": a.cards.ListFonts(),
		"files": a.cards.ListFontFiles(),
	})
}

func (a *API) handlePreviewFontCard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var body struct {
		Style  string `json:"style"`
		FontEN string `json:"font_en"`
		FontZH string `json:"font_zh"`
		Text   string `json:"text"`
	}
	_ = readJSON(r, &body)
	style := strings.TrimSpace(body.Style)
	if style == "" {
		style = "mac-light"
	}
	fontEN := strings.TrimSpace(body.FontEN)
	fontZH := strings.TrimSpace(body.FontZH)
	if fontEN == "" {
		fontEN, _ = a.store.GetSystemConfig(ctx, "font_en")
	}
	if fontZH == "" {
		fontZH, _ = a.store.GetSystemConfig(ctx, "font_zh")
	}
	text := strings.TrimSpace(body.Text)
	if text == "" {
		text = "[YukiNoticer] Service Alert / 服务告警\nRoute: alertmanager-critical\nStatus: OK (200) · Latency: 18ms\nHost: prod-node-01"
	}
	pngBytes, err := a.cards.RenderPNG(text, style, fontEN, fontZH)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pngBytes)
}

func (a *API) handleGetCORSSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.cors.Get())
}

func (a *API) handleUpdateCORSSettings(w http.ResponseWriter, r *http.Request) {
	var body config.CORSConfig
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	body.AllowedOrigins = cleanSlice(body.AllowedOrigins)
	body.AllowedMethods = cleanSlice(body.AllowedMethods)
	body.AllowedHeaders = cleanSlice(body.AllowedHeaders)
	body.ExposeHeaders = cleanSlice(body.ExposeHeaders)
	if body.MaxAgeSec < 0 {
		body.MaxAgeSec = 600
	}
	raw, err := json.Marshal(body)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := a.store.SetSystemConfig(r.Context(), corsConfigKey, string(raw)); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	a.cors.Update(body)
	writeJSON(w, http.StatusOK, a.cors.Get())
}

// Listeners (shared + webhook-only extra ports)
func (a *API) handleListListeners(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"share_webhook_on_admin": a.srvMgr.ShareWebhookOnAdmin(),
		"listeners":              a.srvMgr.ListListeners(),
	})
}

func (a *API) handleUpdatePrimaryListener(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ShareWebhookOnAdmin bool `json:"share_webhook_on_admin"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	if err := a.srvMgr.SetShareWebhookOnAdmin(r.Context(), body.ShareWebhookOnAdmin); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	a.handleListListeners(w, r)
}

func (a *API) handleAddListener(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Addr string `json:"addr"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	info, err := a.srvMgr.AddManagedListener(r.Context(), body.Addr)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, info)
}

func (a *API) handleToggleListener(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	info, err := a.srvMgr.ToggleManagedListener(r.Context(), r.PathValue("id"), body.Enabled)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func (a *API) handleDeleteListener(w http.ResponseWriter, r *http.Request) {
	if err := a.srvMgr.RemoveManagedListener(r.Context(), r.PathValue("id")); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// LoadStoredCORS restores CORS policy persisted in DB into live CORSManager on startup.
func LoadStoredCORS(ctx context.Context, store *db.Store, corsMgr *middleware.CORSManager) {
	raw, err := store.GetSystemConfig(ctx, corsConfigKey)
	if err != nil || strings.TrimSpace(raw) == "" {
		return
	}
	var cfg config.CORSConfig
	if err := json.Unmarshal([]byte(raw), &cfg); err == nil {
		corsMgr.Update(cfg)
	}
}

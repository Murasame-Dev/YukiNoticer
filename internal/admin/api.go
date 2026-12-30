package admin

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"yukinoticer/internal/config"
	"yukinoticer/internal/db"
	"yukinoticer/internal/metrics"
	"yukinoticer/internal/middleware"
	"yukinoticer/internal/notifier"
	"yukinoticer/internal/onebot"
	"yukinoticer/internal/renderer"
	"yukinoticer/internal/server"
	"yukinoticer/internal/settings"
	"yukinoticer/internal/webhook"
)

type API struct {
	settings    *settings.Manager
	cfg         *config.Config
	store       *db.Store
	auth        *middleware.Authenticator
	cors        *middleware.CORSManager
	onebot      *onebot.Manager
	notifier    *notifier.Registry
	metrics     *metrics.Collector
	cards       *renderer.CardRenderer
	dispatcher  *webhook.Dispatcher
	srvMgr      *server.Manager
	ceremonies  *ceremonyStore
	oauthStates *oauthStateStore
	oidcCache   *oidcDiscoveryCache
}

func NewAPI(
	cfg *config.Config,
	store *db.Store,
	auth *middleware.Authenticator,
	cors *middleware.CORSManager,
	ob *onebot.Manager,
	notif *notifier.Registry,
	m *metrics.Collector,
	cards *renderer.CardRenderer,
	disp *webhook.Dispatcher,
	srvMgr *server.Manager,
	policies *settings.Manager,
) *API {
	return &API{
		settings:    policies,
		cfg:         cfg,
		store:       store,
		auth:        auth,
		cors:        cors,
		onebot:      ob,
		notifier:    notif,
		metrics:     m,
		cards:       cards,
		dispatcher:  disp,
		srvMgr:      srvMgr,
		ceremonies:  newCeremonyStore(),
		oauthStates: newOAuthStateStore(),
		oidcCache:   newOIDCDiscoveryCache(),
	}
}

func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()
	reqAuth := a.auth.RequireAuth
	reqAdmin := a.auth.RequireAdmin

	// Public endpoints
	mux.HandleFunc("GET /api/public/site", a.handleGetPublicSite)
	mux.HandleFunc("GET /api/assets/wallpapers/{filename}", a.handleServeWallpaper)
	mux.HandleFunc("GET /api/assets/brand/{filename}", a.handleServeBrandAsset)
	mux.HandleFunc("GET /api/auth/bootstrap", a.handleBootstrap)
	mux.HandleFunc("POST /api/auth/setup", a.handleSetup)
	mux.HandleFunc("POST /api/auth/login", a.handleLogin)
	mux.HandleFunc("POST /api/auth/register", a.handleRegister)
	mux.HandleFunc("POST /api/auth/logout", a.handleLogout)

	// Passkey (WebAuthn) public login endpoints
	mux.HandleFunc("POST /api/auth/passkey/login/options", a.handlePasskeyLoginOptions)
	mux.HandleFunc("POST /api/auth/passkey/login/verify", a.handlePasskeyLoginVerify)

	// OAuth2 / OIDC login & bind endpoints
	mux.HandleFunc("GET /api/auth/oauth/{id}/start", a.handleOAuthStart)
	mux.HandleFunc("GET /api/auth/oauth/{id}/callback", a.handleOAuthCallback)

	// Authenticated endpoints (self-account only; members have zero management access)
	mux.Handle("GET /api/auth/me", reqAuth(http.HandlerFunc(a.handleMe)))
	mux.Handle("POST /api/auth/password", reqAuth(http.HandlerFunc(a.handleChangePassword)))
	mux.Handle("GET /api/auth/passkey/credentials", reqAuth(http.HandlerFunc(a.handleListPasskeys)))
	mux.Handle("POST /api/auth/passkey/register/options", reqAuth(http.HandlerFunc(a.handlePasskeyRegisterOptions)))
	mux.Handle("POST /api/auth/passkey/register/verify", reqAuth(http.HandlerFunc(a.handlePasskeyRegisterVerify)))
	mux.Handle("PATCH /api/auth/passkey/credentials/{id}", reqAuth(http.HandlerFunc(a.handleRenamePasskey)))
	mux.Handle("DELETE /api/auth/passkey/credentials/{id}", reqAuth(http.HandlerFunc(a.handleDeletePasskey)))
	mux.Handle("GET /api/auth/oauth/identities", reqAuth(http.HandlerFunc(a.handleListOAuthIdentities)))
	mux.Handle("DELETE /api/auth/oauth/identities/{provider_id}", reqAuth(http.HandlerFunc(a.handleUnlinkOAuthIdentity)))

	// Admin-only management plane endpoints
	mux.Handle("GET /api/stats", reqAdmin(http.HandlerFunc(a.handleStats)))

	mux.Handle("GET /api/workspaces", reqAdmin(http.HandlerFunc(a.handleListWorkspaces)))
	mux.Handle("POST /api/workspaces", reqAdmin(http.HandlerFunc(a.handleCreateWorkspace)))
	mux.Handle("PATCH /api/workspaces/{id}", reqAdmin(http.HandlerFunc(a.handleUpdateWorkspace)))
	mux.Handle("DELETE /api/workspaces/{id}", reqAdmin(http.HandlerFunc(a.handleDeleteWorkspace)))

	mux.Handle("GET /api/routes", reqAdmin(http.HandlerFunc(a.handleListRoutes)))
	mux.Handle("POST /api/routes", reqAdmin(http.HandlerFunc(a.handleCreateRoute)))
	mux.Handle("GET /api/routes/{code}", reqAdmin(http.HandlerFunc(a.handleGetRoute)))
	mux.Handle("PATCH /api/routes/{code}", reqAdmin(http.HandlerFunc(a.handleUpdateRoute)))
	mux.Handle("DELETE /api/routes/{code}", reqAdmin(http.HandlerFunc(a.handleDeleteRoute)))
	mux.Handle("POST /api/routes/{code}/test", reqAdmin(http.HandlerFunc(a.handleTestRoute)))

	mux.Handle("GET /api/templates", reqAdmin(http.HandlerFunc(a.handleListTemplates)))
	mux.Handle("POST /api/templates", reqAdmin(http.HandlerFunc(a.handleCreateTemplate)))
	mux.Handle("GET /api/templates/{name}", reqAdmin(http.HandlerFunc(a.handleGetTemplate)))
	mux.Handle("PATCH /api/templates/{name}", reqAdmin(http.HandlerFunc(a.handleUpdateTemplate)))
	mux.Handle("DELETE /api/templates/{name}", reqAdmin(http.HandlerFunc(a.handleDeleteTemplate)))
	mux.Handle("POST /api/templates/preview", reqAdmin(http.HandlerFunc(a.handlePreviewTemplate)))

	mux.Handle("GET /api/mapwords", reqAdmin(http.HandlerFunc(a.handleListMapWords)))
	mux.Handle("POST /api/mapwords", reqAdmin(http.HandlerFunc(a.handleUpsertMapWord)))
	mux.Handle("DELETE /api/mapwords/{raw}", reqAdmin(http.HandlerFunc(a.handleDeleteMapWord)))

	mux.Handle("GET /api/blackwords", reqAdmin(http.HandlerFunc(a.handleListBlackWords)))
	mux.Handle("POST /api/blackwords", reqAdmin(http.HandlerFunc(a.handleUpsertBlackWord)))
	mux.Handle("DELETE /api/blackwords/{word}", reqAdmin(http.HandlerFunc(a.handleDeleteBlackWord)))

	mux.Handle("GET /api/logs", reqAdmin(http.HandlerFunc(a.handleListLogs)))
	mux.Handle("POST /api/logs/{id}/replay", reqAdmin(http.HandlerFunc(a.handleReplayAuditLog)))
	mux.Handle("POST /api/logs/prune", reqAdmin(http.HandlerFunc(a.handlePruneLogs)))

	mux.Handle("GET /api/jobs", reqAdmin(http.HandlerFunc(a.handleListJobs)))
	mux.Handle("POST /api/jobs/{id}/replay", reqAdmin(http.HandlerFunc(a.handleReplayJob)))
	mux.Handle("DELETE /api/jobs/{id}", reqAdmin(http.HandlerFunc(a.handleDeleteJob)))

	mux.Handle("GET /api/channels", reqAdmin(http.HandlerFunc(a.handleListChannels)))
	mux.Handle("POST /api/channels", reqAdmin(http.HandlerFunc(a.handleCreateChannel)))
	mux.Handle("PATCH /api/channels/{id}", reqAdmin(http.HandlerFunc(a.handleUpdateChannel)))
	mux.Handle("DELETE /api/channels/{id}", reqAdmin(http.HandlerFunc(a.handleDeleteChannel)))
	mux.Handle("POST /api/channels/{id}/test", reqAdmin(http.HandlerFunc(a.handleTestChannel)))

	mux.Handle("GET /api/onebot/connections", reqAdmin(http.HandlerFunc(a.handleListOneBot)))
	mux.Handle("POST /api/onebot/connections", reqAdmin(http.HandlerFunc(a.handleCreateOneBot)))
	mux.Handle("PATCH /api/onebot/connections/{id}", reqAdmin(http.HandlerFunc(a.handleUpdateOneBot)))
	mux.Handle("DELETE /api/onebot/connections/{id}", reqAdmin(http.HandlerFunc(a.handleDeleteOneBot)))
	mux.Handle("POST /api/onebot/connections/{id}/probe", reqAdmin(http.HandlerFunc(a.handleProbeOneBot)))
	mux.Handle("POST /api/onebot/connections/{id}/reconnect", reqAdmin(http.HandlerFunc(a.handleReconnectOneBot)))
	mux.Handle("POST /api/onebot/connections/{id}/test-send", reqAdmin(http.HandlerFunc(a.handleTestSendOneBot)))

	mux.Handle("GET /api/system/fonts", reqAdmin(http.HandlerFunc(a.handleListFonts)))
	mux.Handle("GET /api/system/fonts/files", reqAdmin(http.HandlerFunc(a.handleListFontFiles)))
	mux.Handle("POST /api/system/fonts/upload", reqAdmin(http.HandlerFunc(a.handleUploadFont)))
	mux.Handle("DELETE /api/system/fonts/{name}", reqAdmin(http.HandlerFunc(a.handleDeleteFont)))
	mux.Handle("POST /api/system/fonts/preview", reqAdmin(http.HandlerFunc(a.handlePreviewFontCard)))

	// Admin-only endpoints
	mux.Handle("GET /api/settings/site", reqAdmin(http.HandlerFunc(a.handleGetPublicSite)))
	mux.Handle("PUT /api/settings/site", reqAdmin(http.HandlerFunc(a.handleUpdateSiteSettings)))
	mux.Handle("GET /api/settings/system", reqAdmin(http.HandlerFunc(a.handleGetSystemSettings)))
	mux.Handle("PATCH /api/settings/system", reqAdmin(http.HandlerFunc(a.handleUpdateSystemSettings)))
	mux.Handle("GET /api/settings/cors", reqAdmin(http.HandlerFunc(a.handleGetCORSSettings)))
	mux.Handle("PUT /api/settings/cors", reqAdmin(http.HandlerFunc(a.handleUpdateCORSSettings)))
	mux.Handle("GET /api/settings/wallpapers", reqAdmin(http.HandlerFunc(a.handleGetWallpapers)))
	mux.Handle("PUT /api/settings/wallpapers", reqAdmin(http.HandlerFunc(a.handleUpdateWallpapers)))
	mux.Handle("POST /api/settings/wallpapers/upload", reqAdmin(http.HandlerFunc(a.handleUploadWallpaper)))
	mux.Handle("POST /api/settings/wallpapers/reset", reqAdmin(http.HandlerFunc(a.handleResetWallpapers)))
	mux.Handle("POST /api/settings/brand/upload", reqAdmin(http.HandlerFunc(a.handleUploadBrandLogo)))
	mux.Handle("POST /api/settings/brand/reset", reqAdmin(http.HandlerFunc(a.handleResetBrandLogo)))

	// Auth provider settings (Passkey & OAuth2/OIDC)
	mux.Handle("GET /api/settings/auth/passkey", reqAdmin(http.HandlerFunc(a.handleGetPasskeySettings)))
	mux.Handle("PUT /api/settings/auth/passkey", reqAdmin(http.HandlerFunc(a.handleUpdatePasskeySettings)))
	mux.Handle("GET /api/settings/auth/oauth", reqAdmin(http.HandlerFunc(a.handleListOAuthProvidersAdmin)))
	mux.Handle("POST /api/settings/auth/oauth", reqAdmin(http.HandlerFunc(a.handleCreateOAuthProvider)))
	mux.Handle("PATCH /api/settings/auth/oauth/{id}", reqAdmin(http.HandlerFunc(a.handleUpdateOAuthProvider)))
	mux.Handle("DELETE /api/settings/auth/oauth/{id}", reqAdmin(http.HandlerFunc(a.handleDeleteOAuthProvider)))
	mux.Handle("POST /api/settings/auth/oauth/discover", reqAdmin(http.HandlerFunc(a.handleDiscoverOIDC)))

	mux.Handle("GET /api/listeners", reqAdmin(http.HandlerFunc(a.handleListListeners)))
	mux.Handle("POST /api/listeners", reqAdmin(http.HandlerFunc(a.handleAddListener)))
	mux.Handle("PATCH /api/listeners/primary", reqAdmin(http.HandlerFunc(a.handleUpdatePrimaryListener)))
	mux.Handle("PATCH /api/listeners/{id}", reqAdmin(http.HandlerFunc(a.handleToggleListener)))
	mux.Handle("DELETE /api/listeners/{id}", reqAdmin(http.HandlerFunc(a.handleDeleteListener)))

	mux.Handle("GET /api/members", reqAdmin(http.HandlerFunc(a.handleListMembers)))
	mux.Handle("POST /api/members", reqAdmin(http.HandlerFunc(a.handleCreateMember)))
	mux.Handle("PATCH /api/members/{id}", reqAdmin(http.HandlerFunc(a.handleUpdateMember)))
	mux.Handle("DELETE /api/members/{id}", reqAdmin(http.HandlerFunc(a.handleDeleteMember)))

	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, detail string) {
	writeJSON(w, status, map[string]string{"detail": detail})
}

func readJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 4*1024*1024))
	return dec.Decode(dst)
}

func userToDTO(u *db.User) map[string]any {
	var createdAt *string
	if !u.CreatedAt.IsZero() {
		s := u.CreatedAt.UTC().Format(time.RFC3339)
		createdAt = &s
	}
	var lastActive *string
	if u.LastActiveAt != nil && !u.LastActiveAt.IsZero() {
		s := u.LastActiveAt.UTC().Format(time.RFC3339)
		lastActive = &s
	}
	return map[string]any{
		"id":           u.ID,
		"username":     u.Username,
		"displayName":  u.DisplayName,
		"email":        u.Email,
		"role":         u.Role,
		"status":       u.Status,
		"department":   u.Department,
		"createdAt":    createdAt,
		"lastActiveAt": lastActive,
	}
}

func isRequestSecure(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https")
}

package admin

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"yukinoticer/internal/config"
	"yukinoticer/internal/db"
	"yukinoticer/internal/middleware"
	"yukinoticer/internal/webhook"
)

const passkeyConfigKey = "auth_passkey_config"
const ceremonyTTL = 5 * time.Minute

type storedCeremony struct {
	kind      string // "login" | "register"
	userID    string
	rpID      string
	rpOrigins []string
	uv        string
	session   *webauthn.SessionData
	expiresAt time.Time
}

type ceremonyStore struct {
	mu    sync.Mutex
	items map[string]storedCeremony
}

func newCeremonyStore() *ceremonyStore {
	return &ceremonyStore{items: make(map[string]storedCeremony)}
}

func (s *ceremonyStore) put(c storedCeremony) string {
	id := randomHex(16)
	now := time.Now().UTC()
	c.expiresAt = now.Add(ceremonyTTL)
	s.mu.Lock()
	for k, v := range s.items {
		if now.After(v.expiresAt) {
			delete(s.items, k)
		}
	}
	s.items[id] = c
	s.mu.Unlock()
	return id
}

func (s *ceremonyStore) consume(id, kind string) (storedCeremony, bool) {
	if id == "" {
		return storedCeremony{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.items[id]
	if !ok {
		return storedCeremony{}, false
	}
	delete(s.items, id)
	if c.kind != kind || time.Now().UTC().After(c.expiresAt) {
		return storedCeremony{}, false
	}
	return c, true
}

type webauthnUserAdapter struct {
	user  *db.User
	creds []webauthn.Credential
}

func (u *webauthnUserAdapter) WebAuthnID() []byte {
	return []byte(u.user.ID)
}

func (u *webauthnUserAdapter) WebAuthnName() string {
	return u.user.Username
}

func (u *webauthnUserAdapter) WebAuthnDisplayName() string {
	if strings.TrimSpace(u.user.DisplayName) != "" {
		return u.user.DisplayName
	}
	return u.user.Username
}

func (u *webauthnUserAdapter) WebAuthnCredentials() []webauthn.Credential {
	return u.creds
}

// Keep other login methods available if the stored Passkey policy is unreadable.
func (a *API) loadPasskeyConfig(ctx context.Context) config.PasskeyConfig {
	cfg, err := a.readPasskeyConfig(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "Passkey authentication disabled: failed to load policy", "err", err)
		return config.PasskeyConfig{Enabled: false}
	}
	return cfg
}

func (a *API) readPasskeyConfig(ctx context.Context) (config.PasskeyConfig, error) {
	raw, exists, err := a.store.LookupSystemConfig(ctx, passkeyConfigKey)
	if err != nil {
		return config.PasskeyConfig{}, err
	}
	defaults := config.Default().Auth.Passkey
	if !exists {
		return defaults, nil
	}
	// Never inherit enabled=true from defaults when a stored policy is incomplete.
	var cfg *config.PasskeyConfig
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return config.PasskeyConfig{}, fmt.Errorf("decode Passkey settings: %w", err)
	}
	if cfg == nil {
		return config.PasskeyConfig{}, errors.New("stored Passkey settings must be an object")
	}
	if strings.TrimSpace(cfg.RPDisplayName) == "" {
		cfg.RPDisplayName = defaults.RPDisplayName
	}
	uv := strings.ToLower(strings.TrimSpace(cfg.UserVerification))
	switch uv {
	case "":
		uv = defaults.UserVerification
	case "preferred", "required", "discouraged":
	default:
		return config.PasskeyConfig{}, errors.New("invalid stored Passkey user verification policy")
	}
	cfg.UserVerification = uv
	if cfg.RPOrigins == nil {
		cfg.RPOrigins = []string{}
	}
	return *cfg, nil
}

var errPasskeyRequiresDomain = errors.New("passkey requires a domain name")

func isIPAddress(host string) bool {
	return net.ParseIP(strings.Trim(strings.TrimSpace(host), "[]")) != nil
}

func isLoopbackIP(host string) bool {
	ip := net.ParseIP(strings.Trim(strings.TrimSpace(host), "[]"))
	return ip != nil && ip.IsLoopback()
}

func (a *API) resolveWebAuthnForRequest(r *http.Request, cfg config.PasskeyConfig) (*webauthn.WebAuthn, string, []string, error) {
	nginxMode := a.store.GetSystemBool(r.Context(), "nginx_mode", false)
	reqHost := r.Host
	if nginxMode {
		if fh := strings.TrimSpace(r.Header.Get("X-Forwarded-Host")); fh != "" {
			reqHost = strings.TrimSpace(strings.Split(fh, ",")[0])
		}
	}
	hostOnly := reqHost
	reqPort := ""
	if h, p, err := net.SplitHostPort(reqHost); err == nil {
		hostOnly = h
		reqPort = p
	}
	hostOnly = strings.TrimSpace(hostOnly)

	rpID := strings.TrimSpace(cfg.RPID)
	if rpID == "" {
		rpID = hostOnly
	}
	// If backend was accessed via an IP (e.g. Vite proxy forwarding to 127.0.0.1:8080),
	// prefer a non-IP hostname from the browser Origin header when rp_id is not explicitly configured.
	if strings.TrimSpace(cfg.RPID) == "" && isIPAddress(rpID) {
		if hdrOrigin := strings.TrimSpace(r.Header.Get("Origin")); hdrOrigin != "" {
			if u, err := url.Parse(hdrOrigin); err == nil && u.Hostname() != "" && !isIPAddress(u.Hostname()) {
				rpID = u.Hostname()
			}
		}
	}
	if rpID == "" {
		rpID = "localhost"
	}
	if isIPAddress(rpID) {
		if isLoopbackIP(rpID) {
			hint := "http://localhost"
			if reqPort != "" {
				hint += ":" + reqPort
			}
			return nil, "", nil, fmt.Errorf("%w: Passkey cannot be used on an IP address (%s). Open %s for local use, or configure a domain in auth.passkey.rp_id.", errPasskeyRequiresDomain, rpID, hint)
		}
		return nil, "", nil, fmt.Errorf("%w: Passkey requires a domain name (HTTPS) and cannot be used on a raw IP address (%s). Configure a domain and auth.passkey.rp_id.", errPasskeyRequiresDomain, rpID)
	}

	scheme := "http"
	if isRequestSecure(r) {
		scheme = "https"
	}
	var origins []string
	seen := make(map[string]bool)
	addOrigin := func(o string) {
		o = strings.TrimRight(strings.TrimSpace(o), "/")
		if o != "" && !seen[o] {
			seen[o] = true
			origins = append(origins, o)
		}
	}
	if len(cfg.RPOrigins) > 0 {
		for _, o := range cfg.RPOrigins {
			addOrigin(o)
		}
	} else {
		if reqHost != "" {
			addOrigin(fmt.Sprintf("%s://%s", scheme, reqHost))
		}
		if hdrOrigin := strings.TrimSpace(r.Header.Get("Origin")); hdrOrigin != "" {
			// Accept matching Origin for dev proxy (e.g. http://localhost:5173 -> http://127.0.0.1:8080)
			if strings.Contains(hdrOrigin, "://"+rpID) ||
				strings.HasPrefix(hdrOrigin, "http://localhost") ||
				strings.HasPrefix(hdrOrigin, "http://127.0.0.1") {
				addOrigin(hdrOrigin)
			}
		}
	}
	if len(origins) == 0 {
		origins = []string{fmt.Sprintf("%s://%s", scheme, rpID)}
	}

	wa, err := webauthn.New(&webauthn.Config{
		RPID:          rpID,
		RPDisplayName: cfg.RPDisplayName,
		RPOrigins:     origins,
	})
	if err != nil {
		return nil, "", nil, err
	}
	return wa, rpID, origins, nil
}

func (a *API) buildWebAuthnUser(ctx context.Context, user *db.User) (*webauthnUserAdapter, error) {
	stored, err := a.store.ListPasskeysByUser(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	creds := make([]webauthn.Credential, 0, len(stored))
	for _, sc := range stored {
		var c webauthn.Credential
		if err := json.Unmarshal([]byte(sc.CredentialJSON), &c); err == nil {
			creds = append(creds, c)
		}
	}
	return &webauthnUserAdapter{user: user, creds: creds}, nil
}

func toProtocolUV(uv string) protocol.UserVerificationRequirement {
	switch strings.ToLower(strings.TrimSpace(uv)) {
	case "required":
		return protocol.VerificationRequired
	case "discouraged":
		return protocol.VerificationDiscouraged
	default:
		return protocol.VerificationPreferred
	}
}

func formatPasskeyDTO(c db.PasskeyCredential) map[string]any {
	var lastUsed *int64
	if c.LastUsedAt != nil && !c.LastUsedAt.IsZero() {
		ms := c.LastUsedAt.UnixMilli()
		lastUsed = &ms
	}
	return map[string]any{
		"id":           c.ID,
		"name":         c.Name,
		"aaguid":       c.AAGUID,
		"deviceType":   c.DeviceType,
		"backedUp":     c.BackedUp,
		"transports":   c.Transports,
		"signCount":    c.SignCount,
		"registeredAt": c.CreatedAt.UnixMilli(),
		"lastUsedAt":   lastUsed,
	}
}

// Admin settings
func (a *API) handleGetPasskeySettings(w http.ResponseWriter, r *http.Request) {
	cfg, err := a.readPasskeyConfig(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (a *API) handleUpdatePasskeySettings(w http.ResponseWriter, r *http.Request) {
	var body config.PasskeyConfig
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	body.RPDisplayName = strings.TrimSpace(body.RPDisplayName)
	if body.RPDisplayName == "" {
		body.RPDisplayName = config.Default().Auth.Passkey.RPDisplayName
	}
	body.RPID = strings.TrimSpace(body.RPID)
	if body.RPID != "" && isIPAddress(body.RPID) {
		writeErr(w, http.StatusBadRequest, "RP ID must be a valid domain name (e.g. localhost or example.com), not an IP address")
		return
	}
	body.RPOrigins = cleanSlice(body.RPOrigins)
	uv := strings.ToLower(strings.TrimSpace(body.UserVerification))
	if uv != "required" && uv != "discouraged" {
		uv = "preferred"
	}
	body.UserVerification = uv

	raw, err := json.Marshal(body)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := a.store.SetSystemConfig(r.Context(), passkeyConfigKey, string(raw)); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, body)
}

// Public discoverable login
func (a *API) handlePasskeyLoginOptions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	cfg := a.loadPasskeyConfig(ctx)
	if !cfg.Enabled {
		writeErr(w, http.StatusForbidden, "Passkey authentication is disabled")
		return
	}
	wa, rpID, origins, err := a.resolveWebAuthnForRequest(r, cfg)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, errPasskeyRequiresDomain) {
			status = http.StatusBadRequest
		}
		writeErr(w, status, err.Error())
		return
	}
	assertion, session, err := wa.BeginDiscoverableLogin(
		webauthn.WithUserVerification(toProtocolUV(cfg.UserVerification)),
	)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	// Ensure allowCredentials is explicitly [] for discoverable flow
	assertion.Response.AllowedCredentials = []protocol.CredentialDescriptor{}
	ceremonyID := a.ceremonies.put(storedCeremony{
		kind:      "login",
		rpID:      rpID,
		rpOrigins: origins,
		uv:        cfg.UserVerification,
		session:   session,
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"ceremony_id": ceremonyID,
		"publicKey":   assertion.Response,
	})
}

func (a *API) handlePasskeyLoginVerify(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	nginxMode := a.store.GetSystemBool(ctx, "nginx_mode", false)
	ip := webhook.ExtractClientIP(r, nginxMode)
	if !a.auth.AllowLogin(ip) {
		writeErr(w, http.StatusTooManyRequests, "Too many login attempts")
		return
	}
	cfg := a.loadPasskeyConfig(ctx)
	if !cfg.Enabled {
		writeErr(w, http.StatusForbidden, "Passkey authentication is disabled")
		return
	}
	ceremonyID := strings.TrimSpace(r.Header.Get("X-WebAuthn-Ceremony"))
	if ceremonyID == "" {
		ceremonyID = strings.TrimSpace(r.URL.Query().Get("ceremony_id"))
	}
	ceremony, ok := a.ceremonies.consume(ceremonyID, "login")
	if !ok {
		writeErr(w, http.StatusBadRequest, "Passkey login challenge expired or invalid")
		return
	}

	parsed, err := protocol.ParseCredentialRequestResponse(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid WebAuthn assertion response")
		return
	}
	credID := base64.RawURLEncoding.EncodeToString(parsed.RawID)
	storedCred, err := a.store.GetPasskeyByID(ctx, credID)
	if err != nil {
		// Explicit 404 so browser clients invoke Signal API signalUnknownCredential
		writeErr(w, http.StatusNotFound, "Passkey credential not found")
		return
	}
	user, err := a.store.GetUserByID(ctx, storedCred.UserID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "Account not found")
		return
	}
	if user.Status != "active" {
		writeErr(w, http.StatusForbidden, "Account is disabled")
		return
	}

	wa, err := webauthn.New(&webauthn.Config{
		RPID:          ceremony.rpID,
		RPDisplayName: cfg.RPDisplayName,
		RPOrigins:     ceremony.rpOrigins,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	// Respect server-persisted UV level from the options ceremony
	sessionCopy := *ceremony.session
	if ceremony.uv != "required" {
		sessionCopy.UserVerification = protocol.VerificationPreferred
	}

	cred, err := wa.ValidateDiscoverableLogin(func(rawID, userHandle []byte) (webauthn.User, error) {
		return a.buildWebAuthnUser(ctx, user)
	}, sessionCopy, parsed)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "Passkey verification failed: "+err.Error())
		return
	}

	if err := a.store.UpdatePasskeyUsage(ctx, storedCred.ID, cred.Authenticator.SignCount, cred.Flags.BackupState); err != nil {
		writeErr(w, http.StatusInternalServerError, "Failed to update Passkey usage")
		return
	}

	sess, err := a.store.CreateSession(ctx, user.ID, ip, r.UserAgent(), sessionTTL)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	middleware.SetSessionCookie(w, sess.ID, sess.ExpiresAt, isRequestSecure(r))
	writeJSON(w, http.StatusOK, map[string]any{"user": userToDTO(user)})
}

// Authenticated passkey registration & management
func (a *API) handleListPasskeys(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := middleware.UserFromContext(ctx)
	cfg := a.loadPasskeyConfig(ctx)
	_, rpID, _, rpErr := a.resolveWebAuthnForRequest(r, cfg)
	domainErr := ""
	if rpErr != nil && errors.Is(rpErr, errPasskeyRequiresDomain) {
		domainErr = rpErr.Error()
	}

	list, err := a.store.ListPasskeysByUser(ctx, user.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	items := make([]map[string]any, 0, len(list))
	for _, c := range list {
		items = append(items, formatPasskeyDTO(c))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled":     cfg.Enabled,
		"rpId":        rpID,
		"domainError": domainErr,
		"userId":      base64.RawURLEncoding.EncodeToString([]byte(user.ID)),
		"credentials": items,
	})
}

func (a *API) handlePasskeyRegisterOptions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := middleware.UserFromContext(ctx)
	cfg := a.loadPasskeyConfig(ctx)
	if !cfg.Enabled {
		writeErr(w, http.StatusForbidden, "Passkey authentication is disabled")
		return
	}
	var body struct {
		Promotion bool `json:"promotion"`
	}
	_ = readJSON(r, &body)

	wa, rpID, origins, err := a.resolveWebAuthnForRequest(r, cfg)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, errPasskeyRequiresDomain) {
			status = http.StatusBadRequest
		}
		writeErr(w, status, err.Error())
		return
	}
	adapter, err := a.buildWebAuthnUser(ctx, user)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	exclusions := make([]protocol.CredentialDescriptor, 0, len(adapter.creds))
	for _, c := range adapter.creds {
		exclusions = append(exclusions, c.Descriptor())
	}
	reqResident := true
	sel := protocol.AuthenticatorSelection{
		ResidentKey:        protocol.ResidentKeyRequirementRequired,
		RequireResidentKey: &reqResident,
		UserVerification:   toProtocolUV(cfg.UserVerification),
	}
	if body.Promotion {
		sel.AuthenticatorAttachment = protocol.Platform
	}

	creation, session, err := wa.BeginRegistration(
		adapter,
		webauthn.WithAuthenticatorSelection(sel),
		webauthn.WithExclusions(exclusions),
	)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	ceremonyID := a.ceremonies.put(storedCeremony{
		kind:      "register",
		userID:    user.ID,
		rpID:      rpID,
		rpOrigins: origins,
		uv:        cfg.UserVerification,
		session:   session,
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"ceremony_id": ceremonyID,
		"publicKey":   creation.Response,
	})
}

func (a *API) handlePasskeyRegisterVerify(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := middleware.UserFromContext(ctx)
	cfg := a.loadPasskeyConfig(ctx)
	if !cfg.Enabled {
		writeErr(w, http.StatusForbidden, "Passkey authentication is disabled")
		return
	}
	ceremonyID := strings.TrimSpace(r.Header.Get("X-WebAuthn-Ceremony"))
	if ceremonyID == "" {
		ceremonyID = strings.TrimSpace(r.URL.Query().Get("ceremony_id"))
	}
	ceremony, ok := a.ceremonies.consume(ceremonyID, "register")
	if !ok || ceremony.userID != user.ID {
		writeErr(w, http.StatusBadRequest, "Passkey registration challenge expired or invalid")
		return
	}

	wa, err := webauthn.New(&webauthn.Config{
		RPID:          ceremony.rpID,
		RPDisplayName: cfg.RPDisplayName,
		RPOrigins:     ceremony.rpOrigins,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	adapter, err := a.buildWebAuthnUser(ctx, user)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	sessionCopy := *ceremony.session
	if ceremony.uv != "required" {
		sessionCopy.UserVerification = protocol.VerificationPreferred
	}

	cred, err := wa.FinishRegistration(adapter, sessionCopy, r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "Passkey registration failed: "+err.Error())
		return
	}
	credJSON, err := json.Marshal(cred)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	transports := make([]string, 0, len(cred.Transport))
	for _, tr := range cred.Transport {
		transports = append(transports, string(tr))
	}
	aaguidStr := formatAAGUID(cred.Authenticator.AAGUID)
	deviceType := "singleDevice"
	if cred.Flags.BackupEligible {
		deviceType = "multiDevice"
	}
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" {
		name = strings.TrimSpace(r.Header.Get("X-Passkey-Name"))
	}
	rec := &db.PasskeyCredential{
		ID:             base64.RawURLEncoding.EncodeToString(cred.ID),
		UserID:         user.ID,
		Name:           name,
		AAGUID:         aaguidStr,
		DeviceType:     deviceType,
		BackedUp:       cred.Flags.BackupState,
		Transports:     transports,
		SignCount:      cred.Authenticator.SignCount,
		CredentialJSON: string(credJSON),
	}
	if err := a.store.CreatePasskey(ctx, rec); err != nil {
		if errors.Is(err, db.ErrConflict) {
			writeErr(w, http.StatusConflict, "This passkey is already registered")
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, formatPasskeyDTO(*rec))
}

func (a *API) handleRenamePasskey(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := middleware.UserFromContext(ctx)
	var body struct {
		Name string `json:"name"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	updated, err := a.store.RenamePasskey(ctx, r.PathValue("id"), user.ID, body.Name)
	if err != nil {
		writeErr(w, http.StatusNotFound, "Passkey not found")
		return
	}
	writeJSON(w, http.StatusOK, formatPasskeyDTO(*updated))
}

func (a *API) handleDeletePasskey(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := middleware.UserFromContext(ctx)
	if err := a.store.DeletePasskey(ctx, r.PathValue("id"), user.ID); err != nil {
		writeErr(w, http.StatusNotFound, "Passkey not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func formatAAGUID(raw []byte) string {
	if len(raw) != 16 {
		return "00000000-0000-0000-0000-000000000000"
	}
	return fmt.Sprintf("%x-%x-%x-%x-%x", raw[0:4], raw[4:6], raw[6:8], raw[8:10], raw[10:16])
}

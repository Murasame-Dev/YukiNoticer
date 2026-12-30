package admin

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"yukinoticer/internal/db"
	"yukinoticer/internal/middleware"
	"yukinoticer/internal/webhook"
)

const oauthStateCookieName = "yn_oauth_state"
const oauthStateTTL = 10 * time.Minute

type oauthStateRecord struct {
	providerID   string
	codeVerifier string
	redirectURL  string
	bindUserID   string
	expiresAt    time.Time
}

type oauthStateStore struct {
	mu    sync.Mutex
	items map[string]oauthStateRecord
}

func newOAuthStateStore() *oauthStateStore {
	return &oauthStateStore{items: make(map[string]oauthStateRecord)}
}

func (s *oauthStateStore) put(state string, rec oauthStateRecord) {
	now := time.Now().UTC()
	rec.expiresAt = now.Add(oauthStateTTL)
	s.mu.Lock()
	for k, v := range s.items {
		if now.After(v.expiresAt) {
			delete(s.items, k)
		}
	}
	s.items[state] = rec
	s.mu.Unlock()
}

func (s *oauthStateStore) consume(state string) (oauthStateRecord, bool) {
	if state == "" {
		return oauthStateRecord{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.items[state]
	if !ok {
		return oauthStateRecord{}, false
	}
	delete(s.items, state)
	if time.Now().UTC().After(rec.expiresAt) {
		return oauthStateRecord{}, false
	}
	return rec, true
}

type oidcDiscoveryDoc struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	UserInfoEndpoint      string `json:"userinfo_endpoint"`
}

type cachedOIDCDoc struct {
	doc       oidcDiscoveryDoc
	expiresAt time.Time
}

type oidcDiscoveryCache struct {
	mu    sync.Mutex
	items map[string]cachedOIDCDoc
}

func newOIDCDiscoveryCache() *oidcDiscoveryCache {
	return &oidcDiscoveryCache{items: make(map[string]cachedOIDCDoc)}
}

func (c *oidcDiscoveryCache) fetch(ctx context.Context, issuerURL string) (*oidcDiscoveryDoc, error) {
	base := strings.TrimRight(strings.TrimSpace(issuerURL), "/")
	if base == "" {
		return nil, errors.New("issuer_url is empty")
	}
	now := time.Now().UTC()
	c.mu.Lock()
	if cached, ok := c.items[base]; ok && now.Before(cached.expiresAt) {
		c.mu.Unlock()
		doc := cached.doc
		return &doc, nil
	}
	c.mu.Unlock()

	wellKnown := base + "/.well-known/openid-configuration"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, wellKnown, nil)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("oidc discovery returned http %d", resp.StatusCode)
	}
	var doc oidcDiscoveryDoc
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&doc); err != nil {
		return nil, fmt.Errorf("invalid oidc discovery document: %w", err)
	}
	c.mu.Lock()
	c.items[base] = cachedOIDCDoc{doc: doc, expiresAt: now.Add(15 * time.Minute)}
	c.mu.Unlock()
	return &doc, nil
}

type resolvedOAuthEndpoints struct {
	authURL     string
	tokenURL    string
	userInfoURL string
	scopes      []string
}

func (a *API) resolveOAuthEndpoints(ctx context.Context, p *db.OAuthProvider) (resolvedOAuthEndpoints, error) {
	ep := resolvedOAuthEndpoints{
		authURL:     strings.TrimSpace(p.AuthURL),
		tokenURL:    strings.TrimSpace(p.TokenURL),
		userInfoURL: strings.TrimSpace(p.UserInfoURL),
		scopes:      p.Scopes,
	}
	switch strings.ToLower(p.Kind) {
	case "github":
		if ep.authURL == "" {
			ep.authURL = "https://github.com/login/oauth/authorize"
		}
		if ep.tokenURL == "" {
			ep.tokenURL = "https://github.com/login/oauth/access_token"
		}
		if ep.userInfoURL == "" {
			ep.userInfoURL = "https://api.github.com/user"
		}
		if len(ep.scopes) == 0 {
			ep.scopes = []string{"read:user", "user:email"}
		}
	case "google":
		if ep.authURL == "" {
			ep.authURL = "https://accounts.google.com/o/oauth2/v2/auth"
		}
		if ep.tokenURL == "" {
			ep.tokenURL = "https://oauth2.googleapis.com/token"
		}
		if ep.userInfoURL == "" {
			ep.userInfoURL = "https://openidconnect.googleapis.com/v1/userinfo"
		}
		if len(ep.scopes) == 0 {
			ep.scopes = []string{"openid", "email", "profile"}
		}
	case "oidc":
		if (ep.authURL == "" || ep.tokenURL == "" || ep.userInfoURL == "") && strings.TrimSpace(p.IssuerURL) != "" {
			doc, err := a.oidcCache.fetch(ctx, p.IssuerURL)
			if err != nil {
				return ep, err
			}
			if ep.authURL == "" {
				ep.authURL = doc.AuthorizationEndpoint
			}
			if ep.tokenURL == "" {
				ep.tokenURL = doc.TokenEndpoint
			}
			if ep.userInfoURL == "" {
				ep.userInfoURL = doc.UserInfoEndpoint
			}
		}
		if len(ep.scopes) == 0 {
			ep.scopes = []string{"openid", "profile", "email"}
		}
	}
	if ep.authURL == "" || ep.tokenURL == "" || ep.userInfoURL == "" {
		return ep, errors.New("oauth provider endpoints (auth_url, token_url, userinfo_url) are incomplete")
	}
	return ep, nil
}

func (a *API) deriveOAuthCallbackURL(r *http.Request, p *db.OAuthProvider) string {
	if strings.TrimSpace(p.RedirectURL) != "" {
		return strings.TrimSpace(p.RedirectURL)
	}
	nginxMode := a.store.GetSystemBool(r.Context(), "nginx_mode", false)
	scheme := "http"
	if isRequestSecure(r) {
		scheme = "https"
	}
	host := r.Host
	if nginxMode {
		if fh := strings.TrimSpace(r.Header.Get("X-Forwarded-Host")); fh != "" {
			host = strings.TrimSpace(strings.Split(fh, ",")[0])
		}
	}
	return fmt.Sprintf("%s://%s/api/auth/oauth/%s/callback", scheme, host, url.PathEscape(p.ID))
}

func redirectOAuthError(w http.ResponseWriter, r *http.Request, msg string) {
	http.Redirect(w, r, "/login?oauth_error="+url.QueryEscape(msg), http.StatusFound)
}

func (a *API) handleOAuthStart(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	provider, err := a.store.GetOAuthProvider(ctx, id)
	if err != nil || !provider.Enabled || strings.TrimSpace(provider.ClientID) == "" {
		redirectOAuthError(w, r, "OAuth provider is unavailable")
		return
	}

	ep, err := a.resolveOAuthEndpoints(ctx, provider)
	if err != nil {
		redirectOAuthError(w, r, err.Error())
		return
	}

	bindUserID := ""
	if r.URL.Query().Get("mode") == "bind" {
		user, _, err := a.auth.ResolveUser(r)
		if err != nil {
			redirectOAuthError(w, r, "Sign in before binding an external account")
			return
		}
		bindUserID = user.ID
	}

	state := randomHex(24)
	verifierBytes := make([]byte, 32)
	_, _ = rand.Read(verifierBytes)
	verifier := base64.RawURLEncoding.EncodeToString(verifierBytes)
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	redirectURL := a.deriveOAuthCallbackURL(r, provider)

	a.oauthStates.put(state, oauthStateRecord{
		providerID:   provider.ID,
		codeVerifier: verifier,
		redirectURL:  redirectURL,
		bindUserID:   bindUserID,
	})

	http.SetCookie(w, &http.Cookie{
		Name:     oauthStateCookieName,
		Value:    state,
		Path:     "/",
		MaxAge:   int(oauthStateTTL.Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isRequestSecure(r),
	})

	u, err := url.Parse(ep.authURL)
	if err != nil {
		redirectOAuthError(w, r, "Invalid authorization URL")
		return
	}
	q := u.Query()
	q.Set("response_type", "code")
	q.Set("client_id", provider.ClientID)
	q.Set("redirect_uri", redirectURL)
	q.Set("state", state)
	if len(ep.scopes) > 0 {
		q.Set("scope", strings.Join(ep.scopes, " "))
	}
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	u.RawQuery = q.Encode()

	http.Redirect(w, r, u.String(), http.StatusFound)
}

func (a *API) handleOAuthCallback(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if errParam := strings.TrimSpace(r.URL.Query().Get("error")); errParam != "" {
		desc := strings.TrimSpace(r.URL.Query().Get("error_description"))
		if desc != "" {
			errParam = errParam + ": " + desc
		}
		redirectOAuthError(w, r, errParam)
		return
	}

	code := strings.TrimSpace(r.URL.Query().Get("code"))
	state := strings.TrimSpace(r.URL.Query().Get("state"))
	stateCookie, err := r.Cookie(oauthStateCookieName)
	http.SetCookie(w, &http.Cookie{
		Name:     oauthStateCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	if err != nil || stateCookie.Value == "" || stateCookie.Value != state || code == "" {
		redirectOAuthError(w, r, "Invalid or expired OAuth state")
		return
	}

	rec, ok := a.oauthStates.consume(state)
	if !ok || rec.providerID != r.PathValue("id") {
		redirectOAuthError(w, r, "OAuth state expired or mismatched")
		return
	}

	provider, err := a.store.GetOAuthProvider(ctx, rec.providerID)
	if err != nil || !provider.Enabled {
		redirectOAuthError(w, r, "OAuth provider is disabled")
		return
	}
	ep, err := a.resolveOAuthEndpoints(ctx, provider)
	if err != nil {
		redirectOAuthError(w, r, err.Error())
		return
	}

	accessToken, err := exchangeOAuthToken(ctx, ep.tokenURL, provider.ClientID, provider.ClientSecret, code, rec.redirectURL, rec.codeVerifier)
	if err != nil {
		redirectOAuthError(w, r, "Token exchange failed: "+err.Error())
		return
	}

	profile, err := fetchOAuthUserProfile(ctx, provider, ep.userInfoURL, accessToken)
	if err != nil {
		redirectOAuthError(w, r, "Failed to fetch user profile: "+err.Error())
		return
	}
	if profile.subject == "" {
		redirectOAuthError(w, r, "OAuth provider did not return a user identifier")
		return
	}

	// Mode 1: Bind external account to currently signed-in user
	if rec.bindUserID != "" {
		if existing, err := a.store.GetOAuthIdentityByProviderSubject(ctx, provider.ID, profile.subject); err == nil && existing != nil && existing.UserID != rec.bindUserID {
			redirectOAuthError(w, r, "This external account is already linked to another user")
			return
		}
		if err := a.store.UpsertOAuthIdentity(ctx, &db.UserOAuthIdentity{
			UserID:     rec.bindUserID,
			ProviderID: provider.ID,
			Subject:    profile.subject,
			Email:      profile.email,
			Username:   profile.username,
		}); err != nil {
			redirectOAuthError(w, r, "Failed to link account: "+err.Error())
			return
		}
		http.Redirect(w, r, "/?oauth_bound=1", http.StatusFound)
		return
	}

	// Mode 2: Sign in via OAuth
	var user *db.User
	if ident, err := a.store.GetOAuthIdentityByProviderSubject(ctx, provider.ID, profile.subject); err == nil && ident != nil {
		u, err := a.store.GetUserByID(ctx, ident.UserID)
		if err == nil {
			user = u
			_ = a.store.UpsertOAuthIdentity(ctx, &db.UserOAuthIdentity{
				UserID:     u.ID,
				ProviderID: provider.ID,
				Subject:    profile.subject,
				Email:      profile.email,
				Username:   profile.username,
			})
		}
	}
	if user == nil && provider.AutoLinkByEmail && profile.email != "" {
		if existing, err := a.store.GetUserByEmail(ctx, profile.email); err == nil && existing != nil {
			user = existing
			_ = a.store.UpsertOAuthIdentity(ctx, &db.UserOAuthIdentity{
				UserID:     user.ID,
				ProviderID: provider.ID,
				Subject:    profile.subject,
				Email:      profile.email,
				Username:   profile.username,
			})
		}
	}
	if user == nil {
		if !provider.AllowSignup {
			redirectOAuthError(w, r, "No account is linked to this OAuth identity and auto-signup is disabled")
			return
		}
		baseName := sanitizeOAuthUsername(profile.username, profile.email, provider.Kind)
		username := baseName
		for i := 1; i <= 50; i++ {
			if _, err := a.store.GetUserByUsername(ctx, username); errors.Is(err, db.ErrNotFound) {
				break
			}
			username = fmt.Sprintf("%s_%d", baseName, i)
		}
		randHash, err := db.HashPassword(randomHex(24))
		if err != nil {
			redirectOAuthError(w, r, err.Error())
			return
		}
		var emailPtr *string
		if profile.email != "" {
			em := profile.email
			emailPtr = &em
		}
		display := strings.TrimSpace(profile.displayName)
		if display == "" {
			display = username
		}
		role := provider.DefaultRole
		if role != "admin" {
			role = "user"
		}
		newUser := &db.User{
			Username:     username,
			DisplayName:  display,
			Email:        emailPtr,
			PasswordHash: randHash,
			Role:         role,
			Status:       "active",
			Department:   provider.Name,
		}
		if err := a.store.CreateUser(ctx, newUser); err != nil {
			redirectOAuthError(w, r, "Failed to create account: "+err.Error())
			return
		}
		user = newUser
		_ = a.store.UpsertOAuthIdentity(ctx, &db.UserOAuthIdentity{
			UserID:     user.ID,
			ProviderID: provider.ID,
			Subject:    profile.subject,
			Email:      profile.email,
			Username:   profile.username,
		})
	}

	if user.Status != "active" {
		redirectOAuthError(w, r, "Account is disabled")
		return
	}

	nginxMode := a.store.GetSystemBool(ctx, "nginx_mode", false)
	sess, err := a.store.CreateSession(ctx, user.ID, webhook.ExtractClientIP(r, nginxMode), r.UserAgent(), sessionTTL)
	if err != nil {
		redirectOAuthError(w, r, "Failed to create session")
		return
	}
	middleware.SetSessionCookie(w, sess.ID, sess.ExpiresAt, isRequestSecure(r))
	http.Redirect(w, r, "/", http.StatusFound)
}

func exchangeOAuthToken(ctx context.Context, tokenURL, clientID, clientSecret, code, redirectURL, codeVerifier string) (string, error) {
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", redirectURL)
	form.Set("client_id", clientID)
	if clientSecret != "" {
		form.Set("client_secret", clientSecret)
	}
	if codeVerifier != "" {
		form.Set("code_verifier", codeVerifier)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	client := &http.Client{Timeout: 12 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("http %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var parsed struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
		ErrorDesc   string `json:"error_description"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		// Fallback for form-encoded token responses (legacy GitHub)
		if vals, perr := url.ParseQuery(string(body)); perr == nil && vals.Get("access_token") != "" {
			return vals.Get("access_token"), nil
		}
		return "", fmt.Errorf("invalid token response: %w", err)
	}
	if parsed.Error != "" {
		return "", fmt.Errorf("%s: %s", parsed.Error, parsed.ErrorDesc)
	}
	if parsed.AccessToken == "" {
		return "", errors.New("empty access_token in response")
	}
	return parsed.AccessToken, nil
}

type oauthUserProfile struct {
	subject     string
	username    string
	displayName string
	email       string
}

func fetchOAuthUserProfile(ctx context.Context, p *db.OAuthProvider, userInfoURL, accessToken string) (oauthUserProfile, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, userInfoURL, nil)
	if err != nil {
		return oauthUserProfile{}, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")

	client := &http.Client{Timeout: 12 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return oauthUserProfile{}, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return oauthUserProfile{}, fmt.Errorf("http %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var claims map[string]any
	if err := json.Unmarshal(body, &claims); err != nil {
		return oauthUserProfile{}, err
	}

	strClaim := func(keys ...string) string {
		for _, k := range keys {
			if k == "" {
				continue
			}
			if v, ok := claims[k]; ok && v != nil {
				switch tv := v.(type) {
				case string:
					if strings.TrimSpace(tv) != "" {
						return strings.TrimSpace(tv)
					}
				case float64:
					return fmt.Sprintf("%.0f", tv)
				}
			}
		}
		return ""
	}

	prof := oauthUserProfile{
		subject:     strClaim("sub", "id", "user_id"),
		username:    strClaim(p.UsernameClaim, "preferred_username", "login", "username", "nickname"),
		displayName: strClaim("name", p.UsernameClaim, "preferred_username", "login"),
		email:       strings.ToLower(strClaim(p.EmailClaim, "email")),
	}

	// GitHub fallback: fetch primary verified email if /user omits private email
	if strings.EqualFold(p.Kind, "github") && prof.email == "" {
		emailsURL := "https://api.github.com/user/emails"
		if strings.HasPrefix(userInfoURL, "http://") || strings.HasPrefix(userInfoURL, "https://") {
			if u, err := url.Parse(userInfoURL); err == nil {
				emailsURL = fmt.Sprintf("%s://%s/user/emails", u.Scheme, u.Host)
			}
		}
		if ereq, err := http.NewRequestWithContext(ctx, http.MethodGet, emailsURL, nil); err == nil {
			ereq.Header.Set("Authorization", "Bearer "+accessToken)
			ereq.Header.Set("Accept", "application/json")
			if eresp, err := client.Do(ereq); err == nil {
				defer eresp.Body.Close()
				var emails []struct {
					Email    string `json:"email"`
					Primary  bool   `json:"primary"`
					Verified bool   `json:"verified"`
				}
				if json.NewDecoder(io.LimitReader(eresp.Body, 512<<10)).Decode(&emails) == nil {
					for _, e := range emails {
						if e.Primary && e.Verified && e.Email != "" {
							prof.email = strings.ToLower(strings.TrimSpace(e.Email))
							break
						}
					}
					if prof.email == "" {
						for _, e := range emails {
							if e.Verified && e.Email != "" {
								prof.email = strings.ToLower(strings.TrimSpace(e.Email))
								break
							}
						}
					}
				}
			}
		}
	}

	return prof, nil
}

func sanitizeOAuthUsername(username, email, fallback string) string {
	candidate := strings.TrimSpace(username)
	if candidate == "" && email != "" {
		candidate = strings.Split(email, "@")[0]
	}
	if candidate == "" {
		candidate = fallback
	}
	var b strings.Builder
	for _, r := range strings.ToLower(candidate) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		}
	}
	out := strings.Trim(b.String(), "_-")
	if len(out) < 2 {
		out = "user_" + randomHex(3)
	}
	if len(out) > 32 {
		out = out[:32]
	}
	return out
}

// Authenticated user OAuth identities
func (a *API) handleListOAuthIdentities(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := middleware.UserFromContext(ctx)
	providers, _ := a.store.ListEnabledOAuthProviders(ctx)
	identities, err := a.store.ListOAuthIdentitiesByUser(ctx, user.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	pubProviders := make([]map[string]string, 0, len(providers))
	for _, p := range providers {
		pubProviders = append(pubProviders, map[string]string{
			"id":   p.ID,
			"name": p.Name,
			"kind": p.Kind,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"providers":  pubProviders,
		"identities": identities,
	})
}

func (a *API) handleUnlinkOAuthIdentity(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := middleware.UserFromContext(ctx)
	if err := a.store.DeleteOAuthIdentityByUserAndProvider(ctx, user.ID, r.PathValue("provider_id")); err != nil {
		writeErr(w, http.StatusNotFound, "Linked account not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// Admin OAuth provider CRUD & OIDC discovery
var allowedOAuthKinds = map[string]bool{
	"github": true, "google": true, "oidc": true, "custom": true,
}

func (a *API) handleListOAuthProvidersAdmin(w http.ResponseWriter, r *http.Request) {
	list, err := a.store.ListOAuthProviders(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	for i := range list {
		list[i].ClientSecret = ""
	}
	writeJSON(w, http.StatusOK, list)
}

func (a *API) handleCreateOAuthProvider(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID              string   `json:"id"`
		Name            string   `json:"name"`
		Kind            string   `json:"kind"`
		Enabled         *bool    `json:"enabled"`
		ClientID        string   `json:"client_id"`
		ClientSecret    string   `json:"client_secret"`
		IssuerURL       string   `json:"issuer_url"`
		AuthURL         string   `json:"auth_url"`
		TokenURL        string   `json:"token_url"`
		UserInfoURL     string   `json:"userinfo_url"`
		RedirectURL     string   `json:"redirect_url"`
		Scopes          []string `json:"scopes"`
		UsernameClaim   string   `json:"username_claim"`
		EmailClaim      string   `json:"email_claim"`
		AllowSignup     *bool    `json:"allow_signup"`
		AutoLinkByEmail *bool    `json:"auto_link_by_email"`
		DefaultRole     string   `json:"default_role"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	name := strings.TrimSpace(body.Name)
	kind := strings.ToLower(strings.TrimSpace(body.Kind))
	if name == "" || !allowedOAuthKinds[kind] {
		writeErr(w, http.StatusBadRequest, "Valid name and kind (github/google/oidc/custom) required")
		return
	}
	enabled := true
	if body.Enabled != nil {
		enabled = *body.Enabled
	}
	allowSignup := true
	if body.AllowSignup != nil {
		allowSignup = *body.AllowSignup
	}
	autoLink := true
	if body.AutoLinkByEmail != nil {
		autoLink = *body.AutoLinkByEmail
	}
	p := &db.OAuthProvider{
		ID:              strings.TrimSpace(body.ID),
		Name:            name,
		Kind:            kind,
		Enabled:         enabled,
		ClientID:        strings.TrimSpace(body.ClientID),
		ClientSecret:    strings.TrimSpace(body.ClientSecret),
		IssuerURL:       strings.TrimSpace(body.IssuerURL),
		AuthURL:         strings.TrimSpace(body.AuthURL),
		TokenURL:        strings.TrimSpace(body.TokenURL),
		UserInfoURL:     strings.TrimSpace(body.UserInfoURL),
		RedirectURL:     strings.TrimSpace(body.RedirectURL),
		Scopes:          cleanSlice(body.Scopes),
		UsernameClaim:   strings.TrimSpace(body.UsernameClaim),
		EmailClaim:      strings.TrimSpace(body.EmailClaim),
		AllowSignup:     allowSignup,
		AutoLinkByEmail: autoLink,
		DefaultRole:     strings.TrimSpace(body.DefaultRole),
	}
	if err := a.store.CreateOAuthProvider(r.Context(), p); err != nil {
		if errors.Is(err, db.ErrConflict) {
			writeErr(w, http.StatusConflict, "OAuth provider ID already exists")
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	p.ClientSecret = ""
	writeJSON(w, http.StatusCreated, p)
}

func (a *API) handleUpdateOAuthProvider(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p, err := a.store.GetOAuthProvider(ctx, r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "OAuth provider not found")
		return
	}
	var body struct {
		Name            *string  `json:"name"`
		Kind            *string  `json:"kind"`
		Enabled         *bool    `json:"enabled"`
		ClientID        *string  `json:"client_id"`
		ClientSecret    *string  `json:"client_secret"`
		ClearSecret     bool     `json:"clear_secret"`
		IssuerURL       *string  `json:"issuer_url"`
		AuthURL         *string  `json:"auth_url"`
		TokenURL        *string  `json:"token_url"`
		UserInfoURL     *string  `json:"userinfo_url"`
		RedirectURL     *string  `json:"redirect_url"`
		Scopes          []string `json:"scopes"`
		UsernameClaim   *string  `json:"username_claim"`
		EmailClaim      *string  `json:"email_claim"`
		AllowSignup     *bool    `json:"allow_signup"`
		AutoLinkByEmail *bool    `json:"auto_link_by_email"`
		DefaultRole     *string  `json:"default_role"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	if body.Name != nil && strings.TrimSpace(*body.Name) != "" {
		p.Name = strings.TrimSpace(*body.Name)
	}
	if body.Kind != nil {
		k := strings.ToLower(strings.TrimSpace(*body.Kind))
		if !allowedOAuthKinds[k] {
			writeErr(w, http.StatusBadRequest, "Unsupported OAuth kind")
			return
		}
		p.Kind = k
	}
	if body.Enabled != nil {
		p.Enabled = *body.Enabled
	}
	if body.ClientID != nil {
		p.ClientID = strings.TrimSpace(*body.ClientID)
	}
	if body.ClearSecret {
		p.ClientSecret = ""
	} else if body.ClientSecret != nil && strings.TrimSpace(*body.ClientSecret) != "" {
		p.ClientSecret = strings.TrimSpace(*body.ClientSecret)
	}
	if body.IssuerURL != nil {
		p.IssuerURL = strings.TrimSpace(*body.IssuerURL)
	}
	if body.AuthURL != nil {
		p.AuthURL = strings.TrimSpace(*body.AuthURL)
	}
	if body.TokenURL != nil {
		p.TokenURL = strings.TrimSpace(*body.TokenURL)
	}
	if body.UserInfoURL != nil {
		p.UserInfoURL = strings.TrimSpace(*body.UserInfoURL)
	}
	if body.RedirectURL != nil {
		p.RedirectURL = strings.TrimSpace(*body.RedirectURL)
	}
	if body.Scopes != nil {
		p.Scopes = cleanSlice(body.Scopes)
	}
	if body.UsernameClaim != nil {
		p.UsernameClaim = strings.TrimSpace(*body.UsernameClaim)
	}
	if body.EmailClaim != nil {
		p.EmailClaim = strings.TrimSpace(*body.EmailClaim)
	}
	if body.AllowSignup != nil {
		p.AllowSignup = *body.AllowSignup
	}
	if body.AutoLinkByEmail != nil {
		p.AutoLinkByEmail = *body.AutoLinkByEmail
	}
	if body.DefaultRole != nil {
		p.DefaultRole = strings.TrimSpace(*body.DefaultRole)
	}
	if err := a.store.UpdateOAuthProvider(ctx, p); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	p.ClientSecret = ""
	writeJSON(w, http.StatusOK, p)
}

func (a *API) handleDeleteOAuthProvider(w http.ResponseWriter, r *http.Request) {
	if err := a.store.DeleteOAuthProvider(r.Context(), r.PathValue("id")); err != nil {
		writeErr(w, http.StatusNotFound, "OAuth provider not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *API) handleDiscoverOIDC(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IssuerURL string `json:"issuer_url"`
	}
	if err := readJSON(r, &body); err != nil || strings.TrimSpace(body.IssuerURL) == "" {
		writeErr(w, http.StatusBadRequest, "issuer_url is required")
		return
	}
	doc, err := a.oidcCache.fetch(r.Context(), body.IssuerURL)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

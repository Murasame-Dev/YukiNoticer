package admin

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/goregular"

	"yukinoticer/internal/config"
	"yukinoticer/internal/db"
	"yukinoticer/internal/middleware"
	"yukinoticer/internal/onebot"
	"yukinoticer/internal/renderer"
	"yukinoticer/internal/settings"
)

func newTestAdminAPI(t *testing.T) (*API, *db.Store, http.Handler, *http.Cookie) {
	t.Helper()
	tmp := t.TempDir()
	cfg := config.Default()
	cfg.Database.Driver = "sqlite"
	cfg.Database.DSN = filepath.Join(tmp, "test.db")
	cfg.Storage.DataDir = tmp
	cfg.Storage.UploadsDir = filepath.Join(tmp, "uploads")

	store, err := db.Open(cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.Seed(ctx, cfg); err != nil {
		t.Fatal(err)
	}

	auth := middleware.NewAuthenticator(store)
	corsMgr := middleware.NewCORSManager(cfg.CORS)
	cards := renderer.NewCardRenderer(filepath.Join(tmp, "fonts"))
	policies, err := settings.New(ctx, store)
	if err != nil {
		t.Fatal(err)
	}
	api := NewAPI(cfg, store, auth, corsMgr, nil, nil, nil, cards, nil, nil, policies)
	handler := api.Handler()

	// Setup root admin
	body := `{"username":"admin","email":"admin@example.com","password":"password123"}`
	req := httptest.NewRequest(http.MethodPost, "http://localhost:8080/api/auth/setup", strings.NewReader(body))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("setup failed: %d %s", rec.Code, rec.Body.String())
	}
	var sessCookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == middleware.SessionCookieName {
			sessCookie = c
		}
	}
	if sessCookie == nil {
		t.Fatal("expected session cookie after setup")
	}
	return api, store, handler, sessCookie
}

func TestBrandLogoUploadAndReset(t *testing.T) {
	_, _, handler, sessCookie := newTestAdminAPI(t)

	// Upload SVG logo
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "custom-logo.svg")
	_, _ = fw.Write([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"></svg>`))
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "http://localhost:8080/api/settings/brand/upload", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.AddCookie(sessCookie)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("brand upload failed: %d %s", rec.Code, rec.Body.String())
	}
	var res map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &res)
	if !strings.HasPrefix(res["logoUrl"], "/api/assets/brand/logo-") {
		t.Fatalf("unexpected logoUrl: %v", res)
	}

	// Serve uploaded asset
	getReq := httptest.NewRequest(http.MethodGet, "http://localhost:8080"+res["logoUrl"], nil)
	getRec := httptest.NewRecorder()
	handler.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("serve brand asset failed: %d", getRec.Code)
	}

	// Public site includes uploaded logoUrl
	pubReq := httptest.NewRequest(http.MethodGet, "http://localhost:8080/api/public/site", nil)
	pubRec := httptest.NewRecorder()
	handler.ServeHTTP(pubRec, pubReq)
	var pub map[string]any
	_ = json.Unmarshal(pubRec.Body.Bytes(), &pub)
	if pub["logoUrl"] != res["logoUrl"] {
		t.Fatalf("expected public logoUrl %q, got %v", res["logoUrl"], pub["logoUrl"])
	}

	// Reset brand logo
	rstReq := httptest.NewRequest(http.MethodPost, "http://localhost:8080/api/settings/brand/reset", nil)
	rstReq.AddCookie(sessCookie)
	rstRec := httptest.NewRecorder()
	handler.ServeHTTP(rstRec, rstReq)
	if rstRec.Code != http.StatusOK {
		t.Fatalf("brand reset failed: %d %s", rstRec.Code, rstRec.Body.String())
	}
}

func TestPasskeySettingsAndUnknownCredential404(t *testing.T) {
	_, _, handler, sessCookie := newTestAdminAPI(t)

	// Get default passkey settings
	req := httptest.NewRequest(http.MethodGet, "http://localhost:8080/api/settings/auth/passkey", nil)
	req.AddCookie(sessCookie)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("get passkey settings failed: %d", rec.Code)
	}

	// Update passkey settings
	upd := `{"enabled":true,"rp_display_name":"Yuki Test","rp_id":"localhost","rp_origins":["http://localhost:8080"],"user_verification":"preferred"}`
	req2 := httptest.NewRequest(http.MethodPut, "http://localhost:8080/api/settings/auth/passkey", strings.NewReader(upd))
	req2.AddCookie(sessCookie)
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("update passkey settings failed: %d %s", rec2.Code, rec2.Body.String())
	}

	// Begin discoverable login
	optReq := httptest.NewRequest(http.MethodPost, "http://localhost:8080/api/auth/passkey/login/options", nil)
	optRec := httptest.NewRecorder()
	handler.ServeHTTP(optRec, optReq)
	if optRec.Code != http.StatusOK {
		t.Fatalf("login options failed: %d %s", optRec.Code, optRec.Body.String())
	}
	var optResp struct {
		CeremonyID string `json:"ceremony_id"`
		PublicKey  struct {
			Challenge string `json:"challenge"`
			RPID      string `json:"rpId"`
		} `json:"publicKey"`
	}
	if err := json.Unmarshal(optRec.Body.Bytes(), &optResp); err != nil {
		t.Fatal(err)
	}
	if optResp.CeremonyID == "" || optResp.PublicKey.RPID != "localhost" || optResp.PublicKey.Challenge == "" {
		t.Fatalf("unexpected login options: %s", optRec.Body.String())
	}

	// Verify with unknown credential ID must return HTTP 404 (for Signal API signalUnknownCredential)
	clientData, _ := json.Marshal(map[string]string{
		"type":      "webauthn.get",
		"challenge": optResp.PublicKey.Challenge,
		"origin":    "http://localhost:8080",
	})
	fakeID := base64.RawURLEncoding.EncodeToString([]byte("unknown-cred-123"))
	assertion, _ := json.Marshal(map[string]any{
		"id":    fakeID,
		"rawId": fakeID,
		"type":  "public-key",
		"response": map[string]string{
			"clientDataJSON":    base64.RawURLEncoding.EncodeToString(clientData),
			"authenticatorData": base64.RawURLEncoding.EncodeToString(make([]byte, 37)),
			"signature":         base64.RawURLEncoding.EncodeToString([]byte("sig")),
		},
	})
	verReq := httptest.NewRequest(http.MethodPost, "http://localhost:8080/api/auth/passkey/login/verify", bytes.NewReader(assertion))
	verReq.Header.Set("X-WebAuthn-Ceremony", optResp.CeremonyID)
	verRec := httptest.NewRecorder()
	handler.ServeHTTP(verRec, verReq)
	if verRec.Code != http.StatusNotFound {
		t.Fatalf("expected HTTP 404 on unknown credential, got %d: %s", verRec.Code, verRec.Body.String())
	}
}

func TestOAuthOIDCEndToEndPKCEAndLinking(t *testing.T) {
	var mockURL string
	var capturedChallenge string
	var userSubject = "sub-1001"
	var userEmail = "alice@example.com"
	var userName = "alice"

	mockIdP := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(map[string]string{
				"issuer":                 mockURL,
				"authorization_endpoint": mockURL + "/authorize",
				"token_endpoint":         mockURL + "/token",
				"userinfo_endpoint":      mockURL + "/userinfo",
			})
		case "/token":
			_ = r.ParseForm()
			verifier := r.FormValue("code_verifier")
			sum := sha256.Sum256([]byte(verifier))
			gotChallenge := base64.RawURLEncoding.EncodeToString(sum[:])
			if capturedChallenge == "" || gotChallenge != capturedChallenge {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"pkce mismatch"}`))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "tok-xyz"})
		case "/userinfo":
			if r.Header.Get("Authorization") != "Bearer tok-xyz" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"sub":                userSubject,
				"preferred_username": userName,
				"name":               "Alice OIDC",
				"email":              userEmail,
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockIdP.Close()
	mockURL = mockIdP.URL

	_, store, handler, sessCookie := newTestAdminAPI(t)

	// 1. Test OIDC discovery endpoint
	discReq := httptest.NewRequest(http.MethodPost, "http://localhost:8080/api/settings/auth/oauth/discover",
		strings.NewReader(`{"issuer_url":"`+mockURL+`"}`))
	discReq.AddCookie(sessCookie)
	discRec := httptest.NewRecorder()
	handler.ServeHTTP(discRec, discReq)
	if discRec.Code != http.StatusOK {
		t.Fatalf("oidc discovery failed: %d %s", discRec.Code, discRec.Body.String())
	}

	// 2. Create OIDC provider
	createBody := `{"id":"mock-oidc","name":"Mock SSO","kind":"oidc","enabled":true,"client_id":"cid-1","client_secret":"sec-1","issuer_url":"` + mockURL + `","allow_signup":true,"auto_link_by_email":true}`
	cReq := httptest.NewRequest(http.MethodPost, "http://localhost:8080/api/settings/auth/oauth", strings.NewReader(createBody))
	cReq.AddCookie(sessCookie)
	cRec := httptest.NewRecorder()
	handler.ServeHTTP(cRec, cReq)
	if cRec.Code != http.StatusCreated {
		t.Fatalf("create oauth provider failed: %d %s", cRec.Code, cRec.Body.String())
	}

	// 3. Verify bootstrap exposes provider
	bootReq := httptest.NewRequest(http.MethodGet, "http://localhost:8080/api/auth/bootstrap", nil)
	bootRec := httptest.NewRecorder()
	handler.ServeHTTP(bootRec, bootReq)
	if !strings.Contains(bootRec.Body.String(), `"mock-oidc"`) {
		t.Fatalf("expected mock-oidc in bootstrap, got %s", bootRec.Body.String())
	}

	// 4. Start OAuth login -> check PKCE & state cookie
	startReq := httptest.NewRequest(http.MethodGet, "http://localhost:8080/api/auth/oauth/mock-oidc/start", nil)
	startRec := httptest.NewRecorder()
	handler.ServeHTTP(startRec, startReq)
	if startRec.Code != http.StatusFound {
		t.Fatalf("oauth start expected 302, got %d", startRec.Code)
	}
	loc, _ := url.Parse(startRec.Header().Get("Location"))
	capturedChallenge = loc.Query().Get("code_challenge")
	state := loc.Query().Get("state")
	if capturedChallenge == "" || loc.Query().Get("code_challenge_method") != "S256" || state == "" {
		t.Fatalf("missing PKCE/state in redirect: %s", loc.String())
	}
	var stateCookie *http.Cookie
	for _, c := range startRec.Result().Cookies() {
		if c.Name == oauthStateCookieName {
			stateCookie = c
		}
	}
	if stateCookie == nil {
		t.Fatal("expected oauth state cookie")
	}

	// 5. Callback creates user & issues session cookie
	cbReq := httptest.NewRequest(http.MethodGet, "http://localhost:8080/api/auth/oauth/mock-oidc/callback?code=code-1&state="+url.QueryEscape(state), nil)
	cbReq.AddCookie(stateCookie)
	cbRec := httptest.NewRecorder()
	handler.ServeHTTP(cbRec, cbReq)
	if cbRec.Code != http.StatusFound || cbRec.Header().Get("Location") != "/" {
		t.Fatalf("oauth callback failed: %d -> %s", cbRec.Code, cbRec.Header().Get("Location"))
	}
	alice, err := store.GetUserByUsername(context.Background(), "alice")
	if err != nil || alice.Email == nil || *alice.Email != "alice@example.com" {
		t.Fatalf("expected auto-created alice user, got %+v (err=%v)", alice, err)
	}

	// 6. Test auto_link_by_email links to existing admin user
	userSubject = "sub-admin"
	userEmail = "admin@example.com"
	userName = "admin_sso"
	s2 := httptest.NewRequest(http.MethodGet, "http://localhost:8080/api/auth/oauth/mock-oidc/start", nil)
	r2 := httptest.NewRecorder()
	handler.ServeHTTP(r2, s2)
	loc2, _ := url.Parse(r2.Header().Get("Location"))
	capturedChallenge = loc2.Query().Get("code_challenge")
	st2 := loc2.Query().Get("state")
	var sc2 *http.Cookie
	for _, c := range r2.Result().Cookies() {
		if c.Name == oauthStateCookieName {
			sc2 = c
		}
	}
	cb2 := httptest.NewRequest(http.MethodGet, "http://localhost:8080/api/auth/oauth/mock-oidc/callback?code=code-2&state="+url.QueryEscape(st2), nil)
	cb2.AddCookie(sc2)
	rc2 := httptest.NewRecorder()
	handler.ServeHTTP(rc2, cb2)
	if rc2.Code != http.StatusFound || rc2.Header().Get("Location") != "/" {
		t.Fatalf("auto_link callback failed: %d -> %s", rc2.Code, rc2.Header().Get("Location"))
	}
	idents, err := store.ListOAuthIdentitiesByUser(context.Background(), "root-admin")
	if err != nil || len(idents) != 1 || idents[0].Subject != "sub-admin" {
		t.Fatalf("expected admin identity linked, got %+v (err=%v)", idents, err)
	}

	// 7. Unlink identity
	delReq := httptest.NewRequest(http.MethodDelete, "http://localhost:8080/api/auth/oauth/identities/mock-oidc", nil)
	delReq.AddCookie(sessCookie)
	delRec := httptest.NewRecorder()
	handler.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("unlink failed: %d %s", delRec.Code, delRec.Body.String())
	}
}

func TestFontUploadPreviewAndDelete(t *testing.T) {
	_, _, handler, sessCookie := newTestAdminAPI(t)

	// Reject invalid non-font payload
	var badBuf bytes.Buffer
	badMW := multipart.NewWriter(&badBuf)
	bfw, _ := badMW.CreateFormFile("file", "fake.ttf")
	_, _ = bfw.Write([]byte("not a real font"))
	_ = badMW.Close()

	badReq := httptest.NewRequest(http.MethodPost, "http://localhost:8080/api/system/fonts/upload", &badBuf)
	badReq.Header.Set("Content-Type", badMW.FormDataContentType())
	badReq.AddCookie(sessCookie)
	badRec := httptest.NewRecorder()
	handler.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid font, got %d: %s", badRec.Code, badRec.Body.String())
	}

	// Upload valid TTF font (Go Regular)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "Go-Regular.ttf")
	_, _ = fw.Write(goregular.TTF)
	_ = mw.Close()

	upReq := httptest.NewRequest(http.MethodPost, "http://localhost:8080/api/system/fonts/upload", &buf)
	upReq.Header.Set("Content-Type", mw.FormDataContentType())
	upReq.AddCookie(sessCookie)
	upRec := httptest.NewRecorder()
	handler.ServeHTTP(upRec, upReq)
	if upRec.Code != http.StatusCreated {
		t.Fatalf("font upload failed: %d %s", upRec.Code, upRec.Body.String())
	}

	// List font files
	listReq := httptest.NewRequest(http.MethodGet, "http://localhost:8080/api/system/fonts/files", nil)
	listReq.AddCookie(sessCookie)
	listRec := httptest.NewRecorder()
	handler.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK || !strings.Contains(listRec.Body.String(), "Go-Regular.ttf") {
		t.Fatalf("expected Go-Regular.ttf in list, got %d %s", listRec.Code, listRec.Body.String())
	}

	// Preview card PNG
	prevReq := httptest.NewRequest(http.MethodPost, "http://localhost:8080/api/system/fonts/preview",
		strings.NewReader(`{"style":"mac-light","font_en":"Go-Regular.ttf","text":"Hello YukiNoticer"}`))
	prevReq.AddCookie(sessCookie)
	prevRec := httptest.NewRecorder()
	handler.ServeHTTP(prevRec, prevReq)
	if prevRec.Code != http.StatusOK || prevRec.Header().Get("Content-Type") != "image/png" || !bytes.HasPrefix(prevRec.Body.Bytes(), []byte("\x89PNG")) {
		t.Fatalf("expected valid PNG preview, got status=%d ct=%s len=%d", prevRec.Code, prevRec.Header().Get("Content-Type"), prevRec.Body.Len())
	}

	// Delete font
	delReq := httptest.NewRequest(http.MethodDelete, "http://localhost:8080/api/system/fonts/Go-Regular.ttf", nil)
	delReq.AddCookie(sessCookie)
	delRec := httptest.NewRecorder()
	handler.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("font delete failed: %d %s", delRec.Code, delRec.Body.String())
	}

	// Verify list is empty
	list2 := httptest.NewRequest(http.MethodGet, "http://localhost:8080/api/system/fonts", nil)
	list2.AddCookie(sessCookie)
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, list2)
	if strings.Contains(rec2.Body.String(), "Go-Regular.ttf") {
		t.Fatalf("expected Go-Regular.ttf removed, got %s", rec2.Body.String())
	}
}

func TestPasskeyIPAddressHandling(t *testing.T) {
	_, _, handler, sessCookie := newTestAdminAPI(t)

	// 1. Direct IP access without Origin returns HTTP 400 with localhost hint
	reqIP := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/api/auth/passkey/login/options", nil)
	recIP := httptest.NewRecorder()
	handler.ServeHTTP(recIP, reqIP)
	if recIP.Code != http.StatusBadRequest || !strings.Contains(recIP.Body.String(), "http://localhost:8080") {
		t.Fatalf("expected 400 with localhost hint, got %d: %s", recIP.Code, recIP.Body.String())
	}

	// 2. Proxied IP host with Origin: http://localhost:5173 succeeds using rpId=localhost
	reqOrigin := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/api/auth/passkey/login/options", nil)
	reqOrigin.Header.Set("Origin", "http://localhost:5173")
	recOrigin := httptest.NewRecorder()
	handler.ServeHTTP(recOrigin, reqOrigin)
	if recOrigin.Code != http.StatusOK || !strings.Contains(recOrigin.Body.String(), `"rpId":"localhost"`) {
		t.Fatalf("expected 200 with rpId=localhost, got %d: %s", recOrigin.Code, recOrigin.Body.String())
	}

	// 3. Reject explicit IP rp_id in admin settings
	reqSet := httptest.NewRequest(http.MethodPut, "http://localhost:8080/api/settings/auth/passkey",
		strings.NewReader(`{"enabled":true,"rp_display_name":"YukiNoticer","rp_id":"127.0.0.1","user_verification":"preferred"}`))
	reqSet.AddCookie(sessCookie)
	recSet := httptest.NewRecorder()
	handler.ServeHTTP(recSet, reqSet)
	if recSet.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 rejecting IP rp_id, got %d: %s", recSet.Code, recSet.Body.String())
	}
}

func TestMemberUpdateAndPermissions(t *testing.T) {
	_, _, handler, sessCookie := newTestAdminAPI(t)

	// 1. Create member alice as user
	createReq := httptest.NewRequest(http.MethodPost, "http://localhost:8080/api/members",
		strings.NewReader(`{"username":"alice","displayName":"Alice","email":"alice@example.com","password":"password123","role":"user","department":"QA"}`))
	createReq.AddCookie(sessCookie)
	createRec := httptest.NewRecorder()
	handler.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create member failed: %d %s", createRec.Code, createRec.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil || created.ID == "" {
		t.Fatalf("decode created member failed: %v %s", err, createRec.Body.String())
	}

	// 2. Reject short password on update
	shortPwdReq := httptest.NewRequest(http.MethodPatch, "http://localhost:8080/api/members/"+created.ID,
		strings.NewReader(`{"password":"123"}`))
	shortPwdReq.AddCookie(sessCookie)
	shortPwdRec := httptest.NewRecorder()
	handler.ServeHTTP(shortPwdRec, shortPwdReq)
	if shortPwdRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for short password, got %d: %s", shortPwdRec.Code, shortPwdRec.Body.String())
	}

	// 3. Update role, displayName, department, clear email, and reset password
	updReq := httptest.NewRequest(http.MethodPatch, "http://localhost:8080/api/members/"+created.ID,
		strings.NewReader(`{"displayName":"Alice Ops","email":"","role":"admin","department":"SRE","password":"newpass123"}`))
	updReq.AddCookie(sessCookie)
	updRec := httptest.NewRecorder()
	handler.ServeHTTP(updRec, updReq)
	if updRec.Code != http.StatusOK {
		t.Fatalf("update member failed: %d %s", updRec.Code, updRec.Body.String())
	}
	var updated struct {
		DisplayName string  `json:"displayName"`
		Email       *string `json:"email"`
		Role        string  `json:"role"`
		Department  string  `json:"department"`
	}
	if err := json.Unmarshal(updRec.Body.Bytes(), &updated); err != nil {
		t.Fatalf("decode updated member failed: %v", err)
	}
	if updated.DisplayName != "Alice Ops" || updated.Email != nil || updated.Role != "admin" || updated.Department != "SRE" {
		t.Fatalf("unexpected updated member: %+v", updated)
	}

	// 4. Verify alice can log in with the new password
	loginReq := httptest.NewRequest(http.MethodPost, "http://localhost:8080/api/auth/login",
		strings.NewReader(`{"username":"alice","password":"newpass123"}`))
	loginRec := httptest.NewRecorder()
	handler.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("alice login with reset password failed: %d %s", loginRec.Code, loginRec.Body.String())
	}
	var aliceCookie *http.Cookie
	for _, c := range loginRec.Result().Cookies() {
		if c.Value != "" {
			aliceCookie = c
			break
		}
	}
	if aliceCookie == nil {
		t.Fatalf("expected session cookie for alice")
	}

	// 5. Verify admin alice cannot modify root-admin
	rootUpdReq := httptest.NewRequest(http.MethodPatch, "http://localhost:8080/api/members/root-admin",
		strings.NewReader(`{"displayName":"Hacked"}`))
	rootUpdReq.AddCookie(aliceCookie)
	rootUpdRec := httptest.NewRecorder()
	handler.ServeHTTP(rootUpdRec, rootUpdReq)
	if rootUpdRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when non-root edits root, got %d: %s", rootUpdRec.Code, rootUpdRec.Body.String())
	}
}

func TestMemberRoleHasNoAdminAccessUntilPromoted(t *testing.T) {
	api, store, handler, rootCookie := newTestAdminAPI(t)
	api.onebot = onebot.NewManager(store, nil, 0)

	// 1. Create member bob with role=user
	createReq := httptest.NewRequest(http.MethodPost, "http://localhost:8080/api/members",
		strings.NewReader(`{"username":"bob","displayName":"Bob","password":"password123","role":"user"}`))
	createReq.AddCookie(rootCookie)
	createRec := httptest.NewRecorder()
	handler.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create bob failed: %d %s", createRec.Code, createRec.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil || created.ID == "" {
		t.Fatalf("decode bob failed: %v %s", err, createRec.Body.String())
	}

	// 2. Log in as bob
	loginReq := httptest.NewRequest(http.MethodPost, "http://localhost:8080/api/auth/login",
		strings.NewReader(`{"username":"bob","password":"password123"}`))
	loginRec := httptest.NewRecorder()
	handler.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("bob login failed: %d %s", loginRec.Code, loginRec.Body.String())
	}
	var bobCookie *http.Cookie
	for _, c := range loginRec.Result().Cookies() {
		if c.Value != "" {
			bobCookie = c
			break
		}
	}
	if bobCookie == nil {
		t.Fatalf("expected session cookie for bob")
	}

	// 3. Self-account endpoints remain allowed (200)
	for _, path := range []string{
		"/api/auth/me",
		"/api/auth/passkey/credentials",
		"/api/auth/oauth/identities",
	} {
		req := httptest.NewRequest(http.MethodGet, "http://localhost:8080"+path, nil)
		req.AddCookie(bobCookie)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 on self endpoint %s, got %d: %s", path, rec.Code, rec.Body.String())
		}
	}

	// 4. All management endpoints must return 403 for user role
	forbiddenCases := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/api/stats", ""},
		{http.MethodGet, "/api/workspaces", ""},
		{http.MethodPost, "/api/workspaces", `{"name":"x"}`},
		{http.MethodGet, "/api/routes", ""},
		{http.MethodPost, "/api/routes", `{"code":"x","path":"x"}`},
		{http.MethodGet, "/api/templates", ""},
		{http.MethodGet, "/api/mapwords", ""},
		{http.MethodGet, "/api/blackwords", ""},
		{http.MethodGet, "/api/logs", ""},
		{http.MethodGet, "/api/jobs", ""},
		{http.MethodGet, "/api/channels", ""},
		{http.MethodGet, "/api/onebot/connections", ""},
		{http.MethodPost, "/api/onebot/connections", `{"name":"x","mode":"ws_server"}`},
		{http.MethodGet, "/api/system/fonts", ""},
		{http.MethodGet, "/api/members", ""},
		{http.MethodGet, "/api/settings/system", ""},
	}
	for _, tc := range forbiddenCases {
		var bodyReader *strings.Reader
		if tc.body != "" {
			bodyReader = strings.NewReader(tc.body)
		} else {
			bodyReader = strings.NewReader("")
		}
		req := httptest.NewRequest(tc.method, "http://localhost:8080"+tc.path, bodyReader)
		req.AddCookie(bobCookie)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for user on %s %s, got %d: %s", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}

	// 5. Promote bob to admin
	promReq := httptest.NewRequest(http.MethodPatch, "http://localhost:8080/api/members/"+created.ID,
		strings.NewReader(`{"role":"admin"}`))
	promReq.AddCookie(rootCookie)
	promRec := httptest.NewRecorder()
	handler.ServeHTTP(promRec, promReq)
	if promRec.Code != http.StatusOK {
		t.Fatalf("promote bob failed: %d %s", promRec.Code, promRec.Body.String())
	}

	// 6. Now bob can access management endpoints (200)
	for _, path := range []string{
		"/api/workspaces",
		"/api/routes",
		"/api/channels",
		"/api/onebot/connections",
		"/api/logs",
		"/api/members",
	} {
		req := httptest.NewRequest(http.MethodGet, "http://localhost:8080"+path, nil)
		req.AddCookie(bobCookie)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 after promotion on %s, got %d: %s", path, rec.Code, rec.Body.String())
		}
	}
}

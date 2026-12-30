package admin

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"yukinoticer/internal/db"
	"yukinoticer/internal/middleware"
	"yukinoticer/internal/webhook"
)

const sessionTTL = 24 * time.Hour

func (a *API) handleBootstrap(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	count, err := a.store.CountUsers(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	allowReg := a.store.GetSystemBool(ctx, "site_allow_registration", false)
	pkCfg := a.loadPasskeyConfig(ctx)
	providers, _ := a.store.ListEnabledOAuthProviders(ctx)
	pubProviders := make([]map[string]string, 0, len(providers))
	for _, p := range providers {
		pubProviders = append(pubProviders, map[string]string{
			"id":   p.ID,
			"name": p.Name,
			"kind": p.Kind,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"initialized":       count > 0,
		"allowRegistration": allowReg,
		"passkeyEnabled":    pkCfg.Enabled,
		"oauthProviders":    pubProviders,
	})
}

func (a *API) handleSetup(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	count, err := a.store.CountUsers(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if count > 0 {
		writeErr(w, http.StatusConflict, "System already initialized")
		return
	}

	var body struct {
		Username string  `json:"username"`
		Email    *string `json:"email"`
		Password string  `json:"password"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	username := strings.TrimSpace(body.Username)
	if len(username) < 2 {
		writeErr(w, http.StatusBadRequest, "Username must be at least 2 characters")
		return
	}
	if len(body.Password) < 6 {
		writeErr(w, http.StatusBadRequest, "Password must be at least 6 characters")
		return
	}
	hash, err := db.HashPassword(body.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	user := &db.User{
		ID:           "root-admin",
		Username:     username,
		DisplayName:  username,
		Email:        body.Email,
		PasswordHash: hash,
		Role:         "root",
		Status:       "active",
		Department:   "平台运维",
	}
	if err := a.store.CreateUser(ctx, user); err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	_ = db.SyncLegacyRootPassword(ctx, a.store, body.Password)

	nginxMode := a.store.GetSystemBool(ctx, "nginx_mode", false)
	sess, err := a.store.CreateSession(ctx, user.ID, webhook.ExtractClientIP(r, nginxMode), r.UserAgent(), sessionTTL)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	middleware.SetSessionCookie(w, sess.ID, sess.ExpiresAt, isRequestSecure(r))
	writeJSON(w, http.StatusOK, map[string]any{"user": userToDTO(user)})
}

func (a *API) handleLogin(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	nginxMode := a.store.GetSystemBool(ctx, "nginx_mode", false)
	ip := webhook.ExtractClientIP(r, nginxMode)
	if !a.auth.AllowLogin(ip) {
		writeErr(w, http.StatusTooManyRequests, "Too many login attempts")
		return
	}

	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	username := strings.TrimSpace(body.Username)
	if username == "" {
		username = "admin"
	}

	user, err := a.store.GetUserByUsername(ctx, username)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "Invalid username or password")
		return
	}
	if user.Status != "active" {
		writeErr(w, http.StatusForbidden, "Account is disabled")
		return
	}
	if !db.VerifyPassword(user.PasswordHash, body.Password) {
		writeErr(w, http.StatusUnauthorized, "Invalid username or password")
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

func (a *API) handleRegister(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if !a.store.GetSystemBool(ctx, "site_allow_registration", false) {
		writeErr(w, http.StatusForbidden, "Registration is disabled")
		return
	}
	var body struct {
		Username string  `json:"username"`
		Email    *string `json:"email"`
		Password string  `json:"password"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	username := strings.TrimSpace(body.Username)
	if len(username) < 2 {
		writeErr(w, http.StatusBadRequest, "Username must be at least 2 characters")
		return
	}
	if len(body.Password) < 6 {
		writeErr(w, http.StatusBadRequest, "Password must be at least 6 characters")
		return
	}
	hash, err := db.HashPassword(body.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	user := &db.User{
		Username:     username,
		DisplayName:  username,
		Email:        body.Email,
		PasswordHash: hash,
		Role:         "user",
		Status:       "active",
		Department:   "默认团队",
	}
	if err := a.store.CreateUser(ctx, user); err != nil {
		if errors.Is(err, db.ErrConflict) {
			writeErr(w, http.StatusConflict, "Username already exists")
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	nginxMode := a.store.GetSystemBool(ctx, "nginx_mode", false)
	sess, err := a.store.CreateSession(ctx, user.ID, webhook.ExtractClientIP(r, nginxMode), r.UserAgent(), sessionTTL)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	middleware.SetSessionCookie(w, sess.ID, sess.ExpiresAt, isRequestSecure(r))
	writeJSON(w, http.StatusOK, map[string]any{"user": userToDTO(user)})
}

func (a *API) handleLogout(w http.ResponseWriter, r *http.Request) {
	if tok := middleware.ExtractToken(r); tok != "" {
		_ = a.store.DeleteSession(r.Context(), tok)
	}
	middleware.ClearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *API) handleMe(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": userToDTO(user)})
}

func (a *API) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := middleware.UserFromContext(ctx)
	var body struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	if len(body.NewPassword) < 6 {
		writeErr(w, http.StatusBadRequest, "New password must be at least 6 characters")
		return
	}
	if !db.VerifyPassword(user.PasswordHash, body.CurrentPassword) {
		writeErr(w, http.StatusForbidden, "Current password is incorrect")
		return
	}
	hash, err := db.HashPassword(body.NewPassword)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := a.store.UpdateUserPassword(ctx, user.ID, hash); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if user.Role == "root" {
		_ = db.SyncLegacyRootPassword(ctx, a.store, body.NewPassword)
	}
	// Invalidate all old sessions and issue a fresh one
	_ = a.store.DeleteUserSessions(ctx, user.ID)
	nginxMode := a.store.GetSystemBool(ctx, "nginx_mode", false)
	sess, err := a.store.CreateSession(ctx, user.ID, webhook.ExtractClientIP(r, nginxMode), r.UserAgent(), sessionTTL)
	if err == nil {
		middleware.SetSessionCookie(w, sess.ID, sess.ExpiresAt, isRequestSecure(r))
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *API) handleListMembers(w http.ResponseWriter, r *http.Request) {
	users, err := a.store.ListUsers(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]map[string]any, 0, len(users))
	for i := range users {
		out = append(out, userToDTO(&users[i]))
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *API) handleCreateMember(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username    string  `json:"username"`
		DisplayName string  `json:"displayName"`
		Email       *string `json:"email"`
		Password    string  `json:"password"`
		Role        string  `json:"role"`
		Department  string  `json:"department"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	if len(strings.TrimSpace(body.Username)) < 2 || len(body.Password) < 6 {
		writeErr(w, http.StatusBadRequest, "Username (>=2 chars) and password (>=6 chars) required")
		return
	}
	role := body.Role
	if role != "admin" && role != "user" {
		role = "user"
	}
	hash, err := db.HashPassword(body.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	u := &db.User{
		Username:     strings.TrimSpace(body.Username),
		DisplayName:  strings.TrimSpace(body.DisplayName),
		Email:        body.Email,
		PasswordHash: hash,
		Role:         role,
		Status:       "active",
		Department:   strings.TrimSpace(body.Department),
	}
	if err := a.store.CreateUser(r.Context(), u); err != nil {
		if errors.Is(err, db.ErrConflict) {
			writeErr(w, http.StatusConflict, "Username already exists")
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, userToDTO(u))
}

func (a *API) handleUpdateMember(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor := middleware.UserFromContext(ctx)
	id := r.PathValue("id")
	u, err := a.store.GetUserByID(ctx, id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "Member not found")
		return
	}
	if u.Role == "root" && (actor == nil || actor.Role != "root") {
		writeErr(w, http.StatusForbidden, "Only root can modify root account")
		return
	}
	var body struct {
		DisplayName *string `json:"displayName"`
		Email       *string `json:"email"`
		Role        *string `json:"role"`
		Status      *string `json:"status"`
		Department  *string `json:"department"`
		Password    *string `json:"password"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	if actor != nil && actor.ID == u.ID {
		if body.Status != nil && *body.Status == "disabled" {
			writeErr(w, http.StatusBadRequest, "Cannot disable your own account")
			return
		}
		if body.Role != nil && *body.Role != u.Role {
			writeErr(w, http.StatusBadRequest, "Cannot change your own role")
			return
		}
	}
	if body.DisplayName != nil {
		dn := strings.TrimSpace(*body.DisplayName)
		if dn == "" {
			dn = u.Username
		}
		u.DisplayName = dn
	}
	if body.Email != nil {
		em := strings.TrimSpace(*body.Email)
		if em == "" {
			u.Email = nil
		} else {
			u.Email = &em
		}
	}
	if body.Role != nil && u.Role != "root" {
		if *body.Role != "admin" && *body.Role != "user" {
			writeErr(w, http.StatusBadRequest, "Role must be admin or user")
			return
		}
		u.Role = *body.Role
	}
	if body.Status != nil && u.Role != "root" {
		if *body.Status != "active" && *body.Status != "disabled" {
			writeErr(w, http.StatusBadRequest, "Status must be active or disabled")
			return
		}
		u.Status = *body.Status
	}
	if body.Department != nil {
		u.Department = strings.TrimSpace(*body.Department)
	}
	if body.Password != nil && *body.Password != "" && len(*body.Password) < 6 {
		writeErr(w, http.StatusBadRequest, "Password must be at least 6 characters")
		return
	}
	if err := a.store.UpdateUser(ctx, u); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if body.Password != nil && *body.Password != "" {
		h, err := db.HashPassword(*body.Password)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		if err := a.store.UpdateUserPassword(ctx, u.ID, h); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		if u.Role == "root" {
			_ = db.SyncLegacyRootPassword(ctx, a.store, *body.Password)
		}
	}
	if u.Status == "disabled" {
		_ = a.store.DeleteUserSessions(ctx, u.ID)
	}
	writeJSON(w, http.StatusOK, userToDTO(u))
}

func (a *API) handleDeleteMember(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	u, err := a.store.GetUserByID(ctx, id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "Member not found")
		return
	}
	if u.Role == "root" {
		writeErr(w, http.StatusForbidden, "Cannot delete root admin")
		return
	}
	if err := a.store.DeleteUser(ctx, id); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

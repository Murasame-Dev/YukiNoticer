package middleware

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"yukinoticer/internal/db"
)

const SessionCookieName = "yn_session"

type contextKey string

const (
	userContextKey    contextKey = "yn_user"
	sessionContextKey contextKey = "yn_session"
)

type Authenticator struct {
	store *db.Store

	mu            sync.Mutex
	loginAttempts map[string][]time.Time
}

func NewAuthenticator(store *db.Store) *Authenticator {
	return &Authenticator{
		store:         store,
		loginAttempts: make(map[string][]time.Time),
	}
}

func ExtractToken(r *http.Request) string {
	if c, err := r.Cookie(SessionCookieName); err == nil && strings.TrimSpace(c.Value) != "" {
		return strings.TrimSpace(c.Value)
	}
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	return ""
}

func (a *Authenticator) ResolveUser(r *http.Request) (*db.User, *db.Session, error) {
	token := ExtractToken(r)
	if token == "" {
		return nil, nil, db.ErrNotFound
	}
	sess, err := a.store.GetSession(r.Context(), token)
	if err != nil {
		return nil, nil, err
	}
	if time.Now().UTC().After(sess.ExpiresAt) {
		_ = a.store.DeleteSession(r.Context(), token)
		return nil, nil, db.ErrNotFound
	}
	user, err := a.store.GetUserByID(r.Context(), sess.UserID)
	if err != nil {
		return nil, nil, err
	}
	if user.Status != "active" {
		return nil, nil, db.ErrNotFound
	}
	return user, sess, nil
}

func (a *Authenticator) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, sess, err := a.ResolveUser(r)
		if err != nil {
			writeJSONError(w, http.StatusUnauthorized, "Unauthorized")
			return
		}
		go a.store.TouchUserActive(context.Background(), user.ID)
		ctx := context.WithValue(r.Context(), userContextKey, user)
		ctx = context.WithValue(ctx, sessionContextKey, sess)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (a *Authenticator) RequireAdmin(next http.Handler) http.Handler {
	return a.RequireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user := UserFromContext(r.Context())
		if user == nil || (user.Role != "root" && user.Role != "admin") {
			writeJSONError(w, http.StatusForbidden, "Admin permission required")
			return
		}
		next.ServeHTTP(w, r)
	}))
}

func UserFromContext(ctx context.Context) *db.User {
	if u, ok := ctx.Value(userContextKey).(*db.User); ok {
		return u
	}
	return nil
}

func SessionFromContext(ctx context.Context) *db.Session {
	if s, ok := ctx.Value(sessionContextKey).(*db.Session); ok {
		return s
	}
	return nil
}

// AllowLogin enforces brute-force protection: max 10 attempts per 5 minutes per IP.
func (a *Authenticator) AllowLogin(ip string) bool {
	const maxAttempts = 10
	const window = 5 * time.Minute

	now := time.Now()
	cutoff := now.Add(-window)

	a.mu.Lock()
	defer a.mu.Unlock()

	records := a.loginAttempts[ip]
	kept := records[:0]
	for _, ts := range records {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= maxAttempts {
		a.loginAttempts[ip] = kept
		return false
	}
	kept = append(kept, now)
	a.loginAttempts[ip] = kept
	return true
}

func SetSessionCookie(w http.ResponseWriter, token string, expiresAt time.Time, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		Expires:  expiresAt,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   secure,
	})
}

func ClearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(`{"detail":"` + strings.ReplaceAll(msg, `"`, `\"`) + `"}`))
}

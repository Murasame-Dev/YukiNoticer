package middleware

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"yukinoticer/internal/config"
)

type CORSManager struct {
	mu  sync.RWMutex
	cfg config.CORSConfig
}

func NewCORSManager(cfg config.CORSConfig) *CORSManager {
	return &CORSManager{cfg: cloneCORS(cfg)}
}

func (m *CORSManager) Get() config.CORSConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return cloneCORS(m.cfg)
}

func (m *CORSManager) Update(cfg config.CORSConfig) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cfg = cloneCORS(cfg)
}

func cloneCORS(cfg config.CORSConfig) config.CORSConfig {
	out := cfg
	out.AllowedOrigins = append([]string{}, cfg.AllowedOrigins...)
	out.AllowedMethods = append([]string{}, cfg.AllowedMethods...)
	out.AllowedHeaders = append([]string{}, cfg.AllowedHeaders...)
	out.ExposeHeaders = append([]string{}, cfg.ExposeHeaders...)
	return out
}

// Middleware returns an HTTP middleware applying CORS policy for the given scope ("admin" or "webhook").
func (m *CORSManager) Middleware(scope string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cfg := m.Get()
			w.Header().Add("Vary", "Origin")
			w.Header().Add("Vary", "Access-Control-Request-Method")
			w.Header().Add("Vary", "Access-Control-Request-Headers")

			if !cfg.Enabled {
				next.ServeHTTP(w, r)
				return
			}
			if scope == "admin" && !cfg.ApplyToAdmin {
				next.ServeHTTP(w, r)
				return
			}
			if scope == "webhook" && !cfg.ApplyToWebhook {
				next.ServeHTTP(w, r)
				return
			}

			origin := strings.TrimSpace(r.Header.Get("Origin"))
			isPreflight := r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != ""

			if origin == "" {
				next.ServeHTTP(w, r)
				return
			}

			// Always allow same-origin requests so integrated WebUI is never blocked by strict CORS.
			if isSameOrigin(origin, r) {
				next.ServeHTTP(w, r)
				return
			}

			allowed, matchedWildcard := matchOrigin(origin, cfg.AllowedOrigins)
			if !allowed {
				if cfg.StrictOriginCheck {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusForbidden)
					_, _ = w.Write([]byte(`{"detail":"CORS origin not allowed"}`))
					return
				}
				if isPreflight {
					w.WriteHeader(http.StatusNoContent)
					return
				}
				next.ServeHTTP(w, r)
				return
			}

			// Never emit '*' when AllowCredentials is true — echo the exact origin instead.
			if matchedWildcard && !cfg.AllowCredentials {
				w.Header().Set("Access-Control-Allow-Origin", "*")
			} else {
				w.Header().Set("Access-Control-Allow-Origin", origin)
			}

			if cfg.AllowCredentials {
				w.Header().Set("Access-Control-Allow-Credentials", "true")
			}
			if len(cfg.ExposeHeaders) > 0 {
				w.Header().Set("Access-Control-Expose-Headers", strings.Join(cfg.ExposeHeaders, ", "))
			}

			if isPreflight {
				if len(cfg.AllowedMethods) > 0 {
					w.Header().Set("Access-Control-Allow-Methods", strings.Join(cfg.AllowedMethods, ", "))
				}
				if len(cfg.AllowedHeaders) > 0 {
					w.Header().Set("Access-Control-Allow-Headers", strings.Join(cfg.AllowedHeaders, ", "))
				} else if reqHeaders := r.Header.Get("Access-Control-Request-Headers"); reqHeaders != "" {
					w.Header().Set("Access-Control-Allow-Headers", reqHeaders)
				}
				if cfg.MaxAgeSec > 0 {
					w.Header().Set("Access-Control-Max-Age", strconv.Itoa(cfg.MaxAgeSec))
				}
				w.WriteHeader(http.StatusNoContent)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func isSameOrigin(origin string, r *http.Request) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	reqHost := r.Host
	if xfh := strings.TrimSpace(r.Header.Get("X-Forwarded-Host")); xfh != "" {
		reqHost = strings.TrimSpace(strings.Split(xfh, ",")[0])
	}
	return strings.EqualFold(u.Host, reqHost)
}

func matchOrigin(origin string, patterns []string) (allowed bool, isWildcard bool) {
	originLower := strings.ToLower(strings.TrimRight(origin, "/"))
	for _, raw := range patterns {
		p := strings.ToLower(strings.TrimRight(strings.TrimSpace(raw), "/"))
		if p == "" {
			continue
		}
		if p == "*" {
			return true, true
		}
		if p == originLower {
			return true, false
		}
		// Wildcard subdomain support: https://*.example.com
		if strings.Contains(p, "*.") {
			parts := strings.SplitN(p, "*.", 2)
			prefix := parts[0]
			suffix := "." + parts[1]
			if strings.HasPrefix(originLower, prefix) && strings.HasSuffix(originLower, suffix) {
				middle := strings.TrimSuffix(strings.TrimPrefix(originLower, prefix), suffix)
				if middle != "" && !strings.Contains(middle, "/") {
					return true, false
				}
			}
		}
	}
	return false, false
}

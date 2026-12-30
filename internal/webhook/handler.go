package webhook

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"yukinoticer/internal/db"
	"yukinoticer/internal/metrics"
	"yukinoticer/internal/middleware"
	"yukinoticer/internal/renderer"
)

type Handler struct {
	store        *db.Store
	dispatcher   *Dispatcher
	limiter      *middleware.RateLimiter
	metrics      *metrics.Collector
	maxBodyBytes int64
}

func NewHandler(store *db.Store, dispatcher *Dispatcher, limiter *middleware.RateLimiter, maxBodyBytes int64) *Handler {
	if maxBodyBytes <= 0 {
		maxBodyBytes = 2 * 1024 * 1024
	}
	return &Handler{
		store:        store,
		dispatcher:   dispatcher,
		limiter:      limiter,
		maxBodyBytes: maxBodyBytes,
	}
}

func (h *Handler) SetMetrics(m *metrics.Collector) {
	h.metrics = m
}

func parseTrustedProxies(raw string) []string {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	raw = strings.ReplaceAll(raw, ",", "\n")
	var out []string
	for _, line := range strings.Split(raw, "\n") {
		if s := strings.TrimSpace(line); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func isTrustedProxy(remoteAddr string, trusted []string) bool {
	if len(trusted) == 0 {
		return true // preserve legacy nginx_mode behavior when allowlist is empty
	}
	host := remoteAddr
	if h, _, err := net.SplitHostPort(remoteAddr); err == nil && h != "" {
		host = h
	}
	ip := net.ParseIP(strings.TrimSpace(host))
	if ip == nil {
		return false
	}
	for _, entry := range trusted {
		if strings.Contains(entry, "/") {
			if _, network, err := net.ParseCIDR(entry); err == nil && network.Contains(ip) {
				return true
			}
		} else if parsed := net.ParseIP(entry); parsed != nil && parsed.Equal(ip) {
			return true
		}
	}
	return false
}

func ExtractClientIP(r *http.Request, nginxMode bool) string {
	return ExtractClientIPWithTrust(r, nginxMode, nil)
}

func ExtractClientIPWithTrust(r *http.Request, nginxMode bool, trustedProxies []string) string {
	if nginxMode && isTrustedProxy(r.RemoteAddr, trustedProxies) {
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			parts := strings.Split(xff, ",")
			if ip := strings.TrimSpace(parts[0]); ip != "" {
				return ip
			}
		}
		if realIP := strings.TrimSpace(r.Header.Get("X-Real-IP")); realIP != "" {
			return realIP
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && host != "" {
		return host
	}
	if r.RemoteAddr != "" {
		return r.RemoteAddr
	}
	return "Unknown"
}

func extractHostWithTrust(r *http.Request, nginxMode bool, trustedProxies []string) string {
	raw := r.Host
	if nginxMode && isTrustedProxy(r.RemoteAddr, trustedProxies) {
		if xfh := strings.TrimSpace(r.Header.Get("X-Forwarded-Host")); xfh != "" {
			raw = strings.TrimSpace(strings.Split(xfh, ",")[0])
		}
	}
	host, _, err := net.SplitHostPort(raw)
	if err == nil && host != "" {
		return strings.ToLower(host)
	}
	return strings.ToLower(strings.TrimSpace(raw))
}

func (h *Handler) HandleNotFound(w http.ResponseWriter, r *http.Request) {
	if h.store.GetSystemBool(r.Context(), "secure_mode", false) {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, http.StatusNotFound, map[string]string{"detail": "Not Found"})
}

func (h *Handler) HandleMethodNotAllowed(w http.ResponseWriter, r *http.Request) {
	if h.store.GetSystemBool(r.Context(), "secure_mode", false) {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"detail": "Method Not Allowed"})
}

func (h *Handler) recordMetric(route, status string, start time.Time) {
	if h.metrics != nil {
		h.metrics.RecordWebhookRequest(route, status, time.Since(start).Seconds())
	}
}

func (h *Handler) HandleWebhook(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	ctx := r.Context()
	secure := h.store.GetSystemBool(ctx, "secure_mode", false)
	nginxMode := h.store.GetSystemBool(ctx, "nginx_mode", false)
	var trusted []string
	if nginxMode {
		rawTrusted, _ := h.store.GetSystemConfig(ctx, "trusted_proxies")
		trusted = parseTrustedProxies(rawTrusted)
	}
	clientIP := ExtractClientIPWithTrust(r, nginxMode, trusted)

	if r.Method != http.MethodPost {
		h.recordMetric("unknown", "405", start)
		if secure {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"detail": "Method Not Allowed"})
		return
	}

	path := strings.TrimSpace(r.PathValue("path"))
	route, err := h.store.GetRouteByPath(ctx, path)
	if err != nil {
		h.recordMetric("unknown", "404", start)
		if secure {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"detail": "Webhook route not found"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"detail": "Internal server error"})
		return
	}

	if !route.Enabled {
		h.recordMetric(route.Code, "403", start)
		if secure {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		writeJSON(w, http.StatusForbidden, map[string]string{"detail": "Webhook route is disabled"})
		return
	}

	// 0. Per-route + client IP rate limiting
	if route.RateLimit != nil && strings.TrimSpace(*route.RateLimit) != "" {
		if maxHits, mins, ok := parseRateLimit(*route.RateLimit); ok {
			rlKey := route.Code + "_" + clientIP
			if !h.limiter.Allow(rlKey, maxHits, time.Duration(mins)*time.Minute) {
				h.recordMetric(route.Code, "429", start)
				h.fail(ctx, w, secure, route.Code, fmt.Sprintf("[Rate Limited - %d hits / %d mins]", maxHits, mins), "429", "Too Many Requests", clientIP, http.StatusTooManyRequests, "Too Many Requests")
				return
			}
		}
	}

	// 1. Read body & parse JSON
	rawBody, err := io.ReadAll(io.LimitReader(r.Body, h.maxBodyBytes+1))
	if err != nil || int64(len(rawBody)) > h.maxBodyBytes {
		h.recordMetric(route.Code, "400", start)
		h.fail(ctx, w, secure, route.Code, "[Error reading payload]", "400", "Payload too large or unreadable", clientIP, http.StatusBadRequest, "Error retrieving payload as JSON")
		return
	}
	pairs, payloadMap, err := renderer.ParseOrderedJSONObject(rawBody)
	if err != nil {
		h.recordMetric(route.Code, "400", start)
		h.fail(ctx, w, secure, route.Code, "[Invalid JSON]", "400", "Payload must be valid JSON", clientIP, http.StatusBadRequest, "Payload must be valid JSON")
		return
	}

	rawJSONStr := string(rawBody)

	// 1.5 Optional HMAC-SHA256 verification
	if strings.TrimSpace(route.HMACSecret) != "" {
		sig := strings.TrimSpace(r.Header.Get("X-Webhook-Signature"))
		if sig == "" {
			sig = strings.TrimSpace(r.Header.Get("X-Signature"))
		}
		if !verifyHMACSHA256(rawBody, sig, route.HMACSecret) {
			h.recordMetric(route.Code, "403", start)
			h.fail(ctx, w, secure, route.Code, rawJSONStr, "403", "HMAC signature mismatch", clientIP, http.StatusForbidden, "Invalid signature")
			return
		}
	}

	// 2. Domain whitelist check
	if !route.DMView {
		host := extractHostWithTrust(r, nginxMode, trusted)
		allowed := false
		for _, d := range route.Domains {
			if strings.EqualFold(strings.TrimSpace(d), host) {
				allowed = true
				break
			}
		}
		if !allowed {
			h.recordMetric(route.Code, "403", start)
			h.fail(ctx, w, secure, route.Code, rawJSONStr, "403", "Domain blocked: "+host, clientIP, http.StatusForbidden, "Access from this domain is blocked")
			return
		}
	}

	// 3. Token verification
	var reqToken string
	if route.VerifyToken == "header" {
		reqToken = r.Header.Get("Token")
		if reqToken == "" {
			reqToken = r.Header.Get("X-Webhook-Token")
		}
	} else {
		reqToken = r.URL.Query().Get("token")
	}
	if subtle.ConstantTimeCompare([]byte(reqToken), []byte(route.Token)) != 1 {
		h.recordMetric(route.Code, "403", start)
		h.fail(ctx, w, secure, route.Code, rawJSONStr, "403", "Token mismatch", clientIP, http.StatusForbidden, "Invalid token")
		return
	}

	// 4. Template resolution
	var templateName string
	hasTemplate := false
	if rawTpl, ok := payloadMap["_template"]; ok && rawTpl != nil {
		templateName = strings.TrimSpace(renderer.FormatValue(rawTpl))
		delete(payloadMap, "_template")
		filtered := make([]renderer.OrderedPair, 0, len(pairs))
		for _, p := range pairs {
			if p.Key != "_template" {
				filtered = append(filtered, p)
			}
		}
		pairs = filtered
		if templateName != "" {
			hasTemplate = true
		}
	}

	if !hasTemplate && route.ForceTemplate {
		h.recordMetric(route.Code, "400", start)
		h.fail(ctx, w, secure, route.Code, rawJSONStr, "400", "Template required but not specified in _template field", clientIP, http.StatusBadRequest, "This route requires a _template field in the request body")
		return
	}

	var tplContent *string
	if hasTemplate {
		if len(route.AllowedTemplates) > 0 {
			ok := false
			for _, name := range route.AllowedTemplates {
				if name == templateName {
					ok = true
					break
				}
			}
			if !ok {
				h.recordMetric(route.Code, "403", start)
				h.fail(ctx, w, secure, route.Code, rawJSONStr, "403", fmt.Sprintf("Template '%s' not in allowed list for this route", templateName), clientIP, http.StatusForbidden, fmt.Sprintf("Template '%s' is not allowed for this route", templateName))
				return
			}
		}
		tpl, err := h.store.GetTemplateByName(ctx, templateName)
		if err != nil {
			h.recordMetric(route.Code, "404", start)
			h.fail(ctx, w, secure, route.Code, rawJSONStr, "404", fmt.Sprintf("Template '%s' not found", templateName), clientIP, http.StatusNotFound, fmt.Sprintf("Template '%s' not found", templateName))
			return
		}
		c := tpl.Content
		tplContent = &c
	}

	// Re-encode cleaned payload without _template for persistent job
	cleanedJSON := rawJSONStr
	if hasTemplate {
		if b, err := json.Marshal(payloadMap); err == nil {
			cleanedJSON = string(b)
		}
	}

	// 5. Persist durable delivery job and wake workers
	job := DeliveryJob{
		RouteCode:       route.Code,
		Pairs:           pairs,
		PayloadMap:      payloadMap,
		RawPayloadJSON:  cleanedJSON,
		ClientIP:        clientIP,
		TemplateContent: tplContent,
		ReceivedAt:      time.Now(),
	}
	persisted, err := h.dispatcher.Submit(ctx, job)
	if err != nil {
		h.recordMetric(route.Code, "503", start)
		h.fail(ctx, w, secure, route.Code, rawJSONStr, "503", "Failed to enqueue durable job: "+err.Error(), clientIP, http.StatusServiceUnavailable, "Failed to persist delivery job")
		return
	}

	h.recordMetric(route.Code, "200", start)
	writeJSON(w, http.StatusOK, map[string]any{"status": "accepted", "job_id": persisted.ID})
}

func (h *Handler) fail(ctx context.Context, w http.ResponseWriter, secure bool, routeCode, payload, statusStr, auditMsg, clientIP string, httpStatus int, detail string) {
	_ = h.store.IncrementRouteCalls(ctx, routeCode, 1, 1)
	msgPtr := auditMsg
	var ipPtr *string
	if clientIP != "" {
		ip := clientIP
		ipPtr = &ip
	}
	_ = h.store.InsertAuditLog(ctx, &db.AuditLog{
		RouteCode: routeCode,
		Payload:   payload,
		Status:    statusStr,
		Message:   &msgPtr,
		ClientIP:  ipPtr,
		CalledAt:  time.Now().UTC(),
	})
	if secure {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	writeJSON(w, httpStatus, map[string]string{"detail": detail})
}

func parseRateLimit(val string) (maxHits int, mins int, ok bool) {
	parts := strings.Split(val, ",")
	if len(parts) != 2 {
		return 0, 0, false
	}
	c, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	m, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil || c <= 0 || m <= 0 {
		return 0, 0, false
	}
	return c, m, true
}

func verifyHMACSHA256(body []byte, sigHeader, secret string) bool {
	if sigHeader == "" {
		return false
	}
	sig := strings.ToLower(strings.TrimSpace(sigHeader))
	sig = strings.TrimPrefix(sig, "sha256=")
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	expected := hex.EncodeToString(mac.Sum(nil))
	return subtle.ConstantTimeCompare([]byte(sig), []byte(expected)) == 1
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

package onebot

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"yukinoticer/internal/db"
)

func callHTTPAction(ctx context.Context, client *http.Client, cfg db.OneBotConnection, action string, params any) (ActionResponse, error) {
	endpoint := strings.TrimRight(strings.TrimSpace(cfg.Endpoint), "/")
	if endpoint == "" {
		return ActionResponse{}, errors.New("http_post endpoint is empty")
	}
	target := endpoint + "/" + strings.TrimLeft(action, "/")
	body, err := json.Marshal(params)
	if err != nil {
		return ActionResponse{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return ActionResponse{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if tok := strings.TrimSpace(cfg.AccessToken); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}

	resp, err := client.Do(req)
	if err != nil {
		return ActionResponse{}, err
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return ActionResponse{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ActionResponse{}, fmt.Errorf("onebot http %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}

	var ar ActionResponse
	if err := json.Unmarshal(respBytes, &ar); err != nil {
		return ActionResponse{}, fmt.Errorf("decode onebot response: %w", err)
	}
	if !ar.IsOK() {
		msg := ar.Wording
		if msg == "" {
			msg = ar.Message
		}
		if msg == "" {
			msg = fmt.Sprintf("retcode=%d status=%s", ar.RetCode, ar.Status)
		}
		return ar, errors.New(msg)
	}
	return ar, nil
}

// verifySHA1Signature validates OneBot v11 HTTP Post X-Signature header ("sha1=<hex>").
func verifySHA1Signature(body []byte, sigHeader, secret string) bool {
	if secret == "" {
		return true
	}
	sigHeader = strings.TrimSpace(sigHeader)
	if !strings.HasPrefix(strings.ToLower(sigHeader), "sha1=") {
		return false
	}
	expected := strings.ToLower(strings.TrimSpace(sigHeader[5:]))
	mac := hmac.New(sha1.New, []byte(secret))
	mac.Write(body)
	got := hex.EncodeToString(mac.Sum(nil))
	return subtle.ConstantTimeCompare([]byte(got), []byte(expected)) == 1
}

// HandleHTTPPost accepts OneBot v11 HTTP Post events at POST /onebot/v11/http and POST /onebot/v11/http/{id}.
func (m *Manager) HandleHTTPPost(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	connID := strings.TrimSpace(r.PathValue("id"))
	rt := m.findHTTPPostRuntime(connID)
	if rt == nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"detail":"OneBot http_post connection not found"}`))
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 4*1024*1024))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	rt.mu.RLock()
	secret := rt.cfg.Secret
	rt.mu.RUnlock()

	if secret != "" {
		sig := r.Header.Get("X-Signature")
		if !verifySHA1Signature(body, sig, secret) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"detail":"Invalid X-Signature"}`))
			return
		}
	}

	var ev Event
	if err := json.Unmarshal(body, &ev); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	now := time.Now().UTC()
	selfID := strings.TrimSpace(r.Header.Get("X-Self-ID"))
	if ev.SelfID > 0 {
		selfID = strconv.FormatInt(ev.SelfID, 10)
	}
	summary := ev.PostType
	if summary == "" {
		summary = "event"
	}
	if ev.MetaEventType != "" {
		summary += "." + ev.MetaEventType
	} else if ev.MessageType != "" {
		summary += "." + ev.MessageType
	} else if ev.NoticeType != "" {
		summary += "." + ev.NoticeType
	} else if ev.RequestType != "" {
		summary += "." + ev.RequestType
	}

	rt.mu.Lock()
	rt.lastHeartbeat = &now
	rt.httpHealthy = true
	rt.lastError = ""
	if selfID != "" {
		rt.selfID = selfID
	}
	rt.events.push(EventSummary{
		Time:     now,
		PostType: ev.PostType,
		SubType:  ev.SubType,
		SelfID:   selfID,
		Summary:  summary,
	})
	rt.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{}`))
}

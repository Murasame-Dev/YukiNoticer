package onebot

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"yukinoticer/internal/db"
)

type runtimeConn struct {
	mu            sync.RWMutex
	cfg           db.OneBotConnection
	sessions      []*wsSession // for ws_server (may have multiple clients)
	clientSession *wsSession   // for ws_client
	clientCancel  context.CancelFunc
	reconnectCh   chan struct{}
	httpHealthy   bool
	selfID        string
	nickname      string
	lastHeartbeat *time.Time
	lastError     string
	events        *eventRing
}

type Manager struct {
	store      *db.Store
	logger     *slog.Logger
	httpClient *http.Client
	timeout    time.Duration
	upgrader   websocket.Upgrader

	mu       sync.RWMutex
	runtimes map[string]*runtimeConn
	rootCtx  context.Context
	cancel   context.CancelFunc
}

func NewManager(store *db.Store, logger *slog.Logger, timeout time.Duration) *Manager {
	if logger == nil {
		logger = slog.Default()
	}
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Manager{
		store:      store,
		logger:     logger,
		timeout:    timeout,
		httpClient: &http.Client{Timeout: timeout},
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool { return true },
		},
		runtimes: make(map[string]*runtimeConn),
		rootCtx:  ctx,
		cancel:   cancel,
	}
}

func (m *Manager) Start(ctx context.Context) error {
	return m.Reload(ctx)
}

func (m *Manager) Shutdown() {
	m.cancel()
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, rt := range m.runtimes {
		rt.mu.Lock()
		if rt.clientCancel != nil {
			rt.clientCancel()
			rt.clientCancel = nil
		}
		if rt.clientSession != nil {
			_ = rt.clientSession.conn.Close()
			rt.clientSession = nil
		}
		for _, s := range rt.sessions {
			_ = s.conn.Close()
		}
		rt.sessions = nil
		rt.mu.Unlock()
	}
}

func (m *Manager) Reload(ctx context.Context) error {
	conns, err := m.store.ListOneBotConnections(ctx)
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	seen := make(map[string]bool, len(conns))
	for _, c := range conns {
		seen[c.ID] = true
		existing, ok := m.runtimes[c.ID]
		if !ok {
			rt := &runtimeConn{
				cfg:         c,
				selfID:      c.SelfID,
				reconnectCh: make(chan struct{}, 1),
				events:      newEventRing(30),
			}
			m.runtimes[c.ID] = rt
			if c.Enabled && c.Mode == ModeWSClient {
				m.startWSClientLoop(rt)
			}
			continue
		}

		existing.mu.Lock()
		prevMode := existing.cfg.Mode
		prevEnabled := existing.cfg.Enabled
		prevEndpoint := existing.cfg.Endpoint
		prevToken := existing.cfg.AccessToken
		existing.cfg = c
		if c.SelfID != "" && existing.selfID == "" {
			existing.selfID = c.SelfID
		}
		needsRestart := prevMode != c.Mode || prevEnabled != c.Enabled || prevEndpoint != c.Endpoint || prevToken != c.AccessToken
		if needsRestart {
			if existing.clientCancel != nil {
				existing.clientCancel()
				existing.clientCancel = nil
			}
			if existing.clientSession != nil {
				_ = existing.clientSession.conn.Close()
				existing.clientSession = nil
			}
			if prevMode == ModeWSServer && (!c.Enabled || c.Mode != ModeWSServer) {
				for _, s := range existing.sessions {
					_ = s.conn.Close()
				}
				existing.sessions = nil
			}
			if c.Enabled && c.Mode == ModeWSClient {
				m.startWSClientLoopLocked(existing)
			}
		}
		existing.mu.Unlock()
	}

	// Stop removed connections
	for id, rt := range m.runtimes {
		if seen[id] {
			continue
		}
		rt.mu.Lock()
		if rt.clientCancel != nil {
			rt.clientCancel()
		}
		if rt.clientSession != nil {
			_ = rt.clientSession.conn.Close()
		}
		for _, s := range rt.sessions {
			_ = s.conn.Close()
		}
		rt.mu.Unlock()
		delete(m.runtimes, id)
	}
	return nil
}

func (m *Manager) startWSClientLoop(rt *runtimeConn) {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	m.startWSClientLoopLocked(rt)
}

func (m *Manager) startWSClientLoopLocked(rt *runtimeConn) {
	ctx, cancel := context.WithCancel(m.rootCtx)
	rt.clientCancel = cancel
	go m.runWSClient(ctx, rt)
}

func (m *Manager) runWSClient(ctx context.Context, rt *runtimeConn) {
	for {
		if ctx.Err() != nil {
			return
		}

		rt.mu.RLock()
		cfg := rt.cfg
		rt.mu.RUnlock()

		if !cfg.Enabled || cfg.Mode != ModeWSClient || strings.TrimSpace(cfg.Endpoint) == "" {
			return
		}

		header := http.Header{}
		if tok := strings.TrimSpace(cfg.AccessToken); tok != "" {
			header.Set("Authorization", "Bearer "+tok)
		}

		dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
		conn, _, err := dialer.DialContext(ctx, cfg.Endpoint, header)
		if err != nil {
			rt.mu.Lock()
			rt.lastError = err.Error()
			rt.clientSession = nil
			rt.mu.Unlock()
			m.sleepReconnect(ctx, rt, cfg.ReconnectInterval)
			continue
		}

		now := time.Now().UTC()
		var sess *wsSession
		sess = newWSSession(conn, cfg.SelfID, "ws_client", cfg.Endpoint,
			func(ev EventSummary, selfID string) {
				t := time.Now().UTC()
				rt.mu.Lock()
				rt.lastHeartbeat = &t
				if selfID != "" {
					rt.selfID = selfID
				}
				rt.events.push(ev)
				rt.mu.Unlock()
			},
			func() {
				rt.mu.Lock()
				if rt.clientSession == sess {
					rt.clientSession = nil
				}
				rt.mu.Unlock()
			},
		)

		rt.mu.Lock()
		rt.clientSession = sess
		rt.lastHeartbeat = &now
		rt.lastError = ""
		rt.mu.Unlock()

		go m.probeLoginAsync(rt, sess)

		sess.readLoop()

		rt.mu.Lock()
		if rt.clientSession == sess {
			rt.clientSession = nil
		}
		rt.mu.Unlock()

		m.sleepReconnect(ctx, rt, cfg.ReconnectInterval)
	}
}

func (m *Manager) sleepReconnect(ctx context.Context, rt *runtimeConn, intervalSec int) {
	if intervalSec <= 0 {
		intervalSec = 5
	}
	timer := time.NewTimer(time.Duration(intervalSec) * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-rt.reconnectCh:
	case <-timer.C:
	}
}

func (m *Manager) TriggerReconnect(id string) error {
	m.mu.RLock()
	rt, ok := m.runtimes[id]
	m.mu.RUnlock()
	if !ok {
		return db.ErrNotFound
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.cfg.Mode != ModeWSClient {
		return errors.New("reconnect is only supported for ws_client connections")
	}
	if rt.clientSession != nil {
		_ = rt.clientSession.conn.Close()
	}
	select {
	case rt.reconnectCh <- struct{}{}:
	default:
	}
	return nil
}

// HandleWSServer handles reverse WebSocket connections at GET /onebot/v11/ws and GET /onebot/v11/ws/{id}.
func (m *Manager) HandleWSServer(w http.ResponseWriter, r *http.Request) {
	connID := strings.TrimSpace(r.PathValue("id"))
	rt := m.findWSServerRuntime(connID)
	if rt == nil {
		http.Error(w, "OneBot ws_server connection not configured", http.StatusNotFound)
		return
	}

	rt.mu.RLock()
	expectedToken := strings.TrimSpace(rt.cfg.AccessToken)
	rt.mu.RUnlock()

	if expectedToken != "" {
		provided := extractOneBotToken(r)
		if subtle.ConstantTimeCompare([]byte(provided), []byte(expectedToken)) != 1 {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
	}

	conn, err := m.upgrader.Upgrade(w, r, nil)
	if err != nil {
		m.logger.Warn("onebot ws upgrade failed", "err", err)
		return
	}

	selfID := strings.TrimSpace(r.Header.Get("X-Self-ID"))
	role := strings.TrimSpace(r.Header.Get("X-Client-Role"))
	now := time.Now().UTC()

	var sess *wsSession
	sess = newWSSession(conn, selfID, role, r.RemoteAddr,
		func(ev EventSummary, evSelfID string) {
			t := time.Now().UTC()
			rt.mu.Lock()
			rt.lastHeartbeat = &t
			if evSelfID != "" {
				rt.selfID = evSelfID
			}
			rt.events.push(ev)
			rt.mu.Unlock()
		},
		func() {
			rt.mu.Lock()
			for i, s := range rt.sessions {
				if s == sess {
					rt.sessions = append(rt.sessions[:i], rt.sessions[i+1:]...)
					break
				}
			}
			rt.mu.Unlock()
		},
	)

	rt.mu.Lock()
	rt.sessions = append(rt.sessions, sess)
	rt.lastHeartbeat = &now
	rt.lastError = ""
	if selfID != "" {
		rt.selfID = selfID
	}
	rt.events.push(EventSummary{
		Time:     now,
		PostType: "connection",
		SubType:  "connect",
		SelfID:   selfID,
		Summary:  fmt.Sprintf("ws client connected (%s)", r.RemoteAddr),
	})
	rt.mu.Unlock()

	go m.probeLoginAsync(rt, sess)
	go sess.readLoop()
}

func (m *Manager) probeLoginAsync(rt *runtimeConn, sess *wsSession) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	resp, err := sess.callAction(ctx, "get_login_info", map[string]any{})
	if err != nil {
		return
	}
	var info struct {
		UserID   int64  `json:"user_id"`
		Nickname string `json:"nickname"`
	}
	if err := json.Unmarshal(resp.Data, &info); err == nil {
		rt.mu.Lock()
		if info.UserID > 0 {
			rt.selfID = strconv.FormatInt(info.UserID, 10)
		}
		if info.Nickname != "" {
			rt.nickname = info.Nickname
		}
		rt.mu.Unlock()
	}
}

func extractOneBotToken(r *http.Request) string {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	if q := strings.TrimSpace(r.URL.Query().Get("access_token")); q != "" {
		return q
	}
	return ""
}

func (m *Manager) findWSServerRuntime(connID string) *runtimeConn {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if connID != "" {
		if rt, ok := m.runtimes[connID]; ok {
			rt.mu.RLock()
			match := rt.cfg.Enabled && rt.cfg.Mode == ModeWSServer
			rt.mu.RUnlock()
			if match {
				return rt
			}
		}
		return nil
	}
	// Prefer default ws_server, then first enabled ws_server
	var fallback *runtimeConn
	for _, rt := range m.runtimes {
		rt.mu.RLock()
		ok := rt.cfg.Enabled && rt.cfg.Mode == ModeWSServer
		def := rt.cfg.IsDefault
		rt.mu.RUnlock()
		if ok {
			if def {
				return rt
			}
			if fallback == nil {
				fallback = rt
			}
		}
	}
	return fallback
}

func (m *Manager) findHTTPPostRuntime(connID string) *runtimeConn {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if connID != "" {
		if rt, ok := m.runtimes[connID]; ok {
			rt.mu.RLock()
			match := rt.cfg.Enabled && rt.cfg.Mode == ModeHTTPPost
			rt.mu.RUnlock()
			if match {
				return rt
			}
		}
		return nil
	}
	var fallback *runtimeConn
	for _, rt := range m.runtimes {
		rt.mu.RLock()
		ok := rt.cfg.Enabled && rt.cfg.Mode == ModeHTTPPost
		def := rt.cfg.IsDefault
		rt.mu.RUnlock()
		if ok {
			if def {
				return rt
			}
			if fallback == nil {
				fallback = rt
			}
		}
	}
	return fallback
}

func (m *Manager) ListStatuses() []ConnectionRuntimeStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]ConnectionRuntimeStatus, 0, len(m.runtimes))
	for _, rt := range m.runtimes {
		rt.mu.RLock()
		connected := false
		activeClients := 0
		switch rt.cfg.Mode {
		case ModeWSServer:
			activeClients = len(rt.sessions)
			connected = activeClients > 0
		case ModeWSClient:
			if rt.clientSession != nil {
				activeClients = 1
				connected = true
			}
		case ModeHTTPPost:
			connected = rt.cfg.Enabled && (rt.httpHealthy || strings.TrimSpace(rt.cfg.Endpoint) != "")
			if rt.httpHealthy {
				activeClients = 1
			}
		}
		cbPath := ""
		if rt.cfg.Mode == ModeWSServer {
			cbPath = "/onebot/v11/ws/" + rt.cfg.ID
		} else if rt.cfg.Mode == ModeHTTPPost {
			cbPath = "/onebot/v11/http/" + rt.cfg.ID
		}
		wsID := strings.TrimSpace(rt.cfg.WorkspaceID)
		if wsID == "" {
			wsID = "default"
		}
		st := ConnectionRuntimeStatus{
			ID:                rt.cfg.ID,
			Name:              rt.cfg.Name,
			Mode:              rt.cfg.Mode,
			Enabled:           rt.cfg.Enabled,
			Endpoint:          rt.cfg.Endpoint,
			HasAccessToken:    rt.cfg.AccessToken != "",
			HasSecret:         rt.cfg.Secret != "",
			IsDefault:         rt.cfg.IsDefault,
			WorkspaceID:       wsID,
			HeartbeatInterval: rt.cfg.HeartbeatInterval,
			ReconnectInterval: rt.cfg.ReconnectInterval,
			Connected:         connected,
			ActiveClients:     activeClients,
			SelfID:            rt.selfID,
			Nickname:          rt.nickname,
			LastHeartbeat:     rt.lastHeartbeat,
			LastError:         rt.lastError,
			RecentEvents:      rt.events.snapshot(),
			CallbackPath:      cbPath,
			CreatedAt:         rt.cfg.CreatedAt,
			UpdatedAt:         rt.cfg.UpdatedAt,
		}
		rt.mu.RUnlock()
		out = append(out, st)
	}
	// Deterministic ordering: default first, then created_at asc
	for i := 1; i < len(out); i++ {
		j := i
		for j > 0 && statusBefore(out[j], out[j-1]) {
			out[j], out[j-1] = out[j-1], out[j]
			j--
		}
	}
	return out
}

func statusBefore(a, b ConnectionRuntimeStatus) bool {
	if a.IsDefault != b.IsDefault {
		return a.IsDefault
	}
	return a.CreatedAt.Before(b.CreatedAt)
}

func (m *Manager) OnlineCount() int {
	n := 0
	for _, s := range m.ListStatuses() {
		if s.Enabled && s.Connected {
			n++
		}
	}
	return n
}

func (m *Manager) pickTargetRuntimes(connIDs []string) []*runtimeConn {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if len(connIDs) > 0 {
		out := make([]*runtimeConn, 0, len(connIDs))
		for _, id := range connIDs {
			if rt, ok := m.runtimes[id]; ok {
				rt.mu.RLock()
				en := rt.cfg.Enabled
				rt.mu.RUnlock()
				if en {
					out = append(out, rt)
				}
			}
		}
		return out
	}

	// Default enabled connection if connected (or http_post configured)
	var defaultRT *runtimeConn
	var firstOnline *runtimeConn
	var firstHTTP *runtimeConn
	for _, rt := range m.runtimes {
		rt.mu.RLock()
		en := rt.cfg.Enabled
		def := rt.cfg.IsDefault
		online := (rt.cfg.Mode == ModeWSServer && len(rt.sessions) > 0) ||
			(rt.cfg.Mode == ModeWSClient && rt.clientSession != nil)
		isHTTP := rt.cfg.Mode == ModeHTTPPost && strings.TrimSpace(rt.cfg.Endpoint) != ""
		rt.mu.RUnlock()
		if !en {
			continue
		}
		if def && (online || isHTTP) {
			return []*runtimeConn{rt}
		}
		if def && defaultRT == nil {
			defaultRT = rt
		}
		if online && firstOnline == nil {
			firstOnline = rt
		}
		if isHTTP && firstHTTP == nil {
			firstHTTP = rt
		}
	}
	if firstOnline != nil {
		return []*runtimeConn{firstOnline}
	}
	if firstHTTP != nil {
		return []*runtimeConn{firstHTTP}
	}
	if defaultRT != nil {
		return []*runtimeConn{defaultRT}
	}
	return nil
}

func (m *Manager) callOnRuntime(ctx context.Context, rt *runtimeConn, action string, params any) (ActionResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, m.timeout)
	defer cancel()

	rt.mu.RLock()
	cfg := rt.cfg
	var sess *wsSession
	switch cfg.Mode {
	case ModeWSServer:
		if len(rt.sessions) > 0 {
			sess = rt.sessions[len(rt.sessions)-1]
		}
	case ModeWSClient:
		sess = rt.clientSession
	}
	rt.mu.RUnlock()

	var (
		resp ActionResponse
		err  error
	)
	switch cfg.Mode {
	case ModeWSServer, ModeWSClient:
		if sess == nil {
			err = fmt.Errorf("connection %q (%s) is not connected", cfg.Name, cfg.Mode)
		} else {
			resp, err = sess.callAction(ctx, action, params)
		}
	case ModeHTTPPost:
		resp, err = callHTTPAction(ctx, m.httpClient, cfg, action, params)
	default:
		err = fmt.Errorf("unsupported onebot mode %q", cfg.Mode)
	}

	if err != nil {
		rt.mu.Lock()
		rt.lastError = err.Error()
		rt.mu.Unlock()
	} else {
		rt.mu.Lock()
		rt.lastError = ""
		rt.mu.Unlock()
	}
	return resp, err
}

func (m *Manager) SendPrivate(ctx context.Context, connIDs []string, userID string, segments []Segment) error {
	uid, err := strconv.ParseInt(strings.TrimSpace(userID), 10, 64)
	if err != nil || uid <= 0 {
		return fmt.Errorf("invalid user_id %q", userID)
	}
	targets := m.pickTargetRuntimes(connIDs)
	if len(targets) == 0 {
		return errors.New("no available OneBot connection")
	}
	params := map[string]any{
		"user_id": uid,
		"message": segments,
	}
	var lastErr error
	for _, rt := range targets {
		if _, err := m.callOnRuntime(ctx, rt, "send_private_msg", params); err == nil {
			return nil
		} else {
			lastErr = err
		}
	}
	return lastErr
}

func (m *Manager) SendGroup(ctx context.Context, connIDs []string, groupID string, segments []Segment) error {
	gid, err := strconv.ParseInt(strings.TrimSpace(groupID), 10, 64)
	if err != nil || gid <= 0 {
		return fmt.Errorf("invalid group_id %q", groupID)
	}
	targets := m.pickTargetRuntimes(connIDs)
	if len(targets) == 0 {
		return errors.New("no available OneBot connection")
	}
	params := map[string]any{
		"group_id": gid,
		"message":  segments,
	}
	var lastErr error
	for _, rt := range targets {
		if _, err := m.callOnRuntime(ctx, rt, "send_group_msg", params); err == nil {
			return nil
		} else {
			lastErr = err
		}
	}
	return lastErr
}

func (m *Manager) Probe(ctx context.Context, id string) ProbeResult {
	m.mu.RLock()
	rt, ok := m.runtimes[id]
	m.mu.RUnlock()
	if !ok {
		return ProbeResult{Connected: false, Error: "connection not found"}
	}
	start := time.Now()
	loginResp, err := m.callOnRuntime(ctx, rt, "get_login_info", map[string]any{})
	if err != nil {
		return ProbeResult{
			Connected: false,
			Error:     err.Error(),
			LatencyMs: time.Since(start).Milliseconds(),
		}
	}
	var info struct {
		UserID   int64  `json:"user_id"`
		Nickname string `json:"nickname"`
	}
	if err := json.Unmarshal(loginResp.Data, &info); err == nil {
		rt.mu.Lock()
		if info.UserID > 0 {
			rt.selfID = strconv.FormatInt(info.UserID, 10)
		}
		if info.Nickname != "" {
			rt.nickname = info.Nickname
		}
		rt.mu.Unlock()
	}

	res := ProbeResult{
		Connected: true,
		LoginInfo: loginResp.Data,
		LatencyMs: time.Since(start).Milliseconds(),
	}
	if st, err := m.callOnRuntime(ctx, rt, "get_status", map[string]any{}); err == nil {
		res.Status = st.Data
	}
	if ver, err := m.callOnRuntime(ctx, rt, "get_version_info", map[string]any{}); err == nil {
		res.Version = ver.Data
	}
	return res
}

func (m *Manager) TestSend(ctx context.Context, id, targetType, targetID, message string) error {
	m.mu.RLock()
	rt, ok := m.runtimes[id]
	m.mu.RUnlock()
	if !ok {
		return db.ErrNotFound
	}
	segs := TextSegments(message)
	idNum, err := strconv.ParseInt(strings.TrimSpace(targetID), 10, 64)
	if err != nil || idNum <= 0 {
		return fmt.Errorf("invalid target_id %q", targetID)
	}
	if targetType == "group" {
		_, err = m.callOnRuntime(ctx, rt, "send_group_msg", map[string]any{
			"group_id": idNum,
			"message":  segs,
		})
		return err
	}
	_, err = m.callOnRuntime(ctx, rt, "send_private_msg", map[string]any{
		"user_id": idNum,
		"message": segs,
	})
	return err
}

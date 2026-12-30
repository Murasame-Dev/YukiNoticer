package onebot

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"yukinoticer/internal/config"
	"yukinoticer/internal/db"
)

func setupTestStore(t *testing.T) *db.Store {
	t.Helper()
	cfg := config.Default()
	cfg.Database.Driver = "sqlite"
	cfg.Database.DSN = filepath.Join(t.TempDir(), "ob.db")
	store, err := db.Open(cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	return store
}

func TestOneBotTransports(t *testing.T) {
	ctx := context.Background()
	store := setupTestStore(t)
	mgr := NewManager(store, nil, 5*time.Second)
	defer mgr.Shutdown()

	// 1. Reverse WebSocket Server test
	if err := store.CreateOneBotConnection(ctx, &db.OneBotConnection{
		ID:          "ws-srv",
		Name:        "Reverse WS",
		Mode:        ModeWSServer,
		Enabled:     true,
		AccessToken: "srv-secret",
	}); err != nil {
		t.Fatal(err)
	}

	// 2. Forward WebSocket Client test with mock WS server
	upgrader := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
	mockWS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer cli-secret" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		c, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		for {
			var req ActionRequest
			if err := c.ReadJSON(&req); err != nil {
				return
			}
			switch req.Action {
			case "get_login_info":
				_ = c.WriteJSON(map[string]any{"status": "ok", "retcode": 0, "data": map[string]any{"user_id": 123456, "nickname": "MockBot"}, "echo": req.Echo})
			case "send_private_msg":
				_ = c.WriteJSON(map[string]any{"status": "ok", "retcode": 0, "data": map[string]any{"message_id": 99}, "echo": req.Echo})
			}
		}
	}))
	defer mockWS.Close()

	if err := store.CreateOneBotConnection(ctx, &db.OneBotConnection{
		ID:                "ws-cli",
		Name:              "Forward WS",
		Mode:              ModeWSClient,
		Enabled:           true,
		Endpoint:          "ws" + strings.TrimPrefix(mockWS.URL, "http"),
		AccessToken:       "cli-secret",
		ReconnectInterval: 1,
	}); err != nil {
		t.Fatal(err)
	}

	// 3. HTTP Post + HTTP API test
	mockHTTP := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer http-tok" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","retcode":0,"data":{"message_id":77}}`))
	}))
	defer mockHTTP.Close()

	if err := store.CreateOneBotConnection(ctx, &db.OneBotConnection{
		ID:          "http-1",
		Name:        "HTTP Bot",
		Mode:        ModeHTTPPost,
		Enabled:     true,
		Endpoint:    mockHTTP.URL,
		AccessToken: "http-tok",
		Secret:      "hmac-key",
	}); err != nil {
		t.Fatal(err)
	}

	if err := mgr.Start(ctx); err != nil {
		t.Fatal(err)
	}

	// Serve our WS server & HTTP post endpoints
	mux := http.NewServeMux()
	mux.HandleFunc("/onebot/v11/ws/{id}", mgr.HandleWSServer)
	mux.HandleFunc("/onebot/v11/http/{id}", mgr.HandleHTTPPost)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	// Connect mock reverse WS client
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/onebot/v11/ws/ws-srv"
	hdr := http.Header{"Authorization": []string{"Bearer srv-secret"}, "X-Self-ID": []string{"88888"}}
	wsConn, _, err := websocket.DefaultDialer.Dial(wsURL, hdr)
	if err != nil {
		t.Fatalf("dial ws_server: %v", err)
	}
	defer wsConn.Close()
	go func() {
		for {
			var req ActionRequest
			if err := wsConn.ReadJSON(&req); err != nil {
				return
			}
			data := map[string]any{"message_id": 123}
			if req.Action == "get_login_info" {
				data = map[string]any{"user_id": 88888, "nickname": "RevBot"}
			}
			_ = wsConn.WriteJSON(map[string]any{"status": "ok", "retcode": 0, "data": data, "echo": req.Echo})
		}
	}()

	// Wait briefly for both WS links to establish
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if mgr.OnlineCount() >= 2 {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}

	if err := mgr.SendGroup(ctx, []string{"ws-srv"}, "10002", TextSegments("hello group")); err != nil {
		t.Fatalf("ws_server SendGroup failed: %v", err)
	}
	if err := mgr.SendPrivate(ctx, []string{"ws-cli"}, "10001", TextSegments("hello private")); err != nil {
		t.Fatalf("ws_client SendPrivate failed: %v", err)
	}
	if err := mgr.SendGroup(ctx, []string{"http-1"}, "10003", TextSegments("hello http")); err != nil {
		t.Fatalf("http_post SendGroup failed: %v", err)
	}

	// Send signed HTTP POST event
	evBody, _ := json.Marshal(map[string]any{
		"time":            time.Now().Unix(),
		"self_id":         55555,
		"post_type":       "meta_event",
		"meta_event_type": "heartbeat",
	})
	mac := hmac.New(sha1.New, []byte("hmac-key"))
	mac.Write(evBody)
	sig := "sha1=" + hex.EncodeToString(mac.Sum(nil))
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/onebot/v11/http/http-1", bytes.NewReader(evBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Signature", sig)
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("signed http_post failed: resp=%v err=%v", resp, err)
	}
}

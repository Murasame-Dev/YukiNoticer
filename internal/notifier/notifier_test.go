package notifier

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"yukinoticer/internal/db"
)

func TestExternalChannels(t *testing.T) {
	ctx := context.Background()
	reg := NewRegistry(nil, nil, nil, 5*time.Second)

	var lastMethod, lastPath, lastQuery, lastSig, lastContentType string
	var lastHeaders http.Header
	var lastBody []byte
	var allPaths []string
	var allBodies [][]byte

	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastMethod = r.Method
		lastPath = r.URL.Path
		lastQuery = r.URL.RawQuery
		lastSig = r.Header.Get("X-Yuki-Signature")
		lastContentType = r.Header.Get("Content-Type")
		lastHeaders = r.Header.Clone()
		lastBody, _ = io.ReadAll(r.Body)
		allPaths = append(allPaths, r.URL.Path)
		allBodies = append(allBodies, append([]byte(nil), lastBody...))

		w.WriteHeader(http.StatusOK)
		switch r.URL.Path {
		case "/feishu-err":
			_, _ = w.Write([]byte(`{"code":19021,"msg":"sign match fail"}`))
		case "/tg-fail/bot123:ABC/sendMessage":
			_, _ = w.Write([]byte(`{"ok":false,"error_code":400,"description":"chat not found"}`))
		default:
			if strings.Contains(r.URL.Path, "/bot") {
				_, _ = w.Write([]byte(`{"ok":true,"result":{}}`))
			} else {
				_, _ = w.Write([]byte(`{"code":0}`))
			}
		}
	}))
	defer mock.Close()

	// Feishu text + at_all + sign
	if err := reg.SendChannel(ctx, &db.NotificationChannel{
		Name: "fs", Kind: "feishu", WebhookURL: mock.URL + "/feishu", Secret: "s1",
		ExtraJSON: `{"msg_type":"text","at_all":true}`,
	}, "ci", "Build", "hello feishu"); err != nil {
		t.Fatalf("feishu text failed: %v", err)
	}
	var fs map[string]any
	_ = json.Unmarshal(lastBody, &fs)
	if fs["msg_type"] != "text" || fs["sign"] == "" || lastPath != "/feishu" {
		t.Fatalf("unexpected feishu payload: %s", string(lastBody))
	}
	if content, _ := fs["content"].(map[string]any); !strings.Contains(content["text"].(string), `user_id="all"`) {
		t.Fatalf("expected feishu at_all mention, got %v", content)
	}

	// Feishu interactive card
	if err := reg.SendChannel(ctx, &db.NotificationChannel{
		Name: "fs-card", Kind: "feishu", WebhookURL: mock.URL + "/feishu-card",
		ExtraJSON: `{"msg_type":"interactive","card_color":"red","at_all":true}`,
	}, "ci", "Deploy Failed", "boom"); err != nil {
		t.Fatalf("feishu interactive failed: %v", err)
	}
	var fsCard map[string]any
	_ = json.Unmarshal(lastBody, &fsCard)
	if fsCard["msg_type"] != "interactive" {
		t.Fatalf("expected interactive card, got %s", string(lastBody))
	}
	card := fsCard["card"].(map[string]any)
	header := card["header"].(map[string]any)
	if header["template"] != "red" {
		t.Fatalf("expected card color red, got %v", header["template"])
	}

	// Feishu post rich text
	if err := reg.SendChannel(ctx, &db.NotificationChannel{
		Name: "fs-post", Kind: "feishu", WebhookURL: mock.URL + "/feishu-post",
		ExtraJSON: `{"msg_type":"post"}`,
	}, "ci", "Summary", "line1\nline2"); err != nil {
		t.Fatalf("feishu post failed: %v", err)
	}
	var fsPost map[string]any
	_ = json.Unmarshal(lastBody, &fsPost)
	if fsPost["msg_type"] != "post" {
		t.Fatalf("expected post payload, got %s", string(lastBody))
	}

	// Feishu non-zero JSON code on HTTP 200 must error
	if err := reg.SendChannel(ctx, &db.NotificationChannel{
		Name: "fs-err", Kind: "feishu", WebhookURL: mock.URL + "/feishu-err",
	}, "ci", "Title", "Body"); err == nil || !strings.Contains(err.Error(), "19021") {
		t.Fatalf("expected feishu error 19021, got %v", err)
	}

	// Telegram multi-chat via custom API proxy base URL
	allPaths = nil
	allBodies = nil
	if err := reg.SendChannel(ctx, &db.NotificationChannel{
		Name: "tg", Kind: "telegram", WebhookURL: mock.URL, Secret: "123:ABC",
		ExtraJSON: `{"chat_id":"-1001, -1002","parse_mode":"HTML","message_thread_id":42,"disable_notification":true,"disable_web_page_preview":true}`,
	}, "ci", "Title", "<b>hi</b>"); err != nil {
		t.Fatalf("telegram multi-chat failed: %v", err)
	}
	if len(allPaths) != 2 || allPaths[0] != "/bot123:ABC/sendMessage" {
		t.Fatalf("unexpected telegram paths: %v", allPaths)
	}
	var tg1 map[string]any
	_ = json.Unmarshal(allBodies[0], &tg1)
	if tg1["chat_id"] != "-1001" || tg1["parse_mode"] != "HTML" || tg1["message_thread_id"].(float64) != 42 || tg1["disable_notification"] != true {
		t.Fatalf("unexpected telegram body: %s", string(allBodies[0]))
	}

	// Telegram sendPhoto with ImagePNG
	if err := reg.SendChannelMessage(ctx, &db.NotificationChannel{
		Name: "tg-photo", Kind: "telegram", WebhookURL: mock.URL + "/bot123:ABC/sendMessage",
		ExtraJSON: `{"chat_id":"-1009","parse_mode":"HTML"}`,
	}, ChannelMessage{
		RouteCode: "ci", Title: "Card", Text: "caption text", ImagePNG: []byte("\x89PNG\r\n\x1a\nfake"),
	}); err != nil {
		t.Fatalf("telegram sendPhoto failed: %v", err)
	}
	if lastPath != "/bot123:ABC/sendPhoto" || !strings.HasPrefix(lastContentType, "multipart/form-data;") {
		t.Fatalf("expected multipart sendPhoto, got path=%s ct=%s", lastPath, lastContentType)
	}
	if !strings.Contains(string(lastBody), "card.png") || !strings.Contains(string(lastBody), "caption text") {
		t.Fatalf("expected photo upload fields in multipart body")
	}

	// Telegram ok:false must error
	if err := reg.SendChannel(ctx, &db.NotificationChannel{
		Name: "tg-fail", Kind: "telegram", WebhookURL: mock.URL + "/tg-fail", Secret: "123:ABC",
		ExtraJSON: `{"chat_id":"-999"}`,
	}, "ci", "Title", "Body"); err == nil || !strings.Contains(err.Error(), "chat not found") {
		t.Fatalf("expected telegram ok:false error, got %v", err)
	}

	// DingTalk
	if err := reg.SendChannel(ctx, &db.NotificationChannel{
		Name: "dt", Kind: "dingtalk", WebhookURL: mock.URL + "/ding", Secret: "s2",
	}, "ci", "Build", "hello ding"); err != nil {
		t.Fatalf("dingtalk failed: %v", err)
	}
	if !strings.Contains(lastQuery, "timestamp=") || !strings.Contains(lastQuery, "sign=") {
		t.Fatalf("expected dingtalk query sign, got %q", lastQuery)
	}

	// WeCom, Discord, Bark
	for _, kind := range []string{"wecom", "discord", "bark"} {
		if err := reg.SendChannel(ctx, &db.NotificationChannel{
			Name: kind, Kind: kind, WebhookURL: mock.URL + "/" + kind,
		}, "ci", "Title", "Body"); err != nil {
			t.Fatalf("%s failed: %v", kind, err)
		}
	}

	// Generic default JSON includes payload + HMAC-SHA256
	if err := reg.SendChannelMessage(ctx, &db.NotificationChannel{
		Name: "gen", Kind: "generic", WebhookURL: mock.URL + "/generic", Secret: "gen-sec",
	}, ChannelMessage{
		RouteCode: "ci", Title: "Title", Text: "Body", Payload: map[string]any{"env": "prod"},
	}); err != nil {
		t.Fatalf("generic failed: %v", err)
	}
	mac := hmac.New(sha256.New, []byte("gen-sec"))
	mac.Write(lastBody)
	expectedSig := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if lastSig != expectedSig {
		t.Fatalf("generic hmac mismatch: got %q want %q", lastSig, expectedSig)
	}
	var genBody map[string]any
	_ = json.Unmarshal(lastBody, &genBody)
	if p, ok := genBody["payload"].(map[string]any); !ok || p["env"] != "prod" {
		t.Fatalf("expected forwarded payload in generic body, got %s", string(lastBody))
	}

	// Generic custom PUT method, headers, signature header, body_template
	if err := reg.SendChannelMessage(ctx, &db.NotificationChannel{
		Name: "gen-custom", Kind: "generic", WebhookURL: mock.URL + "/generic-custom", Secret: "sec-x",
		ExtraJSON: `{"method":"PUT","signature_header":"X-Custom-Sig","headers":{"X-Env":"staging"},"body_template":"{\"t\":{{json .Title}},\"p\":{{json .Payload}}}"}`,
	}, ChannelMessage{
		RouteCode: "ci", Title: "Deploy", Text: "Done", Payload: map[string]any{"svc": "api"},
	}); err != nil {
		t.Fatalf("generic custom failed: %v", err)
	}
	if lastMethod != http.MethodPut || lastHeaders.Get("X-Env") != "staging" {
		t.Fatalf("expected PUT with X-Env=staging, got method=%s header=%s", lastMethod, lastHeaders.Get("X-Env"))
	}
	mac2 := hmac.New(sha256.New, []byte("sec-x"))
	mac2.Write(lastBody)
	expectedSig2 := "sha256=" + hex.EncodeToString(mac2.Sum(nil))
	if lastHeaders.Get("X-Custom-Sig") != expectedSig2 {
		t.Fatalf("custom signature mismatch: got %q want %q", lastHeaders.Get("X-Custom-Sig"), expectedSig2)
	}
	var tmplOut map[string]any
	if err := json.Unmarshal(lastBody, &tmplOut); err != nil || tmplOut["t"] != "Deploy" {
		t.Fatalf("unexpected generic template output: %s (err=%v)", string(lastBody), err)
	}
}

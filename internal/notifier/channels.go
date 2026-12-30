package notifier

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"text/template"
	"time"
	"unicode/utf8"

	"yukinoticer/internal/db"
)

type feishuExtra struct {
	MsgType   string `json:"msg_type"`
	CardColor string `json:"card_color"`
	AtAll     bool   `json:"at_all"`
}

type telegramExtra struct {
	ChatID                string   `json:"chat_id"`
	ChatIDs               []string `json:"chat_ids"`
	ParseMode             string   `json:"parse_mode"`
	MessageThreadID       int64    `json:"message_thread_id"`
	DisableNotification   bool     `json:"disable_notification"`
	DisableWebPagePreview bool     `json:"disable_web_page_preview"`
}

type genericExtra struct {
	Method             string            `json:"method"`
	ContentType        string            `json:"content_type"`
	Headers            map[string]string `json:"headers"`
	SignatureHeader    string            `json:"signature_header"`
	BodyTemplate       string            `json:"body_template"`
	TimeoutSec         int               `json:"timeout_sec"`
	InsecureSkipVerify bool              `json:"insecure_skip_verify"`
}

type genericTemplateData struct {
	RouteCode   string
	Title       string
	Text        string
	Payload     map[string]any
	Timestamp   string
	HasImage    bool
	ImageBase64 string
}

func (r *Registry) SendChannel(ctx context.Context, ch *db.NotificationChannel, routeCode, title, text string) error {
	return r.SendChannelMessage(ctx, ch, ChannelMessage{
		RouteCode: routeCode,
		Title:     title,
		Text:      text,
	})
}

func (r *Registry) SendChannelMessage(ctx context.Context, ch *db.NotificationChannel, msg ChannelMessage) error {
	title := strings.TrimSpace(msg.Title)
	if title == "" {
		title = "YukiNoticer"
		if msg.RouteCode != "" {
			title = fmt.Sprintf("YukiNoticer [%s]", msg.RouteCode)
		}
	}
	msg.Title = title

	switch strings.ToLower(strings.TrimSpace(ch.Kind)) {
	case "feishu":
		return r.sendFeishu(ctx, ch, msg)
	case "telegram":
		return r.sendTelegram(ctx, ch, msg)
	case "generic":
		return r.sendGeneric(ctx, ch, msg)
	case "dingtalk":
		targetURL := strings.TrimSpace(ch.WebhookURL)
		if targetURL == "" {
			return errors.New("channel webhook_url is empty")
		}
		if ch.Secret != "" {
			tsMs := strconv.FormatInt(time.Now().UnixMilli(), 10)
			sig := signDingTalk(tsMs, ch.Secret)
			u, err := url.Parse(targetURL)
			if err != nil {
				return err
			}
			q := u.Query()
			q.Set("timestamp", tsMs)
			q.Set("sign", sig)
			u.RawQuery = q.Encode()
			targetURL = u.String()
		}
		payload := map[string]any{
			"msgtype": "text",
			"text":    map[string]string{"content": msg.Text},
		}
		_, err := r.postJSON(ctx, r.httpClient, http.MethodPost, targetURL, payload, nil)
		return err

	case "wecom":
		targetURL := strings.TrimSpace(ch.WebhookURL)
		if targetURL == "" {
			return errors.New("channel webhook_url is empty")
		}
		payload := map[string]any{
			"msgtype": "text",
			"text":    map[string]string{"content": msg.Text},
		}
		_, err := r.postJSON(ctx, r.httpClient, http.MethodPost, targetURL, payload, nil)
		return err

	case "discord":
		targetURL := strings.TrimSpace(ch.WebhookURL)
		if targetURL == "" {
			return errors.New("channel webhook_url is empty")
		}
		payload := map[string]any{
			"content": msg.Text,
		}
		_, err := r.postJSON(ctx, r.httpClient, http.MethodPost, targetURL, payload, nil)
		return err

	case "bark":
		targetURL := strings.TrimSpace(ch.WebhookURL)
		if targetURL == "" {
			return errors.New("channel webhook_url is empty")
		}
		payload := map[string]any{
			"title": msg.Title,
			"body":  msg.Text,
		}
		_, err := r.postJSON(ctx, r.httpClient, http.MethodPost, targetURL, payload, nil)
		return err

	default:
		return fmt.Errorf("unsupported notification channel kind %q", ch.Kind)
	}
}

func (r *Registry) sendFeishu(ctx context.Context, ch *db.NotificationChannel, msg ChannelMessage) error {
	targetURL := strings.TrimSpace(ch.WebhookURL)
	if targetURL == "" {
		return errors.New("feishu webhook_url is empty")
	}

	var extra feishuExtra
	if strings.TrimSpace(ch.ExtraJSON) != "" {
		_ = json.Unmarshal([]byte(ch.ExtraJSON), &extra)
	}

	msgType := strings.ToLower(strings.TrimSpace(extra.MsgType))
	if msgType == "" {
		msgType = "text"
	}

	var body map[string]any
	switch msgType {
	case "interactive":
		color := strings.TrimSpace(extra.CardColor)
		if color == "" {
			color = "blue"
		}
		contentText := msg.Text
		if extra.AtAll {
			contentText = "<at id=all></at>\n" + contentText
		}
		body = map[string]any{
			"msg_type": "interactive",
			"card": map[string]any{
				"config": map[string]any{
					"wide_screen_mode": true,
				},
				"header": map[string]any{
					"template": color,
					"title": map[string]any{
						"tag":     "plain_text",
						"content": msg.Title,
					},
				},
				"elements": []map[string]any{
					{
						"tag": "div",
						"text": map[string]any{
							"tag":     "lark_md",
							"content": contentText,
						},
					},
				},
			},
		}

	case "post":
		var paragraphs [][]map[string]any
		if extra.AtAll {
			paragraphs = append(paragraphs, []map[string]any{
				{"tag": "at", "user_id": "all"},
			})
		}
		lines := strings.Split(msg.Text, "\n")
		for _, line := range lines {
			paragraphs = append(paragraphs, []map[string]any{
				{"tag": "text", "text": line},
			})
		}
		body = map[string]any{
			"msg_type": "post",
			"content": map[string]any{
				"post": map[string]any{
					"zh_cn": map[string]any{
						"title":   msg.Title,
						"content": paragraphs,
					},
				},
			},
		}

	default:
		contentText := msg.Text
		if extra.AtAll {
			contentText = `<at user_id="all">所有人</at> ` + contentText
		}
		body = map[string]any{
			"msg_type": "text",
			"content":  map[string]string{"text": contentText},
		}
	}

	if ch.Secret != "" {
		ts := strconv.FormatInt(time.Now().Unix(), 10)
		body["timestamp"] = ts
		body["sign"] = signFeishu(ts, ch.Secret)
	}

	respBody, err := r.postJSON(ctx, r.httpClient, http.MethodPost, targetURL, body, nil)
	if err != nil {
		return err
	}

	var fsResp struct {
		Code          int    `json:"code"`
		Msg           string `json:"msg"`
		StatusCode    int    `json:"StatusCode"`
		StatusMessage string `json:"StatusMessage"`
	}
	if err := json.Unmarshal(respBody, &fsResp); err == nil {
		if fsResp.Code != 0 {
			return fmt.Errorf("feishu api error %d: %s", fsResp.Code, fsResp.Msg)
		}
		if fsResp.StatusCode != 0 {
			return fmt.Errorf("feishu api error %d: %s", fsResp.StatusCode, fsResp.StatusMessage)
		}
	}
	return nil
}

func (r *Registry) sendTelegram(ctx context.Context, ch *db.NotificationChannel, msg ChannelMessage) error {
	var extra telegramExtra
	if strings.TrimSpace(ch.ExtraJSON) != "" {
		_ = json.Unmarshal([]byte(ch.ExtraJSON), &extra)
	}

	chatIDs := collectChatIDs(extra.ChatID, extra.ChatIDs)
	urlHasChatID := strings.Contains(strings.ToLower(ch.WebhookURL), "chat_id=")
	if len(chatIDs) == 0 && !urlHasChatID {
		return errors.New("telegram chat_id is required")
	}
	if len(chatIDs) == 0 {
		chatIDs = []string{""}
	}

	method := "sendMessage"
	if len(msg.ImagePNG) > 0 {
		method = "sendPhoto"
	}
	targetURL, err := resolveTelegramURL(ch.WebhookURL, ch.Secret, method)
	if err != nil {
		return err
	}

	var errs []string
	for _, cid := range chatIDs {
		var respBody []byte
		if len(msg.ImagePNG) > 0 {
			respBody, err = r.sendTelegramPhoto(ctx, targetURL, cid, msg, extra)
		} else {
			payload := map[string]any{
				"text": msg.Text,
			}
			if cid != "" {
				payload["chat_id"] = cid
			}
			if pm := strings.TrimSpace(extra.ParseMode); pm != "" {
				payload["parse_mode"] = pm
			}
			if extra.MessageThreadID > 0 {
				payload["message_thread_id"] = extra.MessageThreadID
			}
			if extra.DisableNotification {
				payload["disable_notification"] = true
			}
			if extra.DisableWebPagePreview {
				payload["disable_web_page_preview"] = true
			}
			respBody, err = r.postJSON(ctx, r.httpClient, http.MethodPost, targetURL, payload, nil)
		}
		if err != nil {
			errs = append(errs, fmt.Sprintf("chat %s: %v", cid, err))
			continue
		}
		if tgErr := checkTelegramResponse(respBody); tgErr != nil {
			errs = append(errs, fmt.Sprintf("chat %s: %v", cid, tgErr))
		}
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

func (r *Registry) sendTelegramPhoto(ctx context.Context, targetURL, chatID string, msg ChannelMessage, extra telegramExtra) ([]byte, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)

	if chatID != "" {
		_ = mw.WriteField("chat_id", chatID)
	}
	caption := msg.Text
	if utf8.RuneCountInString(caption) > 1024 {
		caption = msg.Title
	}
	if caption != "" {
		_ = mw.WriteField("caption", caption)
	}
	if pm := strings.TrimSpace(extra.ParseMode); pm != "" {
		_ = mw.WriteField("parse_mode", pm)
	}
	if extra.MessageThreadID > 0 {
		_ = mw.WriteField("message_thread_id", strconv.FormatInt(extra.MessageThreadID, 10))
	}
	if extra.DisableNotification {
		_ = mw.WriteField("disable_notification", "true")
	}
	fw, err := mw.CreateFormFile("photo", "card.png")
	if err != nil {
		return nil, err
	}
	if _, err := fw.Write(msg.ImagePNG); err != nil {
		return nil, err
	}
	if err := mw.Close(); err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, &buf)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())

	resp, err := r.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return respBody, fmt.Errorf("http %d: %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
	}
	return respBody, nil
}

func checkTelegramResponse(respBody []byte) error {
	var tgResp struct {
		OK          *bool  `json:"ok"`
		ErrorCode   int    `json:"error_code"`
		Description string `json:"description"`
	}
	if err := json.Unmarshal(respBody, &tgResp); err == nil && tgResp.OK != nil && !*tgResp.OK {
		return fmt.Errorf("telegram api error %d: %s", tgResp.ErrorCode, tgResp.Description)
	}
	return nil
}

func resolveTelegramURL(webhookURL, secret, method string) (string, error) {
	base := strings.TrimRight(strings.TrimSpace(webhookURL), "/")
	sec := strings.TrimSpace(secret)
	if base == "" {
		if sec == "" {
			return "", errors.New("telegram bot token (secret) or webhook_url is required")
		}
		return fmt.Sprintf("https://api.telegram.org/bot%s/%s", sec, method), nil
	}

	lower := strings.ToLower(base)
	if strings.HasSuffix(lower, "/sendmessage") || strings.HasSuffix(lower, "/sendphoto") {
		idx := strings.LastIndex(base, "/")
		if method == "sendPhoto" && strings.HasSuffix(lower, "/sendmessage") {
			return base[:idx] + "/sendPhoto", nil
		}
		return base, nil
	}
	if strings.Contains(lower, "/bot") {
		return base + "/" + method, nil
	}
	if sec == "" {
		return "", errors.New("telegram bot token (secret) is required when using custom API base URL")
	}
	return fmt.Sprintf("%s/bot%s/%s", base, sec, method), nil
}

func collectChatIDs(raw string, list []string) []string {
	seen := make(map[string]bool)
	var out []string
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			return
		}
		seen[s] = true
		out = append(out, s)
	}
	if raw != "" {
		replacer := strings.NewReplacer("，", ",", "\n", ",", "\r", ",")
		for _, part := range strings.Split(replacer.Replace(raw), ",") {
			add(part)
		}
	}
	for _, item := range list {
		add(item)
	}
	return out
}

func (r *Registry) sendGeneric(ctx context.Context, ch *db.NotificationChannel, msg ChannelMessage) error {
	targetURL := strings.TrimSpace(ch.WebhookURL)
	if targetURL == "" {
		return errors.New("channel webhook_url is empty")
	}

	var extra genericExtra
	if strings.TrimSpace(ch.ExtraJSON) != "" {
		_ = json.Unmarshal([]byte(ch.ExtraJSON), &extra)
	}

	method := strings.ToUpper(strings.TrimSpace(extra.Method))
	if method == "" {
		method = http.MethodPost
	}
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch:
	default:
		return fmt.Errorf("unsupported generic webhook method %q", method)
	}

	ts := time.Now().UTC().Format(time.RFC3339)
	imgB64 := ""
	if len(msg.ImagePNG) > 0 {
		imgB64 = base64.StdEncoding.EncodeToString(msg.ImagePNG)
	}

	var raw []byte
	var err error
	if tmplStr := strings.TrimSpace(extra.BodyTemplate); tmplStr != "" {
		tmpl, err := template.New("generic").Funcs(template.FuncMap{
			"json": func(v any) string {
				b, _ := json.Marshal(v)
				return string(b)
			},
			"upper": strings.ToUpper,
			"lower": strings.ToLower,
			"trim":  strings.TrimSpace,
			"default": func(def, val any) any {
				if val == nil {
					return def
				}
				if s, ok := val.(string); ok && s == "" {
					return def
				}
				return val
			},
		}).Parse(tmplStr)
		if err != nil {
			return fmt.Errorf("invalid generic body_template: %w", err)
		}
		var buf bytes.Buffer
		data := genericTemplateData{
			RouteCode:   msg.RouteCode,
			Title:       msg.Title,
			Text:        msg.Text,
			Payload:     msg.Payload,
			Timestamp:   ts,
			HasImage:    len(msg.ImagePNG) > 0,
			ImageBase64: imgB64,
		}
		if err := tmpl.Execute(&buf, data); err != nil {
			return fmt.Errorf("generic body_template execution failed: %w", err)
		}
		raw = buf.Bytes()
	} else {
		body := map[string]any{
			"route_code": msg.RouteCode,
			"title":      msg.Title,
			"text":       msg.Text,
			"timestamp":  ts,
		}
		if msg.Payload != nil {
			body["payload"] = msg.Payload
		}
		if imgB64 != "" {
			body["image_base64"] = imgB64
		}
		raw, err = json.Marshal(body)
		if err != nil {
			return err
		}
	}

	contentType := strings.TrimSpace(extra.ContentType)
	if contentType == "" {
		contentType = "application/json"
	}
	headers := map[string]string{"Content-Type": contentType}
	for k, v := range extra.Headers {
		k = strings.TrimSpace(k)
		if k != "" {
			headers[k] = v
		}
	}
	if ch.Secret != "" {
		sigHeader := strings.TrimSpace(extra.SignatureHeader)
		if sigHeader == "" {
			sigHeader = "X-Yuki-Signature"
		}
		mac := hmac.New(sha256.New, []byte(ch.Secret))
		mac.Write(raw)
		headers[sigHeader] = "sha256=" + hex.EncodeToString(mac.Sum(nil))
	}

	client := r.scopedHTTPClient(extra.TimeoutSec, extra.InsecureSkipVerify)
	_, err = r.doRequest(ctx, client, method, targetURL, raw, headers)
	return err
}

func (r *Registry) scopedHTTPClient(timeoutSec int, insecureSkipVerify bool) *http.Client {
	if timeoutSec <= 0 && !insecureSkipVerify {
		return r.httpClient
	}
	timeout := r.httpClient.Timeout
	if timeoutSec > 0 {
		if timeoutSec > 120 {
			timeoutSec = 120
		}
		timeout = time.Duration(timeoutSec) * time.Second
	}
	client := &http.Client{Timeout: timeout}
	if insecureSkipVerify {
		client.Transport = &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		}
	}
	return client
}

func (r *Registry) postJSON(ctx context.Context, client *http.Client, method, targetURL string, payload any, headers map[string]string) ([]byte, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	merged := map[string]string{"Content-Type": "application/json"}
	for k, v := range headers {
		merged[k] = v
	}
	return r.doRequest(ctx, client, method, targetURL, raw, merged)
}

func (r *Registry) doRequest(ctx context.Context, client *http.Client, method, targetURL string, raw []byte, headers map[string]string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, targetURL, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return respBody, fmt.Errorf("http %d: %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
	}
	return respBody, nil
}

func signFeishu(timestamp, secret string) string {
	stringToSign := timestamp + "\n" + secret
	mac := hmac.New(sha256.New, []byte(stringToSign))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func signDingTalk(timestampMs, secret string) string {
	stringToSign := timestampMs + "\n" + secret
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(stringToSign))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

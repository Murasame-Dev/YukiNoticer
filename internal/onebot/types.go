package onebot

import (
	"encoding/base64"
	"encoding/json"
	"time"
)

const (
	ModeWSServer = "ws_server"
	ModeWSClient = "ws_client"
	ModeHTTPPost = "http_post"
)

type ActionRequest struct {
	Action string `json:"action"`
	Params any    `json:"params"`
	Echo   string `json:"echo,omitempty"`
}

type ActionResponse struct {
	Status  string          `json:"status"`
	RetCode int             `json:"retcode"`
	Data    json.RawMessage `json:"data"`
	Message string          `json:"message,omitempty"`
	Wording string          `json:"wording,omitempty"`
	Echo    any             `json:"echo,omitempty"`
}

func (r ActionResponse) IsOK() bool {
	return r.RetCode == 0 || r.Status == "ok" || r.Status == "async"
}

type Segment struct {
	Type string         `json:"type"`
	Data map[string]any `json:"data"`
}

func TextSegments(text string) []Segment {
	return []Segment{
		{
			Type: "text",
			Data: map[string]any{"text": text},
		},
	}
}

func ImageBase64Segments(pngBytes []byte) []Segment {
	return []Segment{
		{
			Type: "image",
			Data: map[string]any{"file": "base64://" + base64.StdEncoding.EncodeToString(pngBytes)},
		},
	}
}

type Event struct {
	Time          int64          `json:"time"`
	SelfID        int64          `json:"self_id"`
	PostType      string         `json:"post_type"`
	MetaEventType string         `json:"meta_event_type,omitempty"`
	SubType       string         `json:"sub_type,omitempty"`
	MessageType   string         `json:"message_type,omitempty"`
	NoticeType    string         `json:"notice_type,omitempty"`
	RequestType   string         `json:"request_type,omitempty"`
	Status        map[string]any `json:"status,omitempty"`
	Interval      int64          `json:"interval,omitempty"`
	Raw           string         `json:"-"`
}

type EventSummary struct {
	Time     time.Time `json:"time"`
	PostType string    `json:"post_type"`
	SubType  string    `json:"sub_type,omitempty"`
	SelfID   string    `json:"self_id,omitempty"`
	Summary  string    `json:"summary"`
}

type ConnectionRuntimeStatus struct {
	ID                string         `json:"id"`
	Name              string         `json:"name"`
	Mode              string         `json:"mode"`
	Enabled           bool           `json:"enabled"`
	Endpoint          string         `json:"endpoint"`
	HasAccessToken    bool           `json:"has_access_token"`
	HasSecret         bool           `json:"has_secret"`
	IsDefault         bool           `json:"is_default"`
	WorkspaceID       string         `json:"workspace_id"`
	HeartbeatInterval int            `json:"heartbeat_interval"`
	ReconnectInterval int            `json:"reconnect_interval"`
	Connected         bool           `json:"connected"`
	ActiveClients     int            `json:"active_clients"`
	SelfID            string         `json:"self_id"`
	Nickname          string         `json:"nickname"`
	LastHeartbeat     *time.Time     `json:"last_heartbeat"`
	LastError         string         `json:"last_error"`
	RecentEvents      []EventSummary `json:"recent_events"`
	CallbackPath      string         `json:"callback_path,omitempty"`
	CreatedAt         time.Time      `json:"created_at"`
	UpdatedAt         time.Time      `json:"updated_at"`
}

type ProbeResult struct {
	Connected  bool            `json:"connected"`
	LoginInfo  json.RawMessage `json:"login_info,omitempty"`
	Status     json.RawMessage `json:"status,omitempty"`
	Version    json.RawMessage `json:"version_info,omitempty"`
	Error      string          `json:"error,omitempty"`
	LatencyMs  int64           `json:"latency_ms"`
}

type eventRing struct {
	items []EventSummary
	max   int
}

func newEventRing(max int) *eventRing {
	return &eventRing{max: max, items: make([]EventSummary, 0, max)}
}

func (er *eventRing) push(ev EventSummary) {
	if len(er.items) >= er.max {
		copy(er.items, er.items[1:])
		er.items[len(er.items)-1] = ev
	} else {
		er.items = append(er.items, ev)
	}
}

func (er *eventRing) snapshot() []EventSummary {
	out := make([]EventSummary, len(er.items))
	// newest first
	for i := range er.items {
		out[i] = er.items[len(er.items)-1-i]
	}
	return out
}

package onebot

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type wsSession struct {
	conn       *websocket.Conn
	writeMu    sync.Mutex
	selfID     string
	role       string
	remoteAddr string

	pendingMu sync.Mutex
	pending   map[string]chan ActionResponse

	onEvent func(ev EventSummary, selfID string)
	onClose func()
}

func newWSSession(conn *websocket.Conn, selfID, role, remoteAddr string, onEvent func(EventSummary, string), onClose func()) *wsSession {
	return &wsSession{
		conn:       conn,
		selfID:     selfID,
		role:       role,
		remoteAddr: remoteAddr,
		pending:    make(map[string]chan ActionResponse),
		onEvent:    onEvent,
		onClose:    onClose,
	}
}

func (s *wsSession) sendJSON(v any) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_ = s.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return s.conn.WriteJSON(v)
}

func (s *wsSession) callAction(ctx context.Context, action string, params any) (ActionResponse, error) {
	echoBytes := make([]byte, 8)
	_, _ = rand.Read(echoBytes)
	echo := "yn-" + hex.EncodeToString(echoBytes)

	ch := make(chan ActionResponse, 1)
	s.pendingMu.Lock()
	s.pending[echo] = ch
	s.pendingMu.Unlock()

	defer func() {
		s.pendingMu.Lock()
		delete(s.pending, echo)
		s.pendingMu.Unlock()
	}()

	req := ActionRequest{
		Action: action,
		Params: params,
		Echo:   echo,
	}
	if err := s.sendJSON(req); err != nil {
		return ActionResponse{}, err
	}

	select {
	case resp := <-ch:
		if !resp.IsOK() {
			msg := resp.Wording
			if msg == "" {
				msg = resp.Message
			}
			if msg == "" {
				msg = fmt.Sprintf("retcode=%d status=%s", resp.RetCode, resp.Status)
			}
			return resp, errors.New(msg)
		}
		return resp, nil
	case <-ctx.Done():
		return ActionResponse{}, ctx.Err()
	}
}

func (s *wsSession) readLoop() {
	defer func() {
		s.pendingMu.Lock()
		for k, ch := range s.pending {
			close(ch)
			delete(s.pending, k)
		}
		s.pendingMu.Unlock()
		_ = s.conn.Close()
		if s.onClose != nil {
			s.onClose()
		}
	}()

	for {
		_, data, err := s.conn.ReadMessage()
		if err != nil {
			return
		}

		// Try decoding as ActionResponse (echo present)
		var probe struct {
			Echo     any    `json:"echo"`
			PostType string `json:"post_type"`
		}
		if err := json.Unmarshal(data, &probe); err != nil {
			continue
		}

		if probe.Echo != nil {
			echoStr := echoToString(probe.Echo)
			if echoStr != "" {
				var resp ActionResponse
				if err := json.Unmarshal(data, &resp); err == nil {
					s.pendingMu.Lock()
					ch, ok := s.pending[echoStr]
					s.pendingMu.Unlock()
					if ok {
						select {
						case ch <- resp:
						default:
						}
						continue
					}
				}
			}
		}

		if probe.PostType != "" && s.onEvent != nil {
			var ev Event
			if err := json.Unmarshal(data, &ev); err == nil {
				selfID := ""
				if ev.SelfID > 0 {
					selfID = strconv.FormatInt(ev.SelfID, 10)
				}
				summary := ev.PostType
				if ev.MetaEventType != "" {
					summary += "." + ev.MetaEventType
				} else if ev.MessageType != "" {
					summary += "." + ev.MessageType
				} else if ev.NoticeType != "" {
					summary += "." + ev.NoticeType
				} else if ev.RequestType != "" {
					summary += "." + ev.RequestType
				}
				if ev.SubType != "" {
					summary += "/" + ev.SubType
				}
				s.onEvent(EventSummary{
					Time:     time.Now().UTC(),
					PostType: ev.PostType,
					SubType:  ev.SubType,
					SelfID:   selfID,
					Summary:  summary,
				}, selfID)
			}
		}
	}
}

func echoToString(v any) string {
	switch e := v.(type) {
	case string:
		return strings.TrimSpace(e)
	case float64:
		return strconv.FormatInt(int64(e), 10)
	case json.Number:
		return e.String()
	default:
		return ""
	}
}

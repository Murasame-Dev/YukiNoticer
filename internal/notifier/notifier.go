package notifier

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"yukinoticer/internal/db"
	"yukinoticer/internal/metrics"
	"yukinoticer/internal/onebot"
)

type Message struct {
	RouteCode       string
	Title           string
	Text            string
	ImagePNG        []byte
	Payload         map[string]any
	Users           []string
	Groups          []string
	OneBotConnIDs   []string
	ExtraChannelIDs []string
}

type ChannelMessage struct {
	RouteCode string
	Title     string
	Text      string
	ImagePNG  []byte
	Payload   map[string]any
}

type Result struct {
	TotalTargets  int
	FailedTargets int
	FirstError    string
}

type Sender interface {
	Send(ctx context.Context, msg Message) (sent int, failed int, firstErr string)
}

type Registry struct {
	store      *db.Store
	onebot     *onebot.Manager
	metrics    *metrics.Collector
	httpClient *http.Client
}

func NewRegistry(store *db.Store, ob *onebot.Manager, m *metrics.Collector, timeout time.Duration) *Registry {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &Registry{
		store:      store,
		onebot:     ob,
		metrics:    m,
		httpClient: &http.Client{Timeout: timeout},
	}
}

func (r *Registry) Dispatch(ctx context.Context, msg Message) Result {
	res := Result{}

	var segments []onebot.Segment
	if len(msg.ImagePNG) > 0 {
		segments = onebot.ImageBase64Segments(msg.ImagePNG)
	} else {
		segments = onebot.TextSegments(msg.Text)
	}

	// 1. OneBot v11 targets (private users + groups)
	for _, uid := range msg.Users {
		res.TotalTargets++
		if err := r.onebot.SendPrivate(ctx, msg.OneBotConnIDs, uid, segments); err != nil {
			res.FailedTargets++
			if res.FirstError == "" {
				res.FirstError = fmt.Sprintf("user %s: %v", uid, err)
			}
			r.record("onebot", "error")
		} else {
			r.record("onebot", "ok")
		}
	}
	for _, gid := range msg.Groups {
		res.TotalTargets++
		if err := r.onebot.SendGroup(ctx, msg.OneBotConnIDs, gid, segments); err != nil {
			res.FailedTargets++
			if res.FirstError == "" {
				res.FirstError = fmt.Sprintf("group %s: %v", gid, err)
			}
			r.record("onebot", "error")
		} else {
			r.record("onebot", "ok")
		}
	}

	// 2. External notification channels
	for _, cid := range msg.ExtraChannelIDs {
		ch, err := r.store.GetNotificationChannel(ctx, cid)
		if err != nil {
			res.TotalTargets++
			res.FailedTargets++
			if res.FirstError == "" {
				res.FirstError = fmt.Sprintf("channel %s: %v", cid, err)
			}
			r.record("external", "error")
			continue
		}
		if !ch.Enabled {
			continue
		}
		res.TotalTargets++
		if err := r.SendChannelMessage(ctx, ch, ChannelMessage{
			RouteCode: msg.RouteCode,
			Title:     msg.Title,
			Text:      msg.Text,
			ImagePNG:  msg.ImagePNG,
			Payload:   msg.Payload,
		}); err != nil {
			res.FailedTargets++
			if res.FirstError == "" {
				res.FirstError = fmt.Sprintf("channel %s (%s): %v", ch.Name, ch.Kind, err)
			}
			r.record(ch.Kind, "error")
		} else {
			r.record(ch.Kind, "ok")
		}
	}

	return res
}

func (r *Registry) record(channel, result string) {
	if r.metrics != nil {
		r.metrics.RecordDeliveryAttempt(channel, result)
	}
}

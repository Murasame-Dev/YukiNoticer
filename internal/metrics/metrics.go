package metrics

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
)

var defaultBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5}

type reqKey struct {
	route  string
	status string
}

type delivKey struct {
	channel string
	result  string
}

// Collector provides lightweight pure-Go Prometheus text exposition metrics.
type Collector struct {
	mu          sync.Mutex
	requests    map[reqKey]uint64
	deliveries  map[delivKey]uint64
	histBuckets []uint64
	histCount   uint64
	histSum     float64

	queueDepth atomic.Int64

	deadLetterFn      func() int64
	onebotOnlineFn    func() int64
	activeListenersFn func() int64
}

func NewCollector() *Collector {
	return &Collector{
		requests:    make(map[reqKey]uint64),
		deliveries:  make(map[delivKey]uint64),
		histBuckets: make([]uint64, len(defaultBuckets)),
	}
}

func (c *Collector) SetCallbacks(deadLetter, onebotOnline, activeListeners func() int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.deadLetterFn = deadLetter
	c.onebotOnlineFn = onebotOnline
	c.activeListenersFn = activeListeners
}

func (c *Collector) RecordWebhookRequest(route, status string, durationSec float64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.requests[reqKey{route: route, status: status}]++
	c.histCount++
	c.histSum += durationSec
	for i, bound := range defaultBuckets {
		if durationSec <= bound {
			c.histBuckets[i]++
		}
	}
}

func (c *Collector) RecordDeliveryAttempt(channel, result string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.deliveries[delivKey{channel: channel, result: result}]++
}

func (c *Collector) SetQueueDepth(n int64) {
	c.queueDepth.Store(n)
}

func (c *Collector) IncQueueDepth(delta int64) {
	c.queueDepth.Add(delta)
}

func (c *Collector) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	var b strings.Builder

	c.mu.Lock()
	reqKeys := make([]reqKey, 0, len(c.requests))
	for k := range c.requests {
		reqKeys = append(reqKeys, k)
	}
	sort.Slice(reqKeys, func(i, j int) bool {
		if reqKeys[i].route != reqKeys[j].route {
			return reqKeys[i].route < reqKeys[j].route
		}
		return reqKeys[i].status < reqKeys[j].status
	})
	b.WriteString("# HELP yukinoticer_webhook_requests_total Total webhook requests handled.\n")
	b.WriteString("# TYPE yukinoticer_webhook_requests_total counter\n")
	for _, k := range reqKeys {
		fmt.Fprintf(&b, "yukinoticer_webhook_requests_total{route=%q,status=%q} %d\n", k.route, k.status, c.requests[k])
	}

	b.WriteString("# HELP yukinoticer_webhook_duration_seconds Webhook ingestion latency in seconds.\n")
	b.WriteString("# TYPE yukinoticer_webhook_duration_seconds histogram\n")
	for i, bound := range defaultBuckets {
		fmt.Fprintf(&b, "yukinoticer_webhook_duration_seconds_bucket{le=\"%g\"} %d\n", bound, c.histBuckets[i])
	}
	fmt.Fprintf(&b, "yukinoticer_webhook_duration_seconds_bucket{le=\"+Inf\"} %d\n", c.histCount)
	fmt.Fprintf(&b, "yukinoticer_webhook_duration_seconds_sum %g\n", c.histSum)
	fmt.Fprintf(&b, "yukinoticer_webhook_duration_seconds_count %d\n", c.histCount)

	delKeys := make([]delivKey, 0, len(c.deliveries))
	for k := range c.deliveries {
		delKeys = append(delKeys, k)
	}
	sort.Slice(delKeys, func(i, j int) bool {
		if delKeys[i].channel != delKeys[j].channel {
			return delKeys[i].channel < delKeys[j].channel
		}
		return delKeys[i].result < delKeys[j].result
	})
	b.WriteString("# HELP yukinoticer_delivery_attempts_total Total outbound delivery attempts.\n")
	b.WriteString("# TYPE yukinoticer_delivery_attempts_total counter\n")
	for _, k := range delKeys {
		fmt.Fprintf(&b, "yukinoticer_delivery_attempts_total{channel=%q,result=%q} %d\n", k.channel, k.result, c.deliveries[k])
	}

	dlFn := c.deadLetterFn
	obFn := c.onebotOnlineFn
	lnFn := c.activeListenersFn
	c.mu.Unlock()

	b.WriteString("# HELP yukinoticer_delivery_queue_depth Current in-flight/pending queue depth.\n")
	b.WriteString("# TYPE yukinoticer_delivery_queue_depth gauge\n")
	fmt.Fprintf(&b, "yukinoticer_delivery_queue_depth %d\n", c.queueDepth.Load())

	if dlFn != nil {
		b.WriteString("# HELP yukinoticer_delivery_dead_letter_total Current dead-letter delivery jobs.\n")
		b.WriteString("# TYPE yukinoticer_delivery_dead_letter_total gauge\n")
		fmt.Fprintf(&b, "yukinoticer_delivery_dead_letter_total %d\n", dlFn())
	}
	if obFn != nil {
		b.WriteString("# HELP yukinoticer_onebot_connections_online Online OneBot v11 connections.\n")
		b.WriteString("# TYPE yukinoticer_onebot_connections_online gauge\n")
		fmt.Fprintf(&b, "yukinoticer_onebot_connections_online %d\n", obFn())
	}
	if lnFn != nil {
		b.WriteString("# HELP yukinoticer_active_listeners Active webhook listening ports.\n")
		b.WriteString("# TYPE yukinoticer_active_listeners gauge\n")
		fmt.Fprintf(&b, "yukinoticer_active_listeners %d\n", lnFn())
	}

	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(b.String()))
}

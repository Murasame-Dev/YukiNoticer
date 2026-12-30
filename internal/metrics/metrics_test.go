package metrics

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMetricsExposition(t *testing.T) {
	c := NewCollector()
	c.RecordWebhookRequest("ci", "200", 0.012)
	c.RecordDeliveryAttempt("onebot", "ok")
	c.RecordDeliveryAttempt("feishu", "error")
	c.SetQueueDepth(3)
	c.SetCallbacks(
		func() int64 { return 2 },
		func() int64 { return 1 },
		func() int64 { return 2 },
	)

	rec := httptest.NewRecorder()
	c.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`yukinoticer_webhook_requests_total{route="ci",status="200"} 1`,
		`yukinoticer_delivery_attempts_total{channel="onebot",result="ok"} 1`,
		`yukinoticer_delivery_attempts_total{channel="feishu",result="error"} 1`,
		`yukinoticer_delivery_queue_depth 3`,
		`yukinoticer_delivery_dead_letter_total 2`,
		`yukinoticer_onebot_connections_online 1`,
		`yukinoticer_active_listeners 2`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing metric line %q in:\n%s", want, body)
		}
	}
}

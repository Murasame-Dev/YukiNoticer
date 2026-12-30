package webhook

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"yukinoticer/internal/config"
	"yukinoticer/internal/db"
	"yukinoticer/internal/metrics"
	"yukinoticer/internal/notifier"
	"yukinoticer/internal/onebot"
	"yukinoticer/internal/renderer"
	"yukinoticer/internal/settings"
)

type DeliveryJob struct {
	RouteCode       string
	Pairs           []renderer.OrderedPair
	PayloadMap      map[string]any
	RawPayloadJSON  string
	ClientIP        string
	TemplateContent *string
	ReceivedAt      time.Time
}

type DispatchResult struct {
	Message    string `json:"message"`
	Status     string `json:"status"`
	TotalSent  int    `json:"total_targets"`
	FailedSent int    `json:"failed_targets"`
	Detail     string `json:"detail"`
	AsImage    bool   `json:"as_image"`
}

type Dispatcher struct {
	store       *db.Store
	notifier    *notifier.Registry
	cards       *renderer.CardRenderer
	metrics     *metrics.Collector
	concurrency int
	policies    *settings.Manager
	logger      *slog.Logger

	notifyCh chan struct{}
	stop     chan struct{}
	wg       sync.WaitGroup
	once     sync.Once
}

func NewDispatcher(store *db.Store, ob *onebot.Manager, cards *renderer.CardRenderer, cfg config.WorkerConfig, policies *settings.Manager, logger *slog.Logger) *Dispatcher {
	return NewDispatcherWithNotifier(store, notifier.NewRegistry(store, ob, nil, time.Duration(cfg.OneBotTimeoutMs)*time.Millisecond), cards, nil, cfg.Concurrency, policies, logger)
}

func NewDispatcherWithNotifier(store *db.Store, reg *notifier.Registry, cards *renderer.CardRenderer, m *metrics.Collector, concurrency int, policies *settings.Manager, logger *slog.Logger) *Dispatcher {
	if logger == nil {
		logger = slog.Default()
	}
	return &Dispatcher{
		store:       store,
		notifier:    reg,
		cards:       cards,
		metrics:     m,
		concurrency: concurrency,
		policies:    policies,
		logger:      logger,
		notifyCh:    make(chan struct{}, 1),
		stop:        make(chan struct{}),
	}
}

func (d *Dispatcher) Start() {
	if recovered, err := d.store.RecoverStuckJobs(context.Background()); err == nil && recovered > 0 {
		d.logger.Info("recovered interrupted delivery jobs", "count", recovered)
	}
	d.wg.Add(1)
	go d.pollLoop(d.Concurrency())
}

// Concurrency is the effective worker limit, not just the deployment setting.
func (d *Dispatcher) Concurrency() int {
	if d.concurrency <= 0 || (d.concurrency > 8 && d.store.Dialect == db.DialectSQLite) {
		return 4
	}
	return d.concurrency
}

func (d *Dispatcher) Shutdown(ctx context.Context) {
	d.once.Do(func() { close(d.stop) })
	done := make(chan struct{})
	go func() {
		d.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
	}
}

// WakeUp signals the durable worker poller to claim pending DB jobs immediately.
func (d *Dispatcher) WakeUp() {
	select {
	case d.notifyCh <- struct{}{}:
	default:
	}
}

// Submit persists a delivery job into yn_delivery_jobs and wakes the worker loop.
func (d *Dispatcher) Submit(ctx context.Context, job DeliveryJob) (*db.DeliveryJob, error) {
	payload := job.RawPayloadJSON
	if payload == "" {
		b, _ := json.Marshal(job.PayloadMap)
		payload = string(b)
	}
	maxAttempts := d.policies.Snapshot().DeliveryRetries + 1
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	persisted := &db.DeliveryJob{
		RouteCode:       job.RouteCode,
		Payload:         payload,
		TemplateContent: job.TemplateContent,
		ClientIP:        job.ClientIP,
		Status:          db.JobStatusPending,
		Attempts:        0,
		MaxAttempts:     maxAttempts,
		NextRunAt:       time.Now().UTC(),
	}
	if err := d.store.CreateDeliveryJob(ctx, persisted); err != nil {
		return nil, err
	}
	if d.metrics != nil {
		d.metrics.IncQueueDepth(1)
	}
	d.WakeUp()
	return persisted, nil
}

// Enqueue persists a job into the durable queue (kept for backwards compatibility).
func (d *Dispatcher) Enqueue(job DeliveryJob) bool {
	_, err := d.Submit(context.Background(), job)
	return err == nil
}

func (d *Dispatcher) pollLoop(concurrency int) {
	defer d.wg.Done()
	sem := make(chan struct{}, concurrency)
	var inflight sync.WaitGroup
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	drain := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		jobs, err := d.store.ClaimDueJobs(ctx, concurrency*2)
		cancel()
		if err != nil || len(jobs) == 0 {
			return
		}
		for _, j := range jobs {
			select {
			case <-d.stop:
				return
			case sem <- struct{}{}:
				inflight.Add(1)
				go func(job db.DeliveryJob) {
					defer func() {
						<-sem
						inflight.Done()
					}()
					d.processPersistedJob(job)
				}(j)
			}
		}
	}

	drain()
	for {
		select {
		case <-d.stop:
			inflight.Wait()
			return
		case <-d.notifyCh:
			drain()
		case <-ticker.C:
			drain()
		}
	}
}

// Cap before shifting: existing jobs can have larger retry counts than the UI permits.
func retryDelay(ms, attempt int) time.Duration {
	const limit = 2 * time.Minute
	if ms >= int(limit/time.Millisecond) || attempt > 17 {
		return limit
	}
	return min(limit, time.Duration(ms)*time.Millisecond<<max(0, attempt-1))
}

func (d *Dispatcher) processPersistedJob(pj db.DeliveryJob) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	pairs, payloadMap, err := renderer.ParseOrderedJSONObject([]byte(pj.Payload))
	if err != nil {
		pairs = []renderer.OrderedPair{{Key: "payload", Value: pj.Payload}}
		payloadMap = map[string]any{"payload": pj.Payload}
	}

	res := d.execute(ctx, DeliveryJob{
		RouteCode:       pj.RouteCode,
		Pairs:           pairs,
		PayloadMap:      payloadMap,
		RawPayloadJSON:  pj.Payload,
		ClientIP:        pj.ClientIP,
		TemplateContent: pj.TemplateContent,
		ReceivedAt:      pj.CreatedAt,
	}, false)

	if res.Status == "success" {
		_ = d.store.MarkJobSucceeded(ctx, pj.ID)
		d.recordFinalAudit(ctx, pj, res)
		if d.metrics != nil {
			d.metrics.IncQueueDepth(-1)
		}
		return
	}

	if pj.Attempts < pj.MaxAttempts {
		delay := retryDelay(d.policies.Snapshot().RetryBackoffMs, pj.Attempts)
		_ = d.store.RescheduleJob(ctx, pj.ID, time.Now().UTC().Add(delay), res.Detail)
		return
	}

	_ = d.store.MarkJobDeadLetter(ctx, pj.ID, res.Detail)
	d.recordFinalAudit(ctx, pj, res)
	if d.metrics != nil {
		d.metrics.IncQueueDepth(-1)
	}
}

func (d *Dispatcher) recordFinalAudit(ctx context.Context, pj db.DeliveryJob, res DispatchResult) {
	_ = d.store.IncrementRouteCalls(ctx, pj.RouteCode, 1, int64(res.FailedSent))
	var ipPtr *string
	if pj.ClientIP != "" {
		ip := pj.ClientIP
		ipPtr = &ip
	}
	msgPtr := res.Detail
	_ = d.store.InsertAuditLog(ctx, &db.AuditLog{
		RouteCode: pj.RouteCode,
		Payload:   pj.Payload,
		Status:    res.Status,
		Message:   &msgPtr,
		ClientIP:  ipPtr,
		CalledAt:  time.Now().UTC(),
	})
}

func (d *Dispatcher) ExecuteSync(ctx context.Context, job DeliveryJob) DispatchResult {
	return d.execute(ctx, job, true)
}

func (d *Dispatcher) execute(ctx context.Context, job DeliveryJob, recordAudit bool) DispatchResult {
	route, err := d.store.GetRouteByCode(ctx, job.RouteCode)
	if err != nil {
		d.logger.Error("dispatcher route lookup failed", "route", job.RouteCode, "err", err)
		return DispatchResult{Status: "failed", FailedSent: 1, Detail: err.Error()}
	}

	fieldMaps, _ := d.store.GetFieldMapsDict(ctx)
	blackwords, _ := d.store.ListBlackWords(ctx)
	msgIndex := route.TotalCalls + 1
	dt := job.ReceivedAt
	if dt.IsZero() {
		dt = time.Now()
	}

	var msgText string
	if job.TemplateContent != nil && *job.TemplateContent != "" {
		msgText = renderer.RenderTemplate(*job.TemplateContent, job.PayloadMap, route.Code, msgIndex, dt, job.ClientIP, blackwords)
	} else {
		msgText = renderer.FormatDefaultMessage(route.Code, job.Pairs, msgIndex, dt, fieldMaps, blackwords)
	}

	var imagePNG []byte
	asImage := false
	if route.SendAsImage && d.cards != nil {
		fontEN, _ := d.store.GetSystemConfig(ctx, "font_en")
		fontZH, _ := d.store.GetSystemConfig(ctx, "font_zh")
		pngBytes, err := d.cards.RenderPNG(msgText, route.ImageStyle, fontEN, fontZH)
		if err == nil && len(pngBytes) > 0 {
			imagePNG = pngBytes
			asImage = true
		} else {
			d.logger.Warn("card render failed, falling back to text", "route", route.Code, "err", err)
		}
	}

	title := route.Code
	if route.Name != nil && strings.TrimSpace(*route.Name) != "" {
		title = *route.Name
	}

	nRes := d.notifier.Dispatch(ctx, notifier.Message{
		RouteCode:       route.Code,
		Title:           title,
		Text:            msgText,
		ImagePNG:        imagePNG,
		Payload:         job.PayloadMap,
		Users:           route.Users,
		Groups:          route.Groups,
		OneBotConnIDs:   route.OneBotConnIDs,
		ExtraChannelIDs: route.ExtraChannelIDs,
	})

	status := "success"
	if nRes.TotalTargets > 0 {
		if nRes.FailedTargets == nRes.TotalTargets {
			status = "failed"
		} else if nRes.FailedTargets > 0 {
			status = "partial"
		}
	}
	if nRes.FirstError != "" {
		d.logger.Error("delivery failure", "route", route.Code, "err", nRes.FirstError)
	}

	detail := fmt.Sprintf("%d/%d fails", nRes.FailedTargets, nRes.TotalTargets)
	if nRes.FirstError != "" {
		detail += " (" + nRes.FirstError + ")"
	}

	if recordAudit {
		_ = d.store.IncrementRouteCalls(ctx, route.Code, 1, int64(nRes.FailedTargets))
		payloadStr := job.RawPayloadJSON
		if payloadStr == "" {
			b, _ := json.Marshal(job.PayloadMap)
			payloadStr = string(b)
		}
		var ipPtr *string
		if job.ClientIP != "" {
			ip := job.ClientIP
			ipPtr = &ip
		}
		msgPtr := detail
		_ = d.store.InsertAuditLog(ctx, &db.AuditLog{
			RouteCode: route.Code,
			Payload:   payloadStr,
			Status:    status,
			Message:   &msgPtr,
			ClientIP:  ipPtr,
			CalledAt:  time.Now().UTC(),
		})
	}

	return DispatchResult{
		Message:    msgText,
		Status:     status,
		TotalSent:  nRes.TotalTargets,
		FailedSent: nRes.FailedTargets,
		Detail:     strings.TrimSpace(detail),
		AsImage:    asImage,
	}
}

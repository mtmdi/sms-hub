package campaigns

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/mtmdi/sms-hub/internal/ports"
	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	QueueCampaignBulk = "campaign.bulk"
	QueueDLRReconcile = "dlr.reconcile"

	DefaultBulkPrefetch = 8
	DefaultDLRPrefetch  = 4
)

// CoreQueue abstracts RabbitMQ core queues (campaign.bulk + dlr.reconcile) matching contracts/asyncapi-queues.yaml.
type CoreQueue interface {
	PublishCampaignBulk(ctx context.Context, msg CampaignBulkMessage) error
	ConsumeCampaignBulk(ctx context.Context, handler func(context.Context, CampaignBulkMessage) error) error
	PublishDLRReconcile(ctx context.Context, msg DlrReconcileMessage) error
	ConsumeDLRReconcile(ctx context.Context, handler func(context.Context, DlrReconcileMessage) error) error
}

// RabbitMQCoreQueue implements CoreQueue over rabbitmq091-go with publisher confirms and prefetch=8/4.
type RabbitMQCoreQueue struct {
	bulkURL string
	dlrURL  string
}

// DeriveDLRReconcileAMQPURL derives the /dlr.reconcile vhost URL from a /campaign.bulk AMQP URL.
func DeriveDLRReconcileAMQPURL(bulkURL string) string {
	u, err := url.Parse(strings.TrimSpace(bulkURL))
	if err != nil {
		return ""
	}
	u.Path = "/" + QueueDLRReconcile
	return u.String()
}

// NewRabbitMQCoreQueue constructs a RabbitMQCoreQueue targeting /campaign.bulk and /dlr.reconcile vhosts.
func NewRabbitMQCoreQueue(bulkAMQPURL, dlrAMQPURL string) *RabbitMQCoreQueue {
	if strings.TrimSpace(dlrAMQPURL) == "" && strings.TrimSpace(bulkAMQPURL) != "" {
		dlrAMQPURL = DeriveDLRReconcileAMQPURL(bulkAMQPURL)
	}
	return &RabbitMQCoreQueue{
		bulkURL: strings.TrimSpace(bulkAMQPURL),
		dlrURL:  strings.TrimSpace(dlrAMQPURL),
	}
}

// PublishCampaignBulk publishes a persistent CampaignBulkMessage with publisher confirm.
func (q *RabbitMQCoreQueue) PublishCampaignBulk(ctx context.Context, msg CampaignBulkMessage) error {
	body, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	return publishWithConfirm(ctx, q.bulkURL, QueueCampaignBulk, msg.TraceID, msg.BatchID, body)
}

// ConsumeCampaignBulk consumes campaign.bulk with Qos(8, 0, false) and routes failures to campaign.bulk.dlq.
func (q *RabbitMQCoreQueue) ConsumeCampaignBulk(ctx context.Context, handler func(context.Context, CampaignBulkMessage) error) error {
	return consumeWithPrefetch(ctx, q.bulkURL, QueueCampaignBulk, DefaultBulkPrefetch, func(dCtx context.Context, body []byte) error {
		var msg CampaignBulkMessage
		if err := json.Unmarshal(body, &msg); err != nil {
			return err
		}
		return handler(dCtx, msg)
	})
}

// PublishDLRReconcile publishes a persistent DlrReconcileMessage with publisher confirm.
func (q *RabbitMQCoreQueue) PublishDLRReconcile(ctx context.Context, msg DlrReconcileMessage) error {
	body, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	return publishWithConfirm(ctx, q.dlrURL, QueueDLRReconcile, msg.MessageID, msg.MessageID, body)
}

// ConsumeDLRReconcile consumes dlr.reconcile with Qos(4, 0, false) and routes failures to dlr.reconcile.dlq.
func (q *RabbitMQCoreQueue) ConsumeDLRReconcile(ctx context.Context, handler func(context.Context, DlrReconcileMessage) error) error {
	return consumeWithPrefetch(ctx, q.dlrURL, QueueDLRReconcile, DefaultDLRPrefetch, func(dCtx context.Context, body []byte) error {
		var msg DlrReconcileMessage
		if err := json.Unmarshal(body, &msg); err != nil {
			return err
		}
		return handler(dCtx, msg)
	})
}

func publishWithConfirm(ctx context.Context, amqpURL, queueName, corrID, msgID string, body []byte) error {
	if amqpURL == "" {
		return fmt.Errorf("%s AMQP URL is empty", queueName)
	}
	conn, err := amqp.Dial(amqpURL)
	if err != nil {
		return fmt.Errorf("dial %s: %w", queueName, err)
	}
	defer func() { _ = conn.Close() }()

	ch, err := conn.Channel()
	if err != nil {
		return fmt.Errorf("open %s channel: %w", queueName, err)
	}
	defer func() { _ = ch.Close() }()

	if err := ch.Confirm(false); err != nil {
		return fmt.Errorf("confirm %s: %w", queueName, err)
	}
	confirms := ch.NotifyPublish(make(chan amqp.Confirmation, 1))
	if err := ch.PublishWithContext(ctx, queueName, queueName, false, false, amqp.Publishing{
		ContentType:   "application/json",
		DeliveryMode:  amqp.Persistent,
		CorrelationId: corrID,
		MessageId:     msgID,
		Timestamp:     time.Now().UTC(),
		Body:          body,
	}); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case conf, ok := <-confirms:
		if !ok || !conf.Ack {
			return fmt.Errorf("%s nack on publish confirm", queueName)
		}
		return nil
	}
}

func consumeWithPrefetch(ctx context.Context, amqpURL, queueName string, prefetch int, fn func(context.Context, []byte) error) error {
	if amqpURL == "" {
		return fmt.Errorf("%s AMQP URL is empty", queueName)
	}
	conn, err := amqp.Dial(amqpURL)
	if err != nil {
		return fmt.Errorf("dial %s: %w", queueName, err)
	}
	defer func() { _ = conn.Close() }()

	ch, err := conn.Channel()
	if err != nil {
		return fmt.Errorf("open %s channel: %w", queueName, err)
	}
	defer func() { _ = ch.Close() }()

	if err := ch.Qos(prefetch, 0, false); err != nil {
		return fmt.Errorf("qos %s: %w", queueName, err)
	}
	deliveries, err := ch.Consume(queueName, "worker-bulk-"+queueName, false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("consume %s: %w", queueName, err)
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case d, ok := <-deliveries:
			if !ok {
				return errors.New("amqp delivery channel closed")
			}
			if err := fn(ctx, d.Body); err != nil {
				_ = d.Nack(false, false)
			} else {
				_ = d.Ack(false)
			}
		}
	}
}

// InMemoryCoreQueue provides a race-safe local CoreQueue for unit/integration tests.
type InMemoryCoreQueue struct {
	mu   sync.Mutex
	Bulk []CampaignBulkMessage
	DLR  []DlrReconcileMessage
}

func (q *InMemoryCoreQueue) PublishCampaignBulk(_ context.Context, msg CampaignBulkMessage) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.Bulk = append(q.Bulk, msg)
	return nil
}

func (q *InMemoryCoreQueue) ConsumeCampaignBulk(_ context.Context, _ func(context.Context, CampaignBulkMessage) error) error {
	return nil
}

func (q *InMemoryCoreQueue) PublishDLRReconcile(_ context.Context, msg DlrReconcileMessage) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.DLR = append(q.DLR, msg)
	return nil
}

func (q *InMemoryCoreQueue) ConsumeDLRReconcile(_ context.Context, _ func(context.Context, DlrReconcileMessage) error) error {
	return nil
}

// BulkWorkerConfig configures throttled bulk dispatch, outbox relay, and DLR polling intervals.
type BulkWorkerConfig struct {
	BatchSize           int
	DefaultTPS          int
	DuePollInterval     time.Duration
	OutboxPollInterval  time.Duration
	RunningSweepInterval time.Duration
	DLRPollInterval     time.Duration
}

// BulkWorker executes Phase 5A promotional bulk dispatches, quiet-hours pause/resume, outbox relay, and DLR reconciliation.
type BulkWorker struct {
	cfg      BulkWorkerConfig
	svc      *Service
	repo     Repository
	adapters map[ports.ProviderCode]ports.SmsProviderPort
	queue    CoreQueue
	log      *slog.Logger
}

// NewBulkWorker constructs a throttled campaign/DLR worker.
func NewBulkWorker(
	cfg BulkWorkerConfig,
	svc *Service,
	repo Repository,
	adapters map[ports.ProviderCode]ports.SmsProviderPort,
	queue CoreQueue,
	log *slog.Logger,
) *BulkWorker {
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = 100
	}
	if cfg.DefaultTPS <= 0 {
		cfg.DefaultTPS = 50
	}
	if cfg.DuePollInterval <= 0 {
		cfg.DuePollInterval = 15 * time.Second
	}
	if cfg.OutboxPollInterval <= 0 {
		cfg.OutboxPollInterval = 2 * time.Second
	}
	if cfg.RunningSweepInterval <= 0 {
		cfg.RunningSweepInterval = 5 * time.Second
	}
	if cfg.DLRPollInterval <= 0 {
		cfg.DLRPollInterval = 30 * time.Second
	}
	if log == nil {
		log = slog.Default()
	}
	return &BulkWorker{
		cfg:      cfg,
		svc:      svc,
		repo:     repo,
		adapters: adapters,
		queue:    queue,
		log:      log,
	}
}

// Run starts AMQP consumers (when configured) plus background campaign scheduler/outbox/DLR loops until ctx cancels.
func (w *BulkWorker) Run(ctx context.Context) error {
	var wg sync.WaitGroup
	errCh := make(chan error, 4)

	if w.queue != nil {
		wg.Add(2)
		go func() {
			defer wg.Done()
			if err := w.queue.ConsumeCampaignBulk(ctx, w.HandleBulkMessage); err != nil && ctx.Err() == nil {
				errCh <- err
			}
		}()
		go func() {
			defer wg.Done()
			if err := w.queue.ConsumeDLRReconcile(ctx, w.HandleDLRReconcileMessage); err != nil && ctx.Err() == nil {
				errCh <- err
			}
		}()
	}

	wg.Add(1)
	go func() {
		defer wg.Done()
		dueTick := time.NewTicker(w.cfg.DuePollInterval)
		outboxTick := time.NewTicker(w.cfg.OutboxPollInterval)
		runTick := time.NewTicker(w.cfg.RunningSweepInterval)
		dlrTick := time.NewTicker(w.cfg.DLRPollInterval)
		defer dueTick.Stop()
		defer outboxTick.Stop()
		defer runTick.Stop()
		defer dlrTick.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-dueTick.C:
				_, _ = w.ProcessDueCampaigns(ctx)
			case <-outboxTick.C:
				_, _ = w.RelayOutboxBulkDispatch(ctx)
			case <-runTick.C:
				_, _ = w.SweepRunningCampaigns(ctx)
			case <-dlrTick.C:
				_, _ = w.svc.PollDueDLRs(ctx, 100)
			}
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		wg.Wait()
		return nil
	}
}

// HandleBulkMessage consumes a single CampaignBulkMessage idempotently.
func (w *BulkWorker) HandleBulkMessage(ctx context.Context, msg CampaignBulkMessage) error {
	sent, hasMore, err := w.ExecuteCampaignBatch(ctx, msg.CampaignID)
	if err != nil {
		return err
	}
	w.log.Info("processed campaign bulk batch",
		slog.String("campaign_id", msg.CampaignID),
		slog.String("batch_id", msg.BatchID),
		slog.Int("sent_count", sent),
		slog.Bool("has_more", hasMore),
	)
	if hasMore && w.queue != nil {
		nextMsg := CampaignBulkMessage{
			CampaignID:          msg.CampaignID,
			BatchID:             newUUIDv7(),
			RecipientChunkStart: msg.RecipientChunkEnd,
			RecipientChunkEnd:   msg.RecipientChunkEnd + w.cfg.BatchSize,
			TraceID:             msg.TraceID,
		}
		if nextMsg.TraceID == "" {
			nextMsg.TraceID = newUUIDv7()
		}
		_ = w.queue.PublishCampaignBulk(ctx, nextMsg)
	}
	return nil
}

// HandleDLRReconcileMessage reconciles an async DLR reconciliation queue event.
func (w *BulkWorker) HandleDLRReconcileMessage(ctx context.Context, msg DlrReconcileMessage) error {
	if msg.Plane == "OTP" {
		return nil
	}
	normStatus, ok := mapPolledStatus(msg.NormalizedStatus)
	if !ok {
		return newFault("ERR-SMS-007", "unmappable DLR reconcile status")
	}
	pm := msg.ProviderMessageID
	obs := msg.ObservedAt
	if obs.IsZero() {
		obs = w.svc.cfg.NowFn().UTC()
	}
	// Resolve provider_id if needed from queue payload isn't needed unless matched in repository; lookup via webhook/provider list.
	providers, _, err := w.repo.ListProviders(ctx, nil, nil, "", "", "", 100)
	if err != nil {
		return err
	}
	var providerID string
	for _, p := range providers {
		if string(p.ProviderCode) == msg.ProviderCode {
			providerID = p.ProviderID
			break
		}
	}
	if providerID == "" {
		return newFault("ERR-SMS-002", "provider not found for dlr reconcile message")
	}
	_, err = w.repo.ReconcileDLR(ctx, DLRReconcileInput{
		ProviderID:         providerID,
		ProviderCode:       ports.ProviderCode(msg.ProviderCode),
		IngestSource:       "POLL",
		ProviderMessageID:  &pm,
		ProviderStatusCode: msg.NormalizedStatus,
		NormalizedStatus:   normStatus,
		ProviderReportedAt: &obs,
		ObservedAt:         w.svc.cfg.NowFn().UTC(),
	})
	return err
}

// RelayOutboxBulkDispatch relays pending BULK_DISPATCH message_outbox entries to RabbitMQ campaign.bulk.
func (w *BulkWorker) RelayOutboxBulkDispatch(ctx context.Context) (int, error) {
	if w.queue == nil {
		return 0, nil
	}
	now := w.svc.cfg.NowFn().UTC()
	items, err := w.repo.ClaimOutboxBulkDispatch(ctx, now, 20)
	if err != nil {
		return 0, err
	}
	relayed := 0
	for _, item := range items {
		msg := CampaignBulkMessage{
			CampaignID:          item.ReferenceID,
			BatchID:             item.OutboxID,
			RecipientChunkStart: 0,
			RecipientChunkEnd:   w.cfg.BatchSize,
			TraceID:             newUUIDv7(),
		}
		if err := w.queue.PublishCampaignBulk(ctx, msg); err != nil {
			continue
		}
		if err := w.repo.MarkOutboxPublished(ctx, item.Lane, item.OutboxID, item.ClaimToken, w.svc.cfg.NowFn().UTC()); err == nil {
			relayed++
		}
	}
	return relayed, nil
}

// ProcessDueCampaigns prepares snapshots for due SCHEDULED campaigns and resumes PAUSED QUIET_HOURS campaigns once outside quiet window.
func (w *BulkWorker) ProcessDueCampaigns(ctx context.Context) (int, error) {
	now := w.svc.cfg.NowFn().UTC()
	due, err := w.repo.ListDueCampaigns(ctx, now, 20)
	if err != nil {
		return 0, err
	}
	processed := 0
	for _, c := range due {
		switch c.Status {
		case "SCHEDULED":
			if _, err := w.svc.PrepareSnapshot(ctx, Actor{UserID: c.CreatedBy, Roles: []string{"PLATFORM_ADMIN"}}, c.CampaignID, c.RowVersion, "sched-prep:"+c.CampaignID+":"+strconvItoa(c.SnapshotRevision)); err == nil {
				processed++
			}
		case "PAUSED":
			if c.PauseReason != nil && *c.PauseReason == "QUIET_HOURS" {
				quiet, qErr := IsQuietHour(now, c.QuietStartLocal, c.QuietEndLocal)
				if qErr == nil && !quiet {
					if resumed, _, rErr := w.repo.ResumeCampaignTx(ctx, c.CampaignID, c.RowVersion, c.CreatedBy, "quiet-resume:"+c.CampaignID+":"+now.Format("2006010215"), now); rErr == nil {
						processed++
						if w.queue != nil {
							_ = w.queue.PublishCampaignBulk(ctx, CampaignBulkMessage{
								CampaignID:          resumed.CampaignID,
								BatchID:             newUUIDv7(),
								RecipientChunkStart: 0,
								RecipientChunkEnd:   w.cfg.BatchSize,
								TraceID:             newUUIDv7(),
							})
						}
					}
				}
			}
		}
	}
	return processed, nil
}

// SweepRunningCampaigns dispatches available batches across active RUNNING campaigns.
func (w *BulkWorker) SweepRunningCampaigns(ctx context.Context) (int, error) {
	running, err := w.repo.ListRunningCampaigns(ctx, 20)
	if err != nil {
		return 0, err
	}
	totalSent := 0
	for _, c := range running {
		sent, _, err := w.ExecuteCampaignBatch(ctx, c.CampaignID)
		if err == nil {
			totalSent += sent
		}
	}
	return totalSent, nil
}

// ExecuteCampaignBatch claims and dispatches one throttled batch of recipients for a RUNNING campaign.
// It persists attempts + ESTIMATE ledger entries BEFORE calling the SMS provider (INV-006), enforces
// PROMOTIONAL-only bulkhead (INV-001), enforces Asia/Tehran quiet hours, and logs only masked phones.
func (w *BulkWorker) ExecuteCampaignBatch(ctx context.Context, campaignID string) (int, bool, error) {
	now := w.svc.cfg.NowFn().UTC()
	c, err := w.repo.GetCampaign(ctx, campaignID)
	if err != nil {
		return 0, false, err
	}
	if c.Status != "RUNNING" {
		return 0, false, nil
	}

	quiet, err := IsQuietHour(now, c.QuietStartLocal, c.QuietEndLocal)
	if err != nil {
		return 0, false, err
	}
	if quiet {
		nextAllowed, _ := NextAllowedWindowUTC(now, c.QuietStartLocal, c.QuietEndLocal)
		_, _, pErr := w.repo.PauseCampaignTx(ctx, c.CampaignID, c.RowVersion, "QUIET_HOURS", &nextAllowed, c.CreatedBy, "quiet-pause:"+c.CampaignID+":"+now.Format("2006010215"), now)
		return 0, false, pErr
	}

	if c.ProviderID == nil || c.LineID == nil {
		return 0, false, newFault("ERR-CMP-001", "promotional route missing")
	}
	prov, line, err := w.repo.GetProviderRouteByIDs(ctx, *c.ProviderID, *c.LineID)
	if err != nil {
		return 0, false, err
	}
	// INV-001 defense-in-depth check before touching provider adapter.
	if prov.AccountLineType != ports.LineTypePromotional || line.LineType != string(ports.LineTypePromotional) {
		return 0, false, newFault("ERR-CMP-001", "SERVICE_PATTERN route is forbidden for bulk campaign dispatch (INV-001)")
	}
	adapter := w.adapters[prov.ProviderCode]
	if adapter == nil {
		return 0, false, fmt.Errorf("missing SMS provider adapter for %s", prov.ProviderCode)
	}

	items, _, err := w.repo.ClaimRecipientsAndLedgerEstimates(ctx, c, w.svc.aeadKey, w.cfg.BatchSize, now)
	if err != nil {
		return 0, false, err
	}
	if len(items) == 0 {
		_, err := w.repo.TryCompleteCampaign(ctx, c.CampaignID, w.svc.cfg.NowFn().UTC())
		return 0, false, err
	}

	interval := time.Second / time.Duration(w.cfg.DefaultTPS)
	if w.cfg.DefaultTPS >= 5000 {
		interval = 0
	}

	sent := 0
	for idx, item := range items {
		if ctx.Err() != nil {
			return sent, true, ctx.Err()
		}
		if idx > 0 && interval > 0 {
			timer := time.NewTimer(interval)
			select {
			case <-ctx.Done():
				timer.Stop()
				return sent, true, ctx.Err()
			case <-timer.C:
			}
		}

		bulkResults, sendErr := adapter.SendBulk(ctx, ports.BulkDispatchRequest{
			LineNumber:     item.LineNumber,
			LineType:       ports.LineTypePromotional,
			CredentialsRef: item.CredentialsRef,
			Items: []ports.BulkDispatchItem{
				{
					LocalID:        item.LocalID,
					RecipientE164:  item.PhoneE164,
					RenderedText:   item.RenderedText,
					EstimatedParts: item.PartCount,
				},
			},
		})
		var rItem ports.BulkDispatchResult
		if len(bulkResults) > 0 {
			rItem = bulkResults[0]
		} else {
			norm := adapter.NormalizeError(sendErr)
			if sendErr == nil {
				norm = ports.NormalizedProviderError{
					Class:     ports.ProviderErrProviderUnavailable,
					Ambiguous: true,
					Message:   "empty bulk response from provider adapter",
				}
			}
			rItem = ports.BulkDispatchResult{
				LocalID:   item.LocalID,
				Accepted:  false,
				Ambiguous: norm.Ambiguous,
				Error:     &norm,
			}
		}
		if err := w.repo.RecordBulkAttemptOutcome(ctx, item, rItem, w.svc.cfg.NowFn().UTC()); err != nil {
			return sent, true, err
		}
		sent++
		w.log.Info("dispatched campaign recipient",
			slog.String("campaign_id", c.CampaignID),
			slog.String("attempt_id", item.AttemptID),
			slog.String("recipient_masked", maskPhone(item.PhoneE164)),
			slog.Bool("accepted", rItem.Accepted),
		)
	}

	hasMore := len(items) == w.cfg.BatchSize
	if !hasMore {
		_, _ = w.repo.TryCompleteCampaign(ctx, c.CampaignID, w.svc.cfg.NowFn().UTC())
	}
	return sent, hasMore, nil
}

func strconvItoa(n int) string {
	return fmt.Sprintf("%d", n)
}

package outbox

import (
	"context"
	"hash/fnv"
	"log/slog"
	"strings"
	"sync"
	"time"
)

const statusUpdateTimeout = 5 * time.Second

// Worker polls event_outbox, dispatches events concurrently across partition lanes, and manages retries.
type Worker struct {
	store     Store
	publisher Publisher
	opts      WorkerOptions
	logger    *slog.Logger
	health    *HealthTracker
}

// NewWorker constructs an outbox Worker with normalized defaults.
func NewWorker(store Store, publisher Publisher, opts WorkerOptions, logger *slog.Logger, health *HealthTracker) *Worker {
	if strings.TrimSpace(opts.Topic) == "" {
		opts.Topic = DefaultTopic
	}
	if opts.BatchSize <= 0 {
		opts.BatchSize = 50
	}
	if opts.Workers <= 0 {
		opts.Workers = 4
	}
	if opts.PollInterval <= 0 {
		opts.PollInterval = time.Second
	}
	if opts.ClaimLease <= 0 {
		opts.ClaimLease = 30 * time.Second
	}
	if opts.RetryBaseDelay <= 0 {
		opts.RetryBaseDelay = time.Second
	}
	if opts.RetryMaxDelay < opts.RetryBaseDelay {
		opts.RetryMaxDelay = 60 * time.Second
	}
	if opts.Now == nil {
		opts.Now = func() time.Time { return time.Now().UTC() }
	}
	if health == nil {
		health = NewHealthTracker()
	}
	return &Worker{
		store:     store,
		publisher: publisher,
		opts:      opts,
		logger:    logger,
		health:    health,
	}
}

// Health returns the worker's operational telemetry tracker.
func (w *Worker) Health() *HealthTracker {
	return w.health
}

// Run polls and publishes outbox records until ctx is canceled, releasing unclaimed work cleanly.
func (w *Worker) Run(ctx context.Context) {
	w.health.SetRunning(true)
	defer w.health.SetRunning(false)

	for {
		if ctx.Err() != nil {
			return
		}

		summary, err := w.ProcessOnce(ctx)
		if err != nil {
			if ctx.Err() == nil && w.logger != nil {
				w.logger.Error("outbox poll failed", "error", err)
			}
		} else if summary.Claimed >= w.opts.BatchSize && ctx.Err() == nil {
			// Drain backlogs immediately without waiting for PollInterval.
			continue
		}

		timer := time.NewTimer(w.opts.PollInterval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

// ProcessOnce claims one pending batch and publishes messages concurrently while preserving per-key order.
func (w *Worker) ProcessOnce(ctx context.Context) (BatchSummary, error) {
	now := w.opts.Now().UTC()
	leaseUntil := now.Add(w.opts.ClaimLease)

	claimed, err := w.store.ClaimPending(ctx, w.opts.BatchSize, now, leaseUntil)
	w.health.RecordPoll(now, err)
	if err != nil {
		return BatchSummary{}, err
	}
	if len(claimed) == 0 {
		return BatchSummary{}, nil
	}

	workerCount := w.opts.Workers
	if len(claimed) < workerCount {
		workerCount = len(claimed)
	}
	lanes := make([][]Message, workerCount)
	for _, msg := range claimed {
		lane := partitionLane(EffectivePartitionKey(msg), workerCount)
		lanes[lane] = append(lanes[lane], msg)
	}

	var mu sync.Mutex
	var wg sync.WaitGroup
	summary := BatchSummary{Claimed: len(claimed)}

	for _, laneMsgs := range lanes {
		if len(laneMsgs) == 0 {
			continue
		}
		wg.Add(1)
		go func(items []Message) {
			defer wg.Done()
			var pubCount, retryCount, failCount int
			for i, msg := range items {
				if ctx.Err() != nil {
					for _, rem := range items[i:] {
						w.releaseOnShutdown(ctx, rem.ID)
					}
					break
				}
				outcome := w.deliverOne(ctx, msg)
				switch outcome {
				case outcomePublished:
					pubCount++
				case outcomeRetried:
					retryCount++
				case outcomeFailed:
					failCount++
				}
			}
			mu.Lock()
			summary.Published += pubCount
			summary.Retried += retryCount
			summary.Failed += failCount
			mu.Unlock()
		}(laneMsgs)
	}

	wg.Wait()
	return summary, nil
}

type deliveryOutcome int

const (
	outcomeReleased deliveryOutcome = iota
	outcomePublished
	outcomeRetried
	outcomeFailed
)

func (w *Worker) deliverOne(ctx context.Context, msg Message) deliveryOutcome {
	partKey := EffectivePartitionKey(msg)
	headers := BuildHeaders(msg)

	err := w.publisher.Publish(ctx, w.opts.Topic, []byte(partKey), msg.Payload, headers)
	now := w.opts.Now().UTC()

	if err != nil && ctx.Err() != nil {
		w.releaseOnShutdown(ctx, msg.ID)
		return outcomeReleased
	}

	statusCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), statusUpdateTimeout)
	defer cancel()

	tenantLabel := ""
	if msg.TenantID != nil {
		tenantLabel = *msg.TenantID
	}

	if err == nil {
		if markErr := w.store.MarkPublished(statusCtx, msg.ID, now); markErr != nil {
			if w.logger != nil {
				w.logger.Error("failed to mark outbox event published",
					"event_id", msg.EventID,
					"tenant_id", tenantLabel,
					"error", markErr,
				)
			}
			return outcomeReleased
		}
		w.health.RecordPublished(now)
		if w.logger != nil {
			w.logger.Debug("published outbox event",
				"event_id", msg.EventID,
				"tenant_id", tenantLabel,
				"topic", w.opts.Topic,
				"partition_key", partKey,
				"event_type", msg.EventType,
			)
		}
		return outcomePublished
	}

	nextAttempt := msg.Attempts + 1
	maxAttempts := msg.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = 1
	}

	if nextAttempt >= maxAttempts {
		if markErr := w.store.MarkFailed(statusCtx, msg.ID, nextAttempt, err.Error(), now); markErr != nil && w.logger != nil {
			w.logger.Error("failed to mark outbox event failed", "event_id", msg.EventID, "error", markErr)
		}
		w.health.RecordFailed(now, err.Error())
		if w.logger != nil {
			w.logger.Error("outbox event exceeded max delivery attempts",
				"event_id", msg.EventID,
				"tenant_id", tenantLabel,
				"attempts", nextAttempt,
				"error", err,
			)
		}
		return outcomeFailed
	}

	delay := NextRetryDelay(nextAttempt, w.opts.RetryBaseDelay, w.opts.RetryMaxDelay)
	nextAt := now.Add(delay)
	if markErr := w.store.MarkRetry(statusCtx, msg.ID, nextAttempt, nextAt, err.Error(), now); markErr != nil && w.logger != nil {
		w.logger.Error("failed to schedule outbox retry", "event_id", msg.EventID, "error", markErr)
	}
	w.health.RecordRetry(now, err.Error())
	if w.logger != nil {
		w.logger.Warn("outbox publish failed; scheduled retry",
			"event_id", msg.EventID,
			"tenant_id", tenantLabel,
			"attempt", nextAttempt,
			"retry_in", delay.String(),
			"error", err,
		)
	}
	return outcomeRetried
}

func (w *Worker) releaseOnShutdown(ctx context.Context, id string) {
	releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), statusUpdateTimeout)
	defer cancel()
	_ = w.store.ReleaseLease(releaseCtx, id, w.opts.Now().UTC())
}

func partitionLane(key string, workerCount int) int {
	if workerCount <= 1 {
		return 0
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(key))
	return int(h.Sum32() % uint32(workerCount))
}

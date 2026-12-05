package outbox

import (
	"context"
	"time"
)

// Store persists transactional outbox claims, leases, retry schedules, and publication state.
type Store interface {
	ClaimPending(ctx context.Context, limit int, now time.Time, leaseUntil time.Time) ([]Message, error)
	MarkPublished(ctx context.Context, id string, publishedAt time.Time) error
	MarkRetry(ctx context.Context, id string, attempts int, nextAttemptAt time.Time, lastError string, now time.Time) error
	MarkFailed(ctx context.Context, id string, attempts int, lastError string, now time.Time) error
	ReleaseLease(ctx context.Context, id string, now time.Time) error
}

// Publisher delivers an outbox event payload to the messaging broker.
type Publisher interface {
	Publish(ctx context.Context, topic string, key []byte, value []byte, headers []RecordHeader) error
}

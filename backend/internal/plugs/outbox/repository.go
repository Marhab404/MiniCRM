package outbox

import (
	"context"
	"strings"
	"time"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
	outboxmod "github.com/Marhab404/MiniCRM/backend/internal/modules/outbox"
	"github.com/jackc/pgx/v5/pgxpool"
)

const maxLastErrorLength = 500

// Repository implements outbox persistence and operational health queries over PostgreSQL.
type Repository struct {
	pool *pgxpool.Pool
}

// NewRepository constructs a PostgreSQL outbox Repository.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// ClaimPending atomically claims due PENDING rows with a lease using FOR UPDATE SKIP LOCKED.
func (r *Repository) ClaimPending(ctx context.Context, limit int, now, leaseUntil time.Time) ([]outboxmod.Message, error) {
	rows, err := r.pool.Query(ctx, `
		WITH next_rows AS (
			SELECT id
			FROM event_outbox
			WHERE status = 'PENDING'
			  AND next_attempt_at <= $1
			ORDER BY created_at ASC, id ASC
			FOR UPDATE SKIP LOCKED
			LIMIT $2
		),
		claimed AS (
			UPDATE event_outbox eo
			SET next_attempt_at = $3,
				updated_at = $1
			FROM next_rows
			WHERE eo.id = next_rows.id
			RETURNING
				eo.id::text,
				eo.event_id::text,
				eo.tenant_id::text,
				eo.topic,
				eo.partition_key,
				eo.event_type,
				eo.payload::text,
				eo.attempts,
				eo.max_attempts,
				eo.next_attempt_at,
				eo.created_at
		)
		SELECT
			id, event_id, tenant_id, topic, partition_key, event_type,
			payload, attempts, max_attempts, next_attempt_at, created_at
		FROM claimed
		ORDER BY created_at ASC, id ASC
	`, now.UTC(), limit, leaseUntil.UTC())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	claimed := make([]outboxmod.Message, 0)
	for rows.Next() {
		var msg outboxmod.Message
		var payloadText string
		if err := rows.Scan(
			&msg.ID,
			&msg.EventID,
			&msg.TenantID,
			&msg.Topic,
			&msg.PartitionKey,
			&msg.EventType,
			&payloadText,
			&msg.Attempts,
			&msg.MaxAttempts,
			&msg.NextAttemptAt,
			&msg.CreatedAt,
		); err != nil {
			return nil, err
		}
		msg.Payload = []byte(payloadText)
		claimed = append(claimed, msg)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return claimed, nil
}

// MarkPublished marks an outbox record as successfully delivered to Kafka.
func (r *Repository) MarkPublished(ctx context.Context, id string, publishedAt time.Time) error {
	ts := publishedAt.UTC()
	_, err := r.pool.Exec(ctx, `
		UPDATE event_outbox
		SET status = 'PUBLISHED',
			published_at = $2,
			last_error = NULL,
			updated_at = $2
		WHERE id = $1::uuid
	`, id, ts)
	return err
}

// MarkRetry increments attempt count and schedules the next retry with exponential backoff.
func (r *Repository) MarkRetry(ctx context.Context, id string, attempts int, nextAttemptAt time.Time, lastError string, now time.Time) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE event_outbox
		SET status = 'PENDING',
			attempts = $2,
			next_attempt_at = $3,
			last_error = $4,
			updated_at = $5
		WHERE id = $1::uuid
	`, id, attempts, nextAttemptAt.UTC(), truncateError(lastError), now.UTC())
	return err
}

// MarkFailed marks an outbox record as terminally FAILED after exhausting max_attempts.
func (r *Repository) MarkFailed(ctx context.Context, id string, attempts int, lastError string, now time.Time) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE event_outbox
		SET status = 'FAILED',
			attempts = $2,
			last_error = $3,
			updated_at = $4
		WHERE id = $1::uuid
	`, id, attempts, truncateError(lastError), now.UTC())
	return err
}

// ReleaseLease releases a claimed row's lease early during graceful shutdown.
func (r *Repository) ReleaseLease(ctx context.Context, id string, now time.Time) error {
	ts := now.UTC()
	_, err := r.pool.Exec(ctx, `
		UPDATE event_outbox
		SET next_attempt_at = $2,
			updated_at = $2
		WHERE id = $1::uuid
		  AND status = 'PENDING'
	`, id, ts)
	return err
}

// Stats returns counts of PENDING, PUBLISHED, and FAILED outbox rows.
func (r *Repository) Stats(ctx context.Context) (outboxmod.QueueStats, error) {
	var stats outboxmod.QueueStats
	err := r.pool.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE status = 'PENDING'),
			COUNT(*) FILTER (WHERE status = 'PUBLISHED'),
			COUNT(*) FILTER (WHERE status = 'FAILED')
		FROM event_outbox
	`).Scan(&stats.Pending, &stats.Published, &stats.Failed)
	return stats, err
}

// Ping verifies PostgreSQL connectivity.
func (r *Repository) Ping(ctx context.Context) error {
	return core.Ping(ctx, r.pool)
}

func truncateError(msg string) string {
	trimmed := strings.TrimSpace(msg)
	if len(trimmed) <= maxLastErrorLength {
		return trimmed
	}
	return trimmed[:maxLastErrorLength]
}

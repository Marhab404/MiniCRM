package audit

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
	auditmod "github.com/Marhab404/MiniCRM/backend/internal/modules/audit"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository implements append-only audit persistence, transactional outbox writes, and tenant audit queries.
type Repository struct {
	pool *pgxpool.Pool
}

// NewRepository constructs a PostgreSQL audit and outbox repository.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// RecordInTx writes the audit event and its matching outbox record inside an active transaction.
func (r *Repository) RecordInTx(ctx context.Context, tx pgx.Tx, event core.ActivityEvent) error {
	ev := core.NormalizeActivityEvent(event)
	payload, err := core.MarshalOutboxPayload(ev)
	if err != nil {
		return fmt.Errorf("marshal outbox payload: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO activity_events (
			event_id, tenant_id, user_id, role_id, resource_id,
			resource_type, action, status, error_code, duration_ms, event_time
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
	`, ev.EventID, ev.TenantID, ev.UserID, ev.RoleID, ev.ResourceID,
		ev.ResourceType, ev.Action, string(ev.Status), ev.ErrorCode, ev.DurationMS, ev.EventTime); err != nil {
		return fmt.Errorf("insert activity_events: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO event_outbox (
			event_id, tenant_id, topic, partition_key, event_type, payload,
			status, attempts, max_attempts, next_attempt_at, created_at, updated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6::jsonb, $7, 0, $8, $9, $9, $9)
	`, ev.EventID, ev.TenantID, core.OutboxTopicActivityEvents, core.PartitionKey(ev),
		ev.Action, string(payload), string(core.OutboxStatusPending), core.DefaultOutboxMaxAttempts, ev.EventTime); err != nil {
		return fmt.Errorf("insert event_outbox: %w", err)
	}

	return nil
}

// RecordStandalone persists an independent audit + outbox event in its own transaction.
func (r *Repository) RecordStandalone(ctx context.Context, event core.ActivityEvent) error {
	if r == nil || r.pool == nil {
		return nil
	}
	return core.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		return r.RecordInTx(ctx, tx, event)
	})
}

// ListTenantEvents returns filtered, paginated activity events strictly scoped to tenantID.
func (r *Repository) ListTenantEvents(ctx context.Context, tenantID string, filter auditmod.ListFilter) (auditmod.ListResult, error) {
	where, args := buildTenantFilterQuery(tenantID, filter)

	var total int64
	countSQL := "SELECT COUNT(*) FROM activity_events WHERE " + where
	if err := r.pool.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		if isInvalidUUIDError(err) {
			return auditmod.ListResult{Events: []auditmod.Event{}, Total: 0}, nil
		}
		return auditmod.ListResult{}, err
	}

	offset := (filter.Page - 1) * filter.PageSize
	listArgs := append(append([]any{}, args...), filter.PageSize, offset)
	limitParam := len(args) + 1
	offsetParam := len(args) + 2

	listSQL := fmt.Sprintf(`
		SELECT
			event_id::text,
			tenant_id::text,
			user_id::text,
			role_id,
			resource_id,
			resource_type,
			action,
			status,
			error_code,
			duration_ms,
			event_time
		FROM activity_events
		WHERE %s
		ORDER BY event_time DESC, event_id DESC
		LIMIT $%d OFFSET $%d
	`, where, limitParam, offsetParam)

	rows, err := r.pool.Query(ctx, listSQL, listArgs...)
	if err != nil {
		if isInvalidUUIDError(err) {
			return auditmod.ListResult{Events: []auditmod.Event{}, Total: 0}, nil
		}
		return auditmod.ListResult{}, err
	}
	defer rows.Close()

	events := make([]auditmod.Event, 0)
	for rows.Next() {
		var ev auditmod.Event
		if err := rows.Scan(
			&ev.EventID,
			&ev.TenantID,
			&ev.UserID,
			&ev.RoleID,
			&ev.ResourceID,
			&ev.ResourceType,
			&ev.Action,
			&ev.Status,
			&ev.ErrorCode,
			&ev.DurationMS,
			&ev.EventTime,
		); err != nil {
			return auditmod.ListResult{}, err
		}
		events = append(events, ev)
	}
	if err := rows.Err(); err != nil {
		return auditmod.ListResult{}, err
	}

	return auditmod.ListResult{
		Events: events,
		Total:  total,
	}, nil
}

func buildTenantFilterQuery(tenantID string, filter auditmod.ListFilter) (string, []any) {
	clauses := []string{"tenant_id = $1"}
	args := []any{tenantID}

	if filter.Status != "" {
		args = append(args, filter.Status)
		clauses = append(clauses, fmt.Sprintf("status = $%d", len(args)))
	}
	if filter.ResourceType != "" {
		args = append(args, filter.ResourceType)
		clauses = append(clauses, fmt.Sprintf("resource_type = $%d", len(args)))
	}
	if filter.Action != "" {
		escaped := escapeLike(filter.Action)
		args = append(args, "%"+escaped+"%")
		clauses = append(clauses, fmt.Sprintf(`LOWER(action) LIKE $%d ESCAPE '\'`, len(args)))
	}

	return strings.Join(clauses, " AND "), args
}

func escapeLike(s string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return replacer.Replace(s)
}

func isInvalidUUIDError(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "22P02"
}

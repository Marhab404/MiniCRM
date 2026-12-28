package analytics

import (
	"context"
	"errors"
	"time"

	analyticsmod "github.com/Marhab404/MiniCRM/backend/internal/modules/analytics"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository implements read-only PostgreSQL queries over analytics_snapshots.
type Repository struct {
	pool *pgxpool.Pool
}

// NewRepository constructs a PostgreSQL analytics snapshot repository.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// QuerySnapshots returns tenant- and provenance-isolated snapshots ordered by window and freshness.
func (r *Repository) QuerySnapshots(
	ctx context.Context,
	tenantID string,
	source string,
	metricKeys []string,
	from *time.Time,
	to *time.Time,
) ([]analyticsmod.SnapshotRecord, error) {
	if len(metricKeys) == 0 {
		return []analyticsmod.SnapshotRecord{}, nil
	}

	const query = `
		SELECT
			id::text,
			tenant_id::text,
			source,
			metric_key,
			window_start,
			window_end,
			metric_value,
			generated_at,
			exported_at
		FROM analytics_snapshots
		WHERE tenant_id = $1::uuid
		  AND source = $2
		  AND metric_key = ANY($3::text[])
		  AND (
			(metric_key LIKE 'gold.%'
				AND ($4::timestamptz IS NULL OR window_end >= $4)
				AND ($5::timestamptz IS NULL OR window_start <= $5))
			OR
			(metric_key NOT LIKE 'gold.%'
				AND ($4::timestamptz IS NULL OR generated_at >= $4)
				AND ($5::timestamptz IS NULL OR generated_at <= $5))
		  )
		ORDER BY window_start ASC, generated_at DESC
		LIMIT 500
	`

	rows, err := r.pool.Query(ctx, query, tenantID, source, metricKeys, from, to)
	if err != nil {
		if isInvalidUUIDError(err) {
			return []analyticsmod.SnapshotRecord{}, nil
		}
		return nil, err
	}
	defer rows.Close()

	records := make([]analyticsmod.SnapshotRecord, 0)
	for rows.Next() {
		var rec analyticsmod.SnapshotRecord
		if err := rows.Scan(
			&rec.ID,
			&rec.TenantID,
			&rec.Source,
			&rec.MetricKey,
			&rec.WindowStart,
			&rec.WindowEnd,
			&rec.MetricValue,
			&rec.GeneratedAt,
			&rec.ExportedAt,
		); err != nil {
			return nil, err
		}
		records = append(records, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return records, nil
}

// ListDemoTenants returns SIMULATED tenants strictly isolated from real CRM workspaces.
func (r *Repository) ListDemoTenants(ctx context.Context) ([]analyticsmod.DemoTenantSummary, error) {
	const query = `
		SELECT
			a.tenant_id::text,
			ARRAY_AGG(DISTINCT a.metric_key ORDER BY a.metric_key) AS metric_keys,
			MAX(a.generated_at) AS latest_generated_at,
			COUNT(*)::bigint AS snapshot_count
		FROM analytics_snapshots a
		WHERE a.source = 'SIMULATED'
		  AND NOT EXISTS (SELECT 1 FROM tenants t WHERE t.id = a.tenant_id)
		GROUP BY a.tenant_id
		ORDER BY MAX(a.generated_at) DESC, a.tenant_id ASC
		LIMIT 50
	`

	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]analyticsmod.DemoTenantSummary, 0)
	for rows.Next() {
		var item analyticsmod.DemoTenantSummary
		if err := rows.Scan(
			&item.TenantID,
			&item.MetricKeys,
			&item.LatestGeneratedAt,
			&item.SnapshotCount,
		); err != nil {
			return nil, err
		}
		if item.MetricKeys == nil {
			item.MetricKeys = []string{}
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// DemoTenantExists checks whether tenantID exists exclusively as a SIMULATED synthetic tenant.
func (r *Repository) DemoTenantExists(ctx context.Context, tenantID string) (bool, error) {
	const query = `
		SELECT EXISTS (
			SELECT 1
			FROM analytics_snapshots a
			WHERE a.tenant_id = $1::uuid
			  AND a.source = 'SIMULATED'
			  AND NOT EXISTS (SELECT 1 FROM tenants t WHERE t.id = a.tenant_id)
		)
	`

	var exists bool
	if err := r.pool.QueryRow(ctx, query, tenantID).Scan(&exists); err != nil {
		if isInvalidUUIDError(err) {
			return false, nil
		}
		return false, err
	}
	return exists, nil
}

func isInvalidUUIDError(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "22P02"
}

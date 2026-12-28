package analytics

import (
	"context"
	"time"
)

// ReadPort defines read-only persistence queries over analytics_snapshots.
type ReadPort interface {
	QuerySnapshots(
		ctx context.Context,
		tenantID string,
		source string,
		metricKeys []string,
		from *time.Time,
		to *time.Time,
	) ([]SnapshotRecord, error)
	ListDemoTenants(ctx context.Context) ([]DemoTenantSummary, error)
	DemoTenantExists(ctx context.Context, tenantID string) (bool, error)
}

package health

import (
	"context"
	"fmt"
	"time"
)

// Check returns the current health report after verifying database connectivity.
func Check(ctx context.Context, environment string, now time.Time, db DBPinger) (Report, error) {
	if db == nil {
		return Report{}, fmt.Errorf("database health checker is not configured")
	}
	if err := db.Ping(ctx); err != nil {
		return Report{}, fmt.Errorf("database ping failed: %w", err)
	}
	return Report{
		Status:      StatusOK,
		Service:     "minicrm-api",
		Environment: environment,
		Timestamp:   now.UTC().Format(time.RFC3339),
	}, nil
}

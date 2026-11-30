package health

import (
	"context"
	"time"
)

// Check returns the current health report for the service without side effects.
func Check(_ context.Context, environment string, now time.Time) Report {
	return Report{
		Status:      StatusOK,
		Service:     "minicrm-api",
		Environment: environment,
		Timestamp:   now.UTC().Format(time.RFC3339),
	}
}

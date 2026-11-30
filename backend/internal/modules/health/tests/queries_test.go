package tests

import (
	"context"
	"testing"
	"time"

	"github.com/Marhab404/MiniCRM/backend/internal/modules/health"
)

func TestCheck(t *testing.T) {
	fixed := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	report := health.Check(context.Background(), "test", fixed)

	if report.Status != health.StatusOK {
		t.Errorf("expected status %q, got %q", health.StatusOK, report.Status)
	}
	if report.Service != "minicrm-api" {
		t.Errorf("expected service minicrm-api, got %q", report.Service)
	}
	if report.Environment != "test" {
		t.Errorf("expected environment test, got %q", report.Environment)
	}
	if report.Timestamp != "2026-11-30T12:00:00Z" {
		t.Errorf("expected RFC3339 timestamp, got %q", report.Timestamp)
	}
}

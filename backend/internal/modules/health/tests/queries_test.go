package tests

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Marhab404/MiniCRM/backend/internal/modules/health"
)

type stubPinger struct {
	err error
}

func (s stubPinger) Ping(_ context.Context) error {
	return s.err
}

func TestCheckHealthy(t *testing.T) {
	fixed := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	report, err := health.Check(context.Background(), "test", fixed, stubPinger{})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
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

func TestCheckUnhealthy(t *testing.T) {
	fixed := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	if _, err := health.Check(context.Background(), "test", fixed, stubPinger{err: errors.New("down")}); err == nil {
		t.Fatal("expected error when database ping fails")
	}
}

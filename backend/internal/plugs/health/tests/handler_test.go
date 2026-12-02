package tests

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	healthmod "github.com/Marhab404/MiniCRM/backend/internal/modules/health"
	"github.com/Marhab404/MiniCRM/backend/internal/plugs/health"
)

type stubPinger struct {
	err error
}

func (s stubPinger) Ping(_ context.Context) error {
	return s.err
}

func TestHealthHandlerOK(t *testing.T) {
	mux := http.NewServeMux()
	health.RegisterWithPinger(mux, "test", stubPinger{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Fatalf("unexpected content-type: %q", ct)
	}

	var report healthmod.Report
	if err := json.NewDecoder(rec.Body).Decode(&report); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if report.Status != healthmod.StatusOK || report.Environment != "test" {
		t.Fatalf("unexpected health report: %+v", report)
	}
}

func TestHealthHandlerUnavailable(t *testing.T) {
	mux := http.NewServeMux()
	health.RegisterWithPinger(mux, "test", stubPinger{err: errors.New("connection refused")})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 Service Unavailable, got %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json; charset=utf-8" {
		t.Fatalf("unexpected content-type: %q", ct)
	}
}

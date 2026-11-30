package tests

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	healthmod "github.com/Marhab404/MiniCRM/backend/internal/modules/health"
	"github.com/Marhab404/MiniCRM/backend/internal/plugs/health"
)

func TestHealthHandler(t *testing.T) {
	mux := http.NewServeMux()
	health.Register(mux, "test")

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

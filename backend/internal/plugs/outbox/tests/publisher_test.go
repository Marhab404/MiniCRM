package tests

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	outboxmod "github.com/Marhab404/MiniCRM/backend/internal/modules/outbox"
	"github.com/Marhab404/MiniCRM/backend/internal/plugs/outbox"
)

type stubPinger struct {
	err error
}

func (s stubPinger) Ping(_ context.Context) error {
	return s.err
}

type stubStats struct {
	stats outboxmod.QueueStats
}

func (s stubStats) Stats(_ context.Context) (outboxmod.QueueStats, error) {
	return s.stats, nil
}

func TestBuildRecordPreservesKeyPayloadAndSourceHeader(t *testing.T) {
	tenantID := "22222222-2222-4222-8222-222222222222"
	msg := outboxmod.Message{
		ID:          "row-1",
		EventID:     "11111111-1111-4111-8111-111111111111",
		TenantID:    &tenantID,
		Topic:       outboxmod.DefaultTopic,
		EventType:   "company.create",
		Payload:     []byte(`{"event_id":"11111111-1111-4111-8111-111111111111","status":"SUCCESS"}`),
		Attempts:    1,
		MaxAttempts: 5,
	}

	key := []byte(outboxmod.EffectivePartitionKey(msg))
	headers := outboxmod.BuildHeaders(msg)
	rec := outbox.BuildRecord(outboxmod.DefaultTopic, key, msg.Payload, headers)

	if rec.Topic != "saas_events" {
		t.Fatalf("topic = %q, want saas_events", rec.Topic)
	}
	if string(rec.Key) != tenantID {
		t.Fatalf("key = %q, want %q", string(rec.Key), tenantID)
	}
	if string(rec.Value) != string(msg.Payload) {
		t.Fatalf("payload mutated: got %s", string(rec.Value))
	}

	gotHeaders := make(map[string]string, len(rec.Headers))
	for _, h := range rec.Headers {
		gotHeaders[h.Key] = string(h.Value)
	}
	if gotHeaders["source"] != "REAL" || gotHeaders["event_id"] != msg.EventID {
		t.Fatalf("unexpected kafka headers: %+v", gotHeaders)
	}
}

func TestOutboxHealthEndpoints(t *testing.T) {
	tracker := outboxmod.NewHealthTracker()
	tracker.SetRunning(true)
	tracker.RecordPublished(time.Now().UTC())

	stats := stubStats{stats: outboxmod.QueueStats{Pending: 2, Published: 10, Failed: 1}}

	okHandler := outbox.NewHealthHandler(stubPinger{}, stats, stubPinger{}, tracker)

	rrLive := httptest.NewRecorder()
	okHandler.ServeHTTP(rrLive, httptest.NewRequest(http.MethodGet, "/health/live", nil))
	if rrLive.Code != http.StatusOK {
		t.Fatalf("live status = %d, want 200", rrLive.Code)
	}

	rrReady := httptest.NewRecorder()
	okHandler.ServeHTTP(rrReady, httptest.NewRequest(http.MethodGet, "/health/ready", nil))
	if rrReady.Code != http.StatusOK {
		t.Fatalf("ready status = %d, want 200", rrReady.Code)
	}
	var report outbox.ReadinessReport
	_ = json.Unmarshal(rrReady.Body.Bytes(), &report)
	if report.Status != "ok" || report.Queue.Pending != 2 || report.Worker.PublishedTotal != 1 {
		t.Fatalf("unexpected readiness report: %+v", report)
	}

	downHandler := outbox.NewHealthHandler(stubPinger{}, stats, stubPinger{err: errors.New("broker down")}, tracker)
	rrDown := httptest.NewRecorder()
	downHandler.ServeHTTP(rrDown, httptest.NewRequest(http.MethodGet, "/health/ready", nil))
	if rrDown.Code != http.StatusServiceUnavailable {
		t.Fatalf("degraded ready status = %d, want 503", rrDown.Code)
	}
}

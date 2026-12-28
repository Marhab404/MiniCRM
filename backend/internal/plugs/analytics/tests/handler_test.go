package tests

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
	analyticsmod "github.com/Marhab404/MiniCRM/backend/internal/modules/analytics"
	analyticsplug "github.com/Marhab404/MiniCRM/backend/internal/plugs/analytics"
)

type stubPort struct {
	records     []analyticsmod.SnapshotRecord
	demoTenants []analyticsmod.DemoTenantSummary
}

func (s *stubPort) QuerySnapshots(
	_ context.Context,
	tenantID string,
	source string,
	metricKeys []string,
	_ *time.Time,
	_ *time.Time,
) ([]analyticsmod.SnapshotRecord, error) {
	allowed := map[string]bool{}
	for _, k := range metricKeys {
		allowed[k] = true
	}
	var out []analyticsmod.SnapshotRecord
	for _, r := range s.records {
		if r.TenantID == tenantID && r.Source == source && allowed[r.MetricKey] {
			out = append(out, r)
		}
	}
	return out, nil
}

func (s *stubPort) ListDemoTenants(_ context.Context) ([]analyticsmod.DemoTenantSummary, error) {
	return s.demoTenants, nil
}

func (s *stubPort) DemoTenantExists(_ context.Context, tenantID string) (bool, error) {
	for _, d := range s.demoTenants {
		if d.TenantID == tenantID {
			return true, nil
		}
	}
	return false, nil
}

func newMux(port analyticsmod.ReadPort, role string, tenantID string) http.Handler {
	mux := http.NewServeMux()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	requireAuth := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			ctx := core.WithPrincipal(r.Context(), core.Principal{UserID: "u-1"})
			next(w, r.WithContext(ctx))
		}
	}
	requireTenant := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			ctx := core.WithTenantContext(r.Context(), core.TenantContext{TenantID: tenantID, Role: role})
			next(w, r.WithContext(ctx))
		}
	}
	analyticsplug.RegisterWithPort(mux, logger, port, nil, requireAuth, requireTenant)
	return mux
}

func TestAnalyticsHandlersRBACSourceIsolationAndValidation(t *testing.T) {
	now := time.Now().UTC()
	realTID := "11111111-1111-4111-8111-111111111111"
	simTID := "99999999-9999-4999-8999-999999999999"

	port := &stubPort{
		records: []analyticsmod.SnapshotRecord{
			{
				ID:          "1",
				TenantID:    realTID,
				Source:      analyticsmod.SourceReal,
				MetricKey:   analyticsmod.MetricGoldTumbling10m,
				WindowStart: now.Add(-10 * time.Minute),
				WindowEnd:   now,
				MetricValue: json.RawMessage(`{"window_type":"tumbling_10m","event_count":15,"success_count":14,"failure_count":1,"denied_count":0,"success_rate_pct":93.33,"error_rate_pct":6.67,"avg_duration_ms":20,"throughput_events_per_sec":0.025,"active_users":3}`),
				GeneratedAt: now,
				ExportedAt:  now,
			},
			{
				ID:          "2",
				TenantID:    simTID,
				Source:      analyticsmod.SourceSimulated,
				MetricKey:   analyticsmod.MetricGoldSession5m,
				WindowStart: now.Add(-5 * time.Minute),
				WindowEnd:   now,
				MetricValue: json.RawMessage(`{"window_type":"session_5m","event_count":42,"success_count":40,"failure_count":1,"denied_count":1,"success_rate_pct":95.24,"error_rate_pct":4.76,"avg_duration_ms":18,"throughput_events_per_sec":0.14,"active_users":7}`),
				GeneratedAt: now,
				ExportedAt:  now,
			},
		},
		demoTenants: []analyticsmod.DemoTenantSummary{
			{TenantID: simTID, MetricKeys: []string{analyticsmod.MetricGoldSession5m}, LatestGeneratedAt: now, SnapshotCount: 1},
		},
	}

	// MEMBER denied on workspace & demo analytics
	memberMux := newMux(port, "MEMBER", realTID)
	for _, path := range []string{
		"/api/v1/workspaces/current/analytics/activity",
		"/api/v1/workspaces/current/analytics/graph",
		"/api/v1/analytics/demo/tenants",
	} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		memberMux.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("GET %s as MEMBER status = %d, want 403", path, rec.Code)
		}
	}

	adminMux := newMux(port, "ADMIN", realTID)

	// Workspace endpoint rejects source=SIMULATED
	reqBadSrc := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/current/analytics/activity?source=SIMULATED", nil)
	recBadSrc := httptest.NewRecorder()
	adminMux.ServeHTTP(recBadSrc, reqBadSrc)
	if recBadSrc.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 when requesting source=SIMULATED on workspace endpoint, got %d", recBadSrc.Code)
	}

	// Workspace endpoint returns REAL data only
	reqOK := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/current/analytics/activity", nil)
	recOK := httptest.NewRecorder()
	adminMux.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", recOK.Code, recOK.Body.String())
	}
	var actRes analyticsmod.ActivityAnalyticsResponse
	if err := json.Unmarshal(recOK.Body.Bytes(), &actRes); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if actRes.Source != "REAL" || actRes.Summary.TotalEvents != 15 {
		t.Fatalf("unexpected REAL response: %+v", actRes.Summary)
	}

	// Demo endpoint returns SIMULATED data for simTID
	reqDemo := httptest.NewRequest(http.MethodGet, "/api/v1/analytics/demo/activity?demoTenantId="+simTID, nil)
	recDemo := httptest.NewRecorder()
	adminMux.ServeHTTP(recDemo, reqDemo)
	if recDemo.Code != http.StatusOK {
		t.Fatalf("expected 200 for demo activity, got %d (%s)", recDemo.Code, recDemo.Body.String())
	}
	var demoRes analyticsmod.ActivityAnalyticsResponse
	if err := json.Unmarshal(recDemo.Body.Bytes(), &demoRes); err != nil {
		t.Fatalf("unmarshal demo response: %v", err)
	}
	if demoRes.Source != "SIMULATED" || demoRes.Summary.TotalEvents != 42 {
		t.Fatalf("unexpected SIMULATED response: %+v", demoRes.Summary)
	}
}

package tests

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/Marhab404/MiniCRM/backend/internal/modules/analytics"
)

type stubReadPort struct {
	records     []analytics.SnapshotRecord
	demoTenants []analytics.DemoTenantSummary
	lastTenant  string
	lastSource  string
}

func (s *stubReadPort) QuerySnapshots(
	_ context.Context,
	tenantID string,
	source string,
	metricKeys []string,
	from *time.Time,
	to *time.Time,
) ([]analytics.SnapshotRecord, error) {
	s.lastTenant = tenantID
	s.lastSource = source
	allowed := map[string]bool{}
	for _, k := range metricKeys {
		allowed[k] = true
	}
	var out []analytics.SnapshotRecord
	for _, r := range s.records {
		if r.TenantID != tenantID || r.Source != source || !allowed[r.MetricKey] {
			continue
		}
		if from != nil && r.WindowEnd.Before(*from) && r.GeneratedAt.Before(*from) {
			continue
		}
		if to != nil && r.WindowStart.After(*to) && r.GeneratedAt.After(*to) {
			continue
		}
		out = append(out, r)
	}
	return out, nil
}

func (s *stubReadPort) ListDemoTenants(_ context.Context) ([]analytics.DemoTenantSummary, error) {
	return s.demoTenants, nil
}

func (s *stubReadPort) DemoTenantExists(_ context.Context, tenantID string) (bool, error) {
	for _, d := range s.demoTenants {
		if d.TenantID == tenantID {
			return true, nil
		}
	}
	return false, nil
}

func TestActivityQueriesAggregationFreshnessAndRBAC(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 5, 0, 0, time.UTC)
	t1 := "11111111-1111-4111-8111-111111111111"
	simT := "99999999-9999-4999-8999-999999999999"
	wStart := now.Add(-15 * time.Minute)
	wEnd := now.Add(-5 * time.Minute)

	port := &stubReadPort{
		records: []analytics.SnapshotRecord{
			{
				ID:          "snap-1",
				TenantID:    t1,
				Source:      analytics.SourceReal,
				MetricKey:   analytics.MetricGoldTumbling10m,
				WindowStart: wStart,
				WindowEnd:   wEnd,
				MetricValue: json.RawMessage(`{"window_type":"tumbling_10m","event_count":100,"success_count":90,"failure_count":6,"denied_count":4,"success_rate_pct":90,"error_rate_pct":10,"avg_duration_ms":25,"throughput_events_per_sec":0.1667,"active_users":12}`),
				GeneratedAt: now.Add(-2 * time.Minute),
				ExportedAt:  now.Add(-1 * time.Minute),
			},
			{
				ID:          "snap-sim",
				TenantID:    t1,
				Source:      analytics.SourceSimulated,
				MetricKey:   analytics.MetricGoldTumbling10m,
				WindowStart: wStart,
				WindowEnd:   wEnd,
				MetricValue: json.RawMessage(`{"window_type":"tumbling_10m","event_count":999,"success_count":999,"failure_count":0,"denied_count":0,"success_rate_pct":100,"error_rate_pct":0,"avg_duration_ms":1,"throughput_events_per_sec":1,"active_users":99}`),
				GeneratedAt: now,
				ExportedAt:  now,
			},
		},
		demoTenants: []analytics.DemoTenantSummary{
			{TenantID: simT, MetricKeys: []string{analytics.MetricGoldTumbling10m}, LatestGeneratedAt: now, SnapshotCount: 1},
		},
	}

	q := analytics.NewQueriesWithClock(port, func() time.Time { return now }, 300)

	// MEMBER is forbidden
	if _, err := q.GetWorkspaceActivity(context.Background(), t1, "MEMBER", analytics.ActivityFilter{}); !errors.Is(err, analytics.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for MEMBER, got %v", err)
	}

	// Validation error on invalid status
	if _, err := q.GetWorkspaceActivity(context.Background(), t1, "ADMIN", analytics.ActivityFilter{Status: "BOGUS"}); err == nil {
		t.Fatal("expected ValidationErrors for invalid status")
	}

	// MANAGER succeeds and receives strictly REAL rows (never SIMULATED even on shared tenant ID)
	res, err := q.GetWorkspaceActivity(context.Background(), t1, "MANAGER", analytics.ActivityFilter{Status: "FAILURE"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if port.lastSource != analytics.SourceReal {
		t.Fatalf("expected REAL source query, got %s", port.lastSource)
	}
	if res.Summary.TotalEvents != 100 || res.Summary.FilteredEvents != 6 {
		t.Fatalf("unexpected summary totals: %+v", res.Summary)
	}
	if res.Freshness.IsStale || res.Freshness.AgeSeconds != 120 {
		t.Fatalf("unexpected freshness: %+v", res.Freshness)
	}

	// Unknown demo tenant returns ErrDemoTenantNotFound
	if _, err := q.GetDemoActivity(context.Background(), t1, "ADMIN", analytics.ActivityFilter{}); !errors.Is(err, analytics.ErrDemoTenantNotFound) {
		t.Fatalf("expected ErrDemoTenantNotFound when passing non-demo tenant, got %v", err)
	}
}

func TestGraphQueriesFilteringAndStaleFreshness(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	t1 := "11111111-1111-4111-8111-111111111111"

	topoJSON := `{
		"snapshot_id":"crm19_v1",
		"truncated":false,
		"total_nodes":3,
		"total_edges":2,
		"resource_types":["company","deal"],
		"actions":["company.create","deal.list"],
		"nodes":[
			{"id":"REAL:t1:USER:u1","vertex_type":"USER","entity_id":"u1","label":"u1","in_degree":0,"out_degree":2,"degree":2,"pagerank_score":0.5},
			{"id":"REAL:t1:RESOURCE:company:c1","vertex_type":"RESOURCE","entity_id":"c1","resource_type":"company","label":"company:c1","in_degree":1,"out_degree":0,"degree":1,"pagerank_score":1.2},
			{"id":"REAL:t1:RESOURCE:deal:d1","vertex_type":"RESOURCE","entity_id":"d1","resource_type":"deal","label":"deal:d1","in_degree":1,"out_degree":0,"degree":1,"pagerank_score":0.9}
		],
		"edges":[
			{"src":"REAL:t1:USER:u1","dst":"REAL:t1:RESOURCE:company:c1","relationship":"ACCESSED","is_authorized_edge":false,"event_count":4,"actions":["company.create"]},
			{"src":"REAL:t1:USER:u1","dst":"REAL:t1:RESOURCE:deal:d1","relationship":"ACCESSED","is_authorized_edge":false,"event_count":2,"actions":["deal.list"]}
		]
	}`

	port := &stubReadPort{
		records: []analytics.SnapshotRecord{
			{
				ID:          "topo-1",
				TenantID:    t1,
				Source:      analytics.SourceReal,
				MetricKey:   analytics.MetricGraphTopology,
				WindowStart: time.Unix(0, 0).UTC(),
				WindowEnd:   time.Unix(0, 0).UTC(),
				MetricValue: json.RawMessage(topoJSON),
				GeneratedAt: now.Add(-10 * time.Minute),
				ExportedAt:  now.Add(-9 * time.Minute),
			},
			{
				ID:          "anom-1",
				TenantID:    t1,
				Source:      analytics.SourceReal,
				MetricKey:   analytics.MetricGraphXAnomaly,
				WindowStart: time.Unix(0, 0).UTC(),
				WindowEnd:   time.Unix(0, 0).UTC(),
				MetricValue: json.RawMessage(`{"classification":"REVIEW_SIGNAL","signals":[{"signal_id":"s1","signal_type":"UNAUTHORIZED_RESOURCE_ACCESS","severity":"HIGH","vertex_id":"REAL:t1:USER:u1","entity_id":"REAL:t1:RESOURCE:company:c1","metric_value":4,"details":"Roles [MEMBER] lack CAN_ACCESS for company actions [company.create]"}]}`),
				GeneratedAt: now.Add(-10 * time.Minute),
				ExportedAt:  now.Add(-9 * time.Minute),
			},
		},
	}

	q := analytics.NewQueriesWithClock(port, func() time.Time { return now }, 300)
	res, err := q.GetWorkspaceGraph(context.Background(), t1, "ADMIN", analytics.GraphFilter{
		ResourceType: "company",
		Action:       "company.create",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !res.Freshness.IsStale {
		t.Fatal("expected stale=true when age is 600s > 300s")
	}
	if len(res.Nodes) != 2 || len(res.Edges) != 1 {
		t.Fatalf("expected filtered subgraph 2 nodes & 1 edge, got %d nodes & %d edges", len(res.Nodes), len(res.Edges))
	}
	if len(res.Anomalies) != 1 {
		t.Fatalf("expected 1 matching anomaly, got %d", len(res.Anomalies))
	}
}

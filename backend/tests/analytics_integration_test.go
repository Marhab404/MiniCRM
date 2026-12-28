package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/Marhab404/MiniCRM/backend/internal/app"
	"github.com/Marhab404/MiniCRM/backend/internal/core"
	analyticsmod "github.com/Marhab404/MiniCRM/backend/internal/modules/analytics"
	"github.com/Marhab404/MiniCRM/backend/migrations"
)

func TestAnalyticsPostgreSQLIntegration(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("DATABASE_URL not set; skipping analytics integration test")
	}

	cfg, err := core.LoadConfig()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	cfg.AuthRateLimit = 100

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := core.NewPool(ctx, cfg)
	if err != nil {
		t.Fatalf("new pool: %v", err)
	}
	defer pool.Close()

	if _, err := core.MigrateUp(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate up: %v", err)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := httptest.NewServer(app.NewRouter(cfg, logger, pool))
	defer srv.Close()

	suffix := time.Now().Format("150405.000000")
	adminEmail := "ana-admin-" + suffix + "@example.com"
	memberEmail := "ana-member-" + suffix + "@example.com"
	slugA := "ana-ws-a-" + time.Now().Format("150405")
	slugB := "ana-ws-b-" + time.Now().Format("150405")
	simTID := "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee"

	var wsAID, wsBID, adminID, memberID string
	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM analytics_snapshots WHERE tenant_id IN ($1::uuid, $2::uuid, $3::uuid)`, nullSafeUUID(wsAID), nullSafeUUID(wsBID), simTID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM event_outbox WHERE tenant_id IN ($1::uuid, $2::uuid) OR payload::text LIKE '%' || $3 || '%' OR payload::text LIKE '%' || $4 || '%'`, nullSafeUUID(wsAID), nullSafeUUID(wsBID), nullSafeUUID(adminID), nullSafeUUID(memberID))
		_, _ = pool.Exec(context.Background(), `DELETE FROM activity_events WHERE tenant_id IN ($1::uuid, $2::uuid) OR user_id IN ($3::uuid, $4::uuid)`, nullSafeUUID(wsAID), nullSafeUUID(wsBID), nullSafeUUID(adminID), nullSafeUUID(memberID))
		_, _ = pool.Exec(context.Background(), `DELETE FROM memberships WHERE tenant_id IN ($1::uuid, $2::uuid)`, nullSafeUUID(wsAID), nullSafeUUID(wsBID))
		_, _ = pool.Exec(context.Background(), `DELETE FROM tenants WHERE id IN ($1::uuid, $2::uuid)`, nullSafeUUID(wsAID), nullSafeUUID(wsBID))
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id IN ($1::uuid, $2::uuid)`, nullSafeUUID(adminID), nullSafeUUID(memberID))
	}()

	newClient := func() *http.Client {
		jar, _ := cookiejar.New(nil)
		return &http.Client{Jar: jar}
	}

	doReq := func(c *http.Client, method, path string, payload any, tenantID string) *http.Response {
		var bodyReader io.Reader
		if payload != nil {
			b, _ := json.Marshal(payload)
			bodyReader = bytes.NewReader(b)
		}
		req, _ := http.NewRequest(method, srv.URL+path, bodyReader)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", cfg.AllowedOrigins[0])
		req.Header.Set("X-CSRF-Protection", "1")
		if tenantID != "" {
			req.Header.Set("X-Tenant-ID", tenantID)
		}
		resp, err := c.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		return resp
	}

	adminClient := newClient()
	rReg := doReq(adminClient, http.MethodPost, "/api/v1/auth/register", map[string]any{"name": "Admin", "email": adminEmail, "password": "Password123!"}, "")
	if rReg.StatusCode != http.StatusCreated {
		t.Fatalf("register admin status = %d", rReg.StatusCode)
	}
	var regPayload struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(rReg.Body).Decode(&regPayload)
	_ = rReg.Body.Close()
	adminID = regPayload.ID

	rWsA := doReq(adminClient, http.MethodPost, "/api/v1/workspaces", map[string]any{"name": "WS A", "slug": slugA}, "")
	var wsAPayload struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(rWsA.Body).Decode(&wsAPayload)
	_ = rWsA.Body.Close()
	wsAID = wsAPayload.ID

	rWsB := doReq(adminClient, http.MethodPost, "/api/v1/workspaces", map[string]any{"name": "WS B", "slug": slugB}, "")
	var wsBPayload struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(rWsB.Body).Decode(&wsBPayload)
	_ = rWsB.Body.Close()
	wsBID = wsBPayload.ID

	memClient := newClient()
	rMem := doReq(memClient, http.MethodPost, "/api/v1/auth/register", map[string]any{"name": "Member", "email": memberEmail, "password": "Password123!"}, "")
	var memPayload struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(rMem.Body).Decode(&memPayload)
	_ = rMem.Body.Close()
	memberID = memPayload.ID

	rAddMem := doReq(adminClient, http.MethodPost, "/api/v1/workspaces/current/members", map[string]any{"email": memberEmail, "role": "MEMBER"}, wsAID)
	_ = rAddMem.Body.Close()
	if rAddMem.StatusCode != http.StatusCreated {
		t.Fatalf("add member status = %d", rAddMem.StatusCode)
	}

	// Seed REAL snapshots in wsA and wsB, plus SIMULATED snapshot in simTID (and a stray SIMULATED in wsA)
	now := time.Now().UTC()
	wStart := now.Add(-10 * time.Minute)
	if _, err := pool.Exec(ctx, `
		INSERT INTO analytics_snapshots (tenant_id, source, metric_key, window_start, window_end, metric_value, generated_at)
		VALUES
			($1::uuid, 'REAL', 'gold.kpi_tumbling_10m', $4, $5, '{"window_type":"tumbling_10m","event_count":33,"success_count":30,"failure_count":2,"denied_count":1,"success_rate_pct":90.91,"error_rate_pct":9.09,"avg_duration_ms":21.5,"throughput_events_per_sec":0.055,"active_users":5}'::jsonb, $5),
			($1::uuid, 'SIMULATED', 'gold.kpi_tumbling_10m', $4, $5, '{"window_type":"tumbling_10m","event_count":888,"success_count":888,"failure_count":0,"denied_count":0,"success_rate_pct":100,"error_rate_pct":0,"avg_duration_ms":1,"throughput_events_per_sec":1,"active_users":99}'::jsonb, $5),
			($2::uuid, 'REAL', 'gold.kpi_tumbling_10m', $4, $5, '{"window_type":"tumbling_10m","event_count":77,"success_count":70,"failure_count":7,"denied_count":0,"success_rate_pct":90.91,"error_rate_pct":9.09,"avg_duration_ms":19,"throughput_events_per_sec":0.12,"active_users":9}'::jsonb, $5),
			($3::uuid, 'SIMULATED', 'gold.kpi_session_5m', $4, $5, '{"window_type":"session_5m","event_count":45,"success_count":44,"failure_count":1,"denied_count":0,"success_rate_pct":97.78,"error_rate_pct":2.22,"avg_duration_ms":15,"throughput_events_per_sec":0.075,"active_users":6}'::jsonb, $5)
	`, wsAID, wsBID, simTID, wStart, now); err != nil {
		t.Fatalf("seed analytics_snapshots: %v", err)
	}

	// 1. MEMBER receives 403 Forbidden
	respMem := doReq(memClient, http.MethodGet, "/api/v1/workspaces/current/analytics/activity", nil, wsAID)
	_ = respMem.Body.Close()
	if respMem.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for MEMBER, got %d", respMem.StatusCode)
	}

	// 2. Admin receives ONLY wsA REAL snapshot (33 events, never wsB 77 or SIMULATED 888)
	respAdm := doReq(adminClient, http.MethodGet, "/api/v1/workspaces/current/analytics/activity", nil, wsAID)
	var actRes analyticsmod.ActivityAnalyticsResponse
	_ = json.NewDecoder(respAdm.Body).Decode(&actRes)
	_ = respAdm.Body.Close()
	if respAdm.StatusCode != http.StatusOK || actRes.Summary.TotalEvents != 33 || actRes.Source != "REAL" {
		t.Fatalf("unexpected workspace analytics response: status=%d summary=%+v", respAdm.StatusCode, actRes.Summary)
	}

	// 3. Demo tenants excludes wsA (because wsA is in tenants) and includes simTID
	respDemoList := doReq(adminClient, http.MethodGet, "/api/v1/analytics/demo/tenants", nil, wsAID)
	var demoList struct {
		Tenants []analyticsmod.DemoTenantSummary `json:"tenants"`
	}
	_ = json.NewDecoder(respDemoList.Body).Decode(&demoList)
	_ = respDemoList.Body.Close()
	foundSim, foundReal := false, false
	for _, dt := range demoList.Tenants {
		if dt.TenantID == simTID {
			foundSim = true
		}
		if dt.TenantID == wsAID {
			foundReal = true
		}
	}
	if !foundSim || foundReal {
		t.Fatalf("demo tenant isolation violated: foundSim=%v foundReal=%v", foundSim, foundReal)
	}

	// 4. Requesting wsAID on demo endpoint returns 404
	respDemoLeak := doReq(adminClient, http.MethodGet, "/api/v1/analytics/demo/activity?demoTenantId="+wsAID, nil, wsAID)
	_ = respDemoLeak.Body.Close()
	if respDemoLeak.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 when querying real workspace on demo endpoint, got %d", respDemoLeak.StatusCode)
	}
}

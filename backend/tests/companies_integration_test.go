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
	compmod "github.com/Marhab404/MiniCRM/backend/internal/modules/companies"
	"github.com/Marhab404/MiniCRM/backend/migrations"
)

func TestCompaniesPostgreSQLIntegrationAndIsolation(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("DATABASE_URL not set; skipping companies integration test")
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
	adminEmail := "comp-admin-" + suffix + "@example.com"
	mgrEmail := "comp-mgr-" + suffix + "@example.com"
	memEmail := "comp-mem-" + suffix + "@example.com"
	otherEmail := "comp-other-" + suffix + "@example.com"
	slugA := "comp-ws-a-" + time.Now().Format("150405")
	slugB := "comp-ws-b-" + time.Now().Format("150405")

	var wsAID, wsBID, adminID, mgrID, memID, otherID string

	defer func() {
		_, _ = pool.Exec(ctx, `DELETE FROM companies WHERE tenant_id IN ($1::uuid, $2::uuid)`, nullSafeUUID(wsAID), nullSafeUUID(wsBID))
		_, _ = pool.Exec(ctx, `DELETE FROM event_outbox WHERE tenant_id IN ($1::uuid, $2::uuid) OR payload::text LIKE '%' || $3 || '%' OR payload::text LIKE '%' || $4 || '%' OR payload::text LIKE '%' || $5 || '%' OR payload::text LIKE '%' || $6 || '%'`,
			nullSafeUUID(wsAID), nullSafeUUID(wsBID), nullSafeUUID(adminID), nullSafeUUID(mgrID), nullSafeUUID(memID), nullSafeUUID(otherID))
		_, _ = pool.Exec(ctx, `DELETE FROM activity_events WHERE tenant_id IN ($1::uuid, $2::uuid) OR user_id IN ($3::uuid, $4::uuid, $5::uuid, $6::uuid)`,
			nullSafeUUID(wsAID), nullSafeUUID(wsBID), nullSafeUUID(adminID), nullSafeUUID(mgrID), nullSafeUUID(memID), nullSafeUUID(otherID))
		_, _ = pool.Exec(ctx, `DELETE FROM memberships WHERE tenant_id IN (SELECT id FROM tenants WHERE slug IN ($1, $2))`, slugA, slugB)
		_, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE slug IN ($1, $2)`, slugA, slugB)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE email IN ($1, $2, $3, $4)`, adminEmail, mgrEmail, memEmail, otherEmail)
	}()

	newClient := func() *http.Client {
		jar, _ := cookiejar.New(nil)
		return &http.Client{Jar: jar}
	}

	doReq := func(client *http.Client, method, path string, payload any, tenantID string) *http.Response {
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
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s failed: %v", method, path, err)
		}
		return resp
	}

	registerUser := func(client *http.Client, name, email string) string {
		resp := doReq(client, http.MethodPost, "/api/v1/auth/register", map[string]string{
			"name":     name,
			"email":    email,
			"password": "Password123!",
		}, "")
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("register %s status = %d", email, resp.StatusCode)
		}
		var out struct {
			ID string `json:"id"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return out.ID
	}

	adminClient := newClient()
	adminID = registerUser(adminClient, "Admin", adminEmail)
	mgrClient := newClient()
	mgrID = registerUser(mgrClient, "Manager", mgrEmail)
	memClient := newClient()
	memID = registerUser(memClient, "Member", memEmail)
	otherClient := newClient()
	otherID = registerUser(otherClient, "Other", otherEmail)

	wsAResp := doReq(adminClient, http.MethodPost, "/api/v1/workspaces", map[string]string{"name": "Alpha", "slug": slugA}, "")
	var wsA struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(wsAResp.Body).Decode(&wsA)
	wsAResp.Body.Close()
	wsAID = wsA.ID

	wsBResp := doReq(otherClient, http.MethodPost, "/api/v1/workspaces", map[string]string{"name": "Beta", "slug": slugB}, "")
	var wsB struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(wsBResp.Body).Decode(&wsB)
	wsBResp.Body.Close()
	wsBID = wsB.ID

	addMgr := doReq(adminClient, http.MethodPost, "/api/v1/workspaces/current/members", map[string]string{"email": mgrEmail, "role": "MANAGER"}, wsAID)
	addMgr.Body.Close()
	addMem := doReq(adminClient, http.MethodPost, "/api/v1/workspaces/current/members", map[string]string{"email": memEmail, "role": "MEMBER"}, wsAID)
	addMem.Body.Close()

	// MANAGER creates two companies cleanly.
	createC1 := doReq(mgrClient, http.MethodPost, "/api/v1/workspaces/current/companies", map[string]string{
		"name":     "Zeta Cloud",
		"industry": "Software",
		"website":  "https://zeta.example.com",
		"email":    "hello@zeta.example.com",
		"phone":    "+1-555-0100",
		"address":  "100 Main St",
	}, wsAID)
	var c1 compmod.Company
	_ = json.NewDecoder(createC1.Body).Decode(&c1)
	createC1.Body.Close()
	if createC1.StatusCode != http.StatusCreated {
		t.Fatalf("create c1 status = %d", createC1.StatusCode)
	}

	createC2 := doReq(adminClient, http.MethodPost, "/api/v1/workspaces/current/companies", map[string]string{
		"name":     "Alpha Retail",
		"industry": "Retail",
		"website":  "https://alpha.example.com",
	}, wsAID)
	var c2 compmod.Company
	_ = json.NewDecoder(createC2.Body).Decode(&c2)
	createC2.Body.Close()
	if createC2.StatusCode != http.StatusCreated {
		t.Fatalf("create c2 status = %d", createC2.StatusCode)
	}

	// MEMBER lists (sorted by name asc), filters by industry & query, reads detail -> 200; cannot create/update/delete -> 403.
	listResp := doReq(memClient, http.MethodGet, "/api/v1/workspaces/current/companies?sortBy=name&sortDir=asc&page=1&pageSize=10", nil, wsAID)
	var listRes compmod.ListResult
	_ = json.NewDecoder(listResp.Body).Decode(&listRes)
	listResp.Body.Close()
	if listResp.StatusCode != http.StatusOK || listRes.Total != 2 || listRes.Companies[0].Name != "Alpha Retail" {
		t.Fatalf("unexpected sorted list: status=%d res=%+v", listResp.StatusCode, listRes)
	}

	filterResp := doReq(memClient, http.MethodGet, "/api/v1/workspaces/current/companies?q=zeta&industry=software", nil, wsAID)
	var filtered compmod.ListResult
	_ = json.NewDecoder(filterResp.Body).Decode(&filtered)
	filterResp.Body.Close()
	if filterResp.StatusCode != http.StatusOK || filtered.Total != 1 || filtered.Companies[0].ID != c1.ID {
		t.Fatalf("unexpected filtered list: status=%d res=%+v", filterResp.StatusCode, filtered)
	}

	memCreate := doReq(memClient, http.MethodPost, "/api/v1/workspaces/current/companies", map[string]string{"name": "Forbidden Co"}, wsAID)
	memCreate.Body.Close()
	if memCreate.StatusCode != http.StatusForbidden {
		t.Fatalf("member create status = %d, want 403", memCreate.StatusCode)
	}

	// Cross-tenant isolation: Workspace B owner cannot read or mutate Workspace A company.
	crossGet := doReq(otherClient, http.MethodGet, "/api/v1/workspaces/current/companies/"+c1.ID, nil, wsBID)
	crossGet.Body.Close()
	if crossGet.StatusCode != http.StatusNotFound {
		t.Fatalf("cross-tenant get status = %d, want 404", crossGet.StatusCode)
	}

	crossList := doReq(otherClient, http.MethodGet, "/api/v1/workspaces/current/companies", nil, wsAID)
	crossList.Body.Close()
	if crossList.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-tenant header access status = %d, want 403", crossList.StatusCode)
	}

	// Update & Delete C1 as MANAGER/ADMIN.
	updResp := doReq(mgrClient, http.MethodPatch, "/api/v1/workspaces/current/companies/"+c1.ID, map[string]string{
		"name":     "Zeta Cloud v2",
		"industry": "Software",
	}, wsAID)
	updResp.Body.Close()
	if updResp.StatusCode != http.StatusOK {
		t.Fatalf("update status = %d", updResp.StatusCode)
	}

	delResp := doReq(adminClient, http.MethodDelete, "/api/v1/workspaces/current/companies/"+c1.ID, nil, wsAID)
	delResp.Body.Close()
	if delResp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete status = %d", delResp.StatusCode)
	}

	// Verify company.create, company.update, company.delete events & matching outbox rows exist atomically.
	var companyAuditCount int
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM activity_events ae
		INNER JOIN event_outbox eo ON eo.event_id = ae.event_id
		WHERE ae.tenant_id = $1::uuid AND ae.resource_type = 'company' AND eo.status = 'PENDING'
	`, wsAID).Scan(&companyAuditCount); err != nil {
		t.Fatalf("query company audit outbox: %v", err)
	}
	// Expect: 2 creates + 1 DENIED create + 1 update + 1 delete = 5 events.
	if companyAuditCount != 5 {
		t.Fatalf("expected 5 atomic company audit+outbox rows, got %d", companyAuditCount)
	}
}

package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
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
	contmod "github.com/Marhab404/MiniCRM/backend/internal/modules/contacts"
	dealmod "github.com/Marhab404/MiniCRM/backend/internal/modules/deals"
	"github.com/Marhab404/MiniCRM/backend/migrations"
)

func TestDealsPostgreSQLIntegrationAndPipelineWorkflow(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("DATABASE_URL not set; skipping deals integration test")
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
	adminEmail := "dl-admin-" + suffix + "@example.com"
	mgrEmail := "dl-mgr-" + suffix + "@example.com"
	memEmail := "dl-mem-" + suffix + "@example.com"
	otherEmail := "dl-other-" + suffix + "@example.com"
	slugA := "dl-ws-a-" + time.Now().Format("150405")
	slugB := "dl-ws-b-" + time.Now().Format("150405")

	var wsAID, wsBID, adminID, mgrID, memID, otherID string

	defer func() {
		_, _ = pool.Exec(ctx, `DELETE FROM deals WHERE tenant_id IN ($1::uuid, $2::uuid)`, nullSafeUUID(wsAID), nullSafeUUID(wsBID))
		_, _ = pool.Exec(ctx, `DELETE FROM contacts WHERE tenant_id IN ($1::uuid, $2::uuid)`, nullSafeUUID(wsAID), nullSafeUUID(wsBID))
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
			t.Fatalf("register %s failed with %d", email, resp.StatusCode)
		}
		var out struct {
			ID string `json:"id"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return out.ID
	}

	createWorkspace := func(client *http.Client, name, slug string) string {
		resp := doReq(client, http.MethodPost, "/api/v1/workspaces", map[string]string{
			"name": name,
			"slug": slug,
		}, "")
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("create workspace %s failed with %d", slug, resp.StatusCode)
		}
		var out struct {
			ID string `json:"id"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return out.ID
	}

	adminClient := newClient()
	mgrClient := newClient()
	memClient := newClient()
	otherClient := newClient()

	adminID = registerUser(adminClient, "Deal Admin", adminEmail)
	mgrID = registerUser(mgrClient, "Deal Manager", mgrEmail)
	memID = registerUser(memClient, "Deal Member", memEmail)
	otherID = registerUser(otherClient, "Other Admin", otherEmail)

	wsAID = createWorkspace(adminClient, "Workspace A", slugA)
	wsBID = createWorkspace(otherClient, "Workspace B", slugB)

	for _, member := range []struct {
		email string
		role  string
	}{
		{mgrEmail, "MANAGER"},
		{memEmail, "MEMBER"},
	} {
		resp := doReq(adminClient, http.MethodPost, "/api/v1/workspaces/current/members", map[string]string{
			"email": member.email,
			"role":  member.role,
		}, wsAID)
		resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("add member %s failed with %d", member.email, resp.StatusCode)
		}
	}

	// Create company + contact in Workspace A and company + contact in Workspace B.
	respCompA := doReq(adminClient, http.MethodPost, "/api/v1/workspaces/current/companies", compmod.CompanyFields{Name: "Northwind Trading"}, wsAID)
	var compA compmod.Company
	_ = json.NewDecoder(respCompA.Body).Decode(&compA)
	respCompA.Body.Close()

	respContA := doReq(adminClient, http.MethodPost, "/api/v1/workspaces/current/contacts", contmod.ContactFields{
		CompanyID: compA.ID,
		FirstName: "Ada",
		LastName:  "Lovelace",
		Email:     "ada@northwind.test",
	}, wsAID)
	var contA contmod.Contact
	_ = json.NewDecoder(respContA.Body).Decode(&contA)
	respContA.Body.Close()

	respCompB := doReq(otherClient, http.MethodPost, "/api/v1/workspaces/current/companies", compmod.CompanyFields{Name: "Rival Holdings"}, wsBID)
	var compB compmod.Company
	_ = json.NewDecoder(respCompB.Body).Decode(&compB)
	respCompB.Body.Close()

	// Cross-tenant company, contact, or assignee must fail with 422.
	for _, bad := range []dealmod.DealFields{
		{Title: "Cross Company", Stage: dealmod.StageNew, AmountCents: 1000, CompanyID: compB.ID},
		{Title: "Cross Assignee", Stage: dealmod.StageNew, AmountCents: 1000, AssignedToUserID: otherID},
	} {
		r := doReq(mgrClient, http.MethodPost, "/api/v1/workspaces/current/deals", bad, wsAID)
		r.Body.Close()
		if r.StatusCode != http.StatusUnprocessableEntity {
			t.Fatalf("expected 422 for cross-tenant relation %q, got %d", bad.Title, r.StatusCode)
		}
	}

	// MEMBER cannot create deals (403 Denied + standalone audit recorded).
	respMemCreate := doReq(memClient, http.MethodPost, "/api/v1/workspaces/current/deals", dealmod.DealFields{
		Title:       "Unauthorized Deal",
		AmountCents: 15000,
	}, wsAID)
	respMemCreate.Body.Close()
	if respMemCreate.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for MEMBER deal create, got %d", respMemCreate.StatusCode)
	}

	// MANAGER creates first deal in Workspace A with zero amount initially, then second deal directly WON? No, lost deal!
	respCreate := doReq(mgrClient, http.MethodPost, "/api/v1/workspaces/current/deals", dealmod.DealFields{
		Title:             "Enterprise License",
		Stage:             dealmod.StageNew,
		AmountCents:       0,
		ExpectedCloseDate: "2026-12-31",
		AssignedToUserID:  mgrID,
		CompanyID:         compA.ID,
		ContactID:         contA.ID,
	}, wsAID)
	if respCreate.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 on create deal, got %d", respCreate.StatusCode)
	}
	var deal1 dealmod.Deal
	_ = json.NewDecoder(respCreate.Body).Decode(&deal1)
	respCreate.Body.Close()
	if deal1.CompanyName != "Northwind Trading" || deal1.AssignedToName != "Deal Manager" || deal1.ContactName != "Ada Lovelace" {
		t.Fatalf("unexpected joined display names on deal1: %+v", deal1)
	}

	// Closing zero-amount deal as WON must fail with 422.
	respZeroWon := doReq(mgrClient, http.MethodPatch, "/api/v1/workspaces/current/deals/"+deal1.ID+"/stage", dealmod.StageTransitionInput{
		Stage: dealmod.StageWon,
	}, wsAID)
	respZeroWon.Body.Close()
	if respZeroWon.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 when closing zero-amount deal as WON, got %d", respZeroWon.StatusCode)
	}

	// Advance NEW -> NEGOTIATION and update amount to 500000 ($5,000.00), then WON.
	respStage1 := doReq(mgrClient, http.MethodPatch, "/api/v1/workspaces/current/deals/"+deal1.ID+"/stage", dealmod.StageTransitionInput{
		Stage: dealmod.StageNegotiation,
	}, wsAID)
	respStage1.Body.Close()
	if respStage1.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 advancing to NEGOTIATION, got %d", respStage1.StatusCode)
	}

	respUpdate := doReq(mgrClient, http.MethodPatch, "/api/v1/workspaces/current/deals/"+deal1.ID, dealmod.DealFields{
		Title:             deal1.Title,
		Stage:             dealmod.StageNegotiation,
		AmountCents:       500000,
		ExpectedCloseDate: "2026-12-31",
		AssignedToUserID:  mgrID,
		CompanyID:         compA.ID,
		ContactID:         contA.ID,
	}, wsAID)
	respUpdate.Body.Close()
	if respUpdate.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 updating deal amount, got %d", respUpdate.StatusCode)
	}

	respWin := doReq(mgrClient, http.MethodPatch, "/api/v1/workspaces/current/deals/"+deal1.ID+"/stage", dealmod.StageTransitionInput{
		Stage: dealmod.StageWon,
	}, wsAID)
	if respWin.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 closing deal as WON, got %d", respWin.StatusCode)
	}
	var wonDeal dealmod.Deal
	_ = json.NewDecoder(respWin.Body).Decode(&wonDeal)
	respWin.Body.Close()
	if wonDeal.ClosedAt == nil {
		t.Fatalf("expected ClosedAt timestamp to be recorded on WON deal")
	}

	// Reopening closed WON deal must fail with 409 Conflict.
	respReopen := doReq(mgrClient, http.MethodPatch, "/api/v1/workspaces/current/deals/"+deal1.ID+"/stage", dealmod.StageTransitionInput{
		Stage: dealmod.StageContacted,
	}, wsAID)
	respReopen.Body.Close()
	if respReopen.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 when modifying stage of closed deal, got %d", respReopen.StatusCode)
	}

	// Create a LOST deal and an open CONTACTED deal for KPI checks.
	respLost := doReq(adminClient, http.MethodPost, "/api/v1/workspaces/current/deals", dealmod.DealFields{
		Title:       "Lost Pilot",
		Stage:       dealmod.StageLost,
		AmountCents: 100000,
	}, wsAID)
	respLost.Body.Close()
	if respLost.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 creating LOST deal, got %d", respLost.StatusCode)
	}

	respOpen := doReq(adminClient, http.MethodPost, "/api/v1/workspaces/current/deals", dealmod.DealFields{
		Title:       "Open Expansion",
		Stage:       dealmod.StageContacted,
		AmountCents: 250000,
	}, wsAID)
	respOpen.Body.Close()
	if respOpen.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 creating CONTACTED deal, got %d", respOpen.StatusCode)
	}

	// MEMBER can read deal detail + chronological status history and pipeline KPIs.
	respDetail := doReq(memClient, http.MethodGet, "/api/v1/workspaces/current/deals/"+deal1.ID, nil, wsAID)
	if respDetail.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for MEMBER deal detail, got %d", respDetail.StatusCode)
	}
	var detail dealmod.DealDetail
	_ = json.NewDecoder(respDetail.Body).Decode(&detail)
	respDetail.Body.Close()
	if len(detail.History) != 3 {
		t.Fatalf("expected 3 status history entries (init, NEGOTIATION, WON), got %d", len(detail.History))
	}

	respSummary := doReq(memClient, http.MethodGet, "/api/v1/workspaces/current/deals/summary", nil, wsAID)
	if respSummary.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for MEMBER summary, got %d", respSummary.StatusCode)
	}
	var kpis dealmod.PipelineKPIs
	_ = json.NewDecoder(respSummary.Body).Decode(&kpis)
	respSummary.Body.Close()
	if kpis.TotalDeals != 3 || kpis.OpenDeals != 1 || kpis.WonDeals != 1 || kpis.LostDeals != 1 ||
		kpis.TotalValueCents != 850000 || kpis.OpenValueCents != 250000 || kpis.WonValueCents != 500000 || kpis.ConversionRate != 50 {
		t.Fatalf("unexpected KPIs: %+v", kpis)
	}

	// Workspace B cannot view Workspace A deal (404).
	respCrossGet := doReq(otherClient, http.MethodGet, "/api/v1/workspaces/current/deals/"+deal1.ID, nil, wsBID)
	respCrossGet.Body.Close()
	if respCrossGet.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for cross-tenant deal read, got %d", respCrossGet.StatusCode)
	}

	// Atomic audit + outbox records verified for deal actions without sensitive PII/amounts.
	var auditCount int
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM activity_events ae
		INNER JOIN event_outbox eo ON eo.event_id = ae.event_id
		WHERE ae.tenant_id = $1::uuid AND ae.resource_type = 'deal' AND eo.status = 'PENDING'
	`, wsAID).Scan(&auditCount); err != nil {
		t.Fatalf("query deal audit outbox: %v", err)
	}
	if auditCount < 5 {
		t.Fatalf("expected >= 5 atomic deal audit+outbox rows, got %d", auditCount)
	}

	var leakCount int
	_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM event_outbox WHERE tenant_id = $1 AND (payload::text LIKE '%Enterprise License%' OR payload::text LIKE '%500000%')`, wsAID).Scan(&leakCount)
	if leakCount != 0 {
		t.Fatalf("expected zero deal title/amount leaks in outbox payload, found %d", leakCount)
	}

	// Deleting associated company sets company_id NULL without deleting the deal.
	respDelComp := doReq(adminClient, http.MethodDelete, fmt.Sprintf("/api/v1/workspaces/current/companies/%s", compA.ID), nil, wsAID)
	respDelComp.Body.Close()
	if respDelComp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 deleting company, got %d", respDelComp.StatusCode)
	}
	var nullCheck dealmod.DealDetail
	respAfterCompDel := doReq(adminClient, http.MethodGet, "/api/v1/workspaces/current/deals/"+deal1.ID, nil, wsAID)
	_ = json.NewDecoder(respAfterCompDel.Body).Decode(&nullCheck)
	respAfterCompDel.Body.Close()
	if nullCheck.Deal.CompanyID != "" {
		t.Fatalf("expected deal.CompanyID to be cleared on company delete, got %q", nullCheck.Deal.CompanyID)
	}
}

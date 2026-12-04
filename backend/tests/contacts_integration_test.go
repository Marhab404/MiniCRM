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
	contmod "github.com/Marhab404/MiniCRM/backend/internal/modules/contacts"
	"github.com/Marhab404/MiniCRM/backend/migrations"
)

func TestContactsPostgreSQLIntegrationAndCompanyAssociation(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("DATABASE_URL not set; skipping contacts integration test")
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
	adminEmail := "ct-admin-" + suffix + "@example.com"
	mgrEmail := "ct-mgr-" + suffix + "@example.com"
	memEmail := "ct-mem-" + suffix + "@example.com"
	otherEmail := "ct-other-" + suffix + "@example.com"
	slugA := "ct-ws-a-" + time.Now().Format("150405")
	slugB := "ct-ws-b-" + time.Now().Format("150405")

	var wsAID, wsBID, adminID, mgrID, memID, otherID string

	defer func() {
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

	// Create Company A in wsA and Company B in wsB.
	cAResp := doReq(adminClient, http.MethodPost, "/api/v1/workspaces/current/companies", map[string]string{"name": "Acme Corp"}, wsAID)
	var compA compmod.Company
	_ = json.NewDecoder(cAResp.Body).Decode(&compA)
	cAResp.Body.Close()

	cBResp := doReq(otherClient, http.MethodPost, "/api/v1/workspaces/current/companies", map[string]string{"name": "Beta Corp"}, wsBID)
	var compB compmod.Company
	_ = json.NewDecoder(cBResp.Body).Decode(&compB)
	cBResp.Body.Close()

	// Reject associating wsA contact with wsB company (422 INVALID_COMPANY).
	crossComp := doReq(mgrClient, http.MethodPost, "/api/v1/workspaces/current/contacts", map[string]string{
		"companyId": compB.ID,
		"firstName": "Eve",
		"lastName":  "CrossTenant",
	}, wsAID)
	crossComp.Body.Close()
	if crossComp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("cross-tenant company association status = %d, want 422", crossComp.StatusCode)
	}

	// Create contact with compA and standalone contact without company.
	ct1Resp := doReq(mgrClient, http.MethodPost, "/api/v1/workspaces/current/contacts", map[string]string{
		"companyId": compA.ID,
		"firstName": "Zoe",
		"lastName":  "Zimmerman",
		"email":     "zoe@acme.example.com",
		"phone":     "+1-555-0199",
		"jobTitle":  "VP Engineering",
	}, wsAID)
	var ct1 contmod.Contact
	_ = json.NewDecoder(ct1Resp.Body).Decode(&ct1)
	ct1Resp.Body.Close()
	if ct1Resp.StatusCode != http.StatusCreated || ct1.CompanyName != "Acme Corp" {
		t.Fatalf("create ct1 status=%d body=%+v", ct1Resp.StatusCode, ct1)
	}

	ct2Resp := doReq(adminClient, http.MethodPost, "/api/v1/workspaces/current/contacts", map[string]string{
		"firstName": "Ada",
		"lastName":  "Lovelace",
		"jobTitle":  "Advisor",
	}, wsAID)
	var ct2 contmod.Contact
	_ = json.NewDecoder(ct2Resp.Body).Decode(&ct2)
	ct2Resp.Body.Close()
	if ct2Resp.StatusCode != http.StatusCreated || ct2.CompanyID != "" {
		t.Fatalf("create ct2 status=%d body=%+v", ct2Resp.StatusCode, ct2)
	}

	// MEMBER lists sorted by name asc and filters by companyId.
	listResp := doReq(memClient, http.MethodGet, "/api/v1/workspaces/current/contacts?sortBy=name&sortDir=asc", nil, wsAID)
	var listRes contmod.ListResult
	_ = json.NewDecoder(listResp.Body).Decode(&listRes)
	listResp.Body.Close()
	if listResp.StatusCode != http.StatusOK || listRes.Total != 2 || listRes.Contacts[0].LastName != "Lovelace" {
		t.Fatalf("unexpected sorted contact list: status=%d res=%+v", listResp.StatusCode, listRes)
	}

	filtResp := doReq(memClient, http.MethodGet, "/api/v1/workspaces/current/contacts?companyId="+compA.ID+"&q=zoe", nil, wsAID)
	var filtered contmod.ListResult
	_ = json.NewDecoder(filtResp.Body).Decode(&filtered)
	filtResp.Body.Close()
	if filtResp.StatusCode != http.StatusOK || filtered.Total != 1 || filtered.Contacts[0].ID != ct1.ID {
		t.Fatalf("unexpected filtered contacts: %+v", filtered)
	}

	// MEMBER cannot mutate -> 403.
	if memCreate := doReq(memClient, http.MethodPost, "/api/v1/workspaces/current/contacts", map[string]string{"firstName": "Bad", "lastName": "Actor"}, wsAID); memCreate.StatusCode != http.StatusForbidden {
		memCreate.Body.Close()
		t.Fatalf("member create status = %d, want 403", memCreate.StatusCode)
	} else {
		memCreate.Body.Close()
	}

	// Deleting compA cleanly unlinks ct1 (ON DELETE SET NULL (company_id)) without deleting ct1!
	delComp := doReq(adminClient, http.MethodDelete, "/api/v1/workspaces/current/companies/"+compA.ID, nil, wsAID)
	delComp.Body.Close()
	if delComp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete company status = %d, want 204", delComp.StatusCode)
	}

	afterCompDel := doReq(memClient, http.MethodGet, "/api/v1/workspaces/current/contacts/"+ct1.ID, nil, wsAID)
	var reloaded contmod.Contact
	_ = json.NewDecoder(afterCompDel.Body).Decode(&reloaded)
	afterCompDel.Body.Close()
	if afterCompDel.StatusCode != http.StatusOK || reloaded.CompanyID != "" || reloaded.CompanyName != "" {
		t.Fatalf("expected ct1 companyId unlinked cleanly, got status=%d contact=%+v", afterCompDel.StatusCode, reloaded)
	}

	// Update ct1 and delete ct2.
	updResp := doReq(mgrClient, http.MethodPatch, "/api/v1/workspaces/current/contacts/"+ct1.ID, map[string]string{
		"firstName": "Zoe",
		"lastName":  "Zimmerman",
		"jobTitle":  "SVP Engineering",
	}, wsAID)
	updResp.Body.Close()
	if updResp.StatusCode != http.StatusOK {
		t.Fatalf("update status = %d", updResp.StatusCode)
	}

	delResp := doReq(adminClient, http.MethodDelete, "/api/v1/workspaces/current/contacts/"+ct2.ID, nil, wsAID)
	delResp.Body.Close()
	if delResp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete status = %d", delResp.StatusCode)
	}

	// Verify atomic contact audit + outbox records (1 failed INVALID_COMPANY + 2 create + 1 DENIED + 1 update + 1 delete = 6).
	var auditCount int
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM activity_events ae
		INNER JOIN event_outbox eo ON eo.event_id = ae.event_id
		WHERE ae.tenant_id = $1::uuid AND ae.resource_type = 'contact' AND eo.status = 'PENDING'
	`, wsAID).Scan(&auditCount); err != nil {
		t.Fatalf("query contact audit outbox: %v", err)
	}
	if auditCount != 6 {
		t.Fatalf("expected 6 atomic contact audit+outbox rows, got %d", auditCount)
	}
}

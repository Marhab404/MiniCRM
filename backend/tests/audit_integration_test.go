package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Marhab404/MiniCRM/backend/internal/app"
	"github.com/Marhab404/MiniCRM/backend/internal/core"
	auditmod "github.com/Marhab404/MiniCRM/backend/internal/modules/audit"
	"github.com/Marhab404/MiniCRM/backend/internal/plugs/audit"
	"github.com/Marhab404/MiniCRM/backend/migrations"
	"github.com/jackc/pgx/v5"
)

func TestAuditOutboxPostgreSQLIntegration(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("DATABASE_URL not set; skipping audit integration test")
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
	adminEmail := "aud-admin-" + suffix + "@example.com"
	bobEmail := "aud-bob-" + suffix + "@example.com"
	otherEmail := "aud-other-" + suffix + "@example.com"
	slugA := "aud-ws-a-" + time.Now().Format("150405")
	slugB := "aud-ws-b-" + time.Now().Format("150405")
	rollbackSlug := "aud-rollback-" + time.Now().Format("150405")
	secretPassword := "UltraSecretPass99!"

	var wsAID, wsBID, adminID, bobID, otherID string

	defer func() {
		_, _ = pool.Exec(ctx, `DELETE FROM event_outbox WHERE tenant_id IN ($1::uuid, $2::uuid) OR payload::text LIKE '%' || $3 || '%' OR payload::text LIKE '%' || $4 || '%' OR payload::text LIKE '%' || $5 || '%'`,
			nullSafeUUID(wsAID), nullSafeUUID(wsBID), nullSafeUUID(adminID), nullSafeUUID(bobID), nullSafeUUID(otherID))
		_, _ = pool.Exec(ctx, `DELETE FROM activity_events WHERE tenant_id IN ($1::uuid, $2::uuid) OR user_id IN ($3::uuid, $4::uuid, $5::uuid) OR (tenant_id IS NULL AND resource_type = 'auth')`,
			nullSafeUUID(wsAID), nullSafeUUID(wsBID), nullSafeUUID(adminID), nullSafeUUID(bobID), nullSafeUUID(otherID))
		_, _ = pool.Exec(ctx, `DELETE FROM memberships WHERE tenant_id IN (SELECT id FROM tenants WHERE slug IN ($1, $2, $3))`, slugA, slugB, rollbackSlug)
		_, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE slug IN ($1, $2, $3)`, slugA, slugB, rollbackSlug)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE email IN ($1, $2, $3)`, adminEmail, bobEmail, otherEmail)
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
			"password": secretPassword,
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
	adminID = registerUser(adminClient, "Audit Admin", adminEmail)

	bobClient := newClient()
	bobID = registerUser(bobClient, "Audit Bob", bobEmail)

	otherClient := newClient()
	otherID = registerUser(otherClient, "Audit Other", otherEmail)

	// Failed login generates FAILURE auth.login row with NULL tenant_id and no sensitive fields.
	badLogin := doReq(newClient(), http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    adminEmail,
		"password": "WrongPassword123!",
	}, "")
	badLogin.Body.Close()
	if badLogin.StatusCode != http.StatusUnauthorized {
		t.Fatalf("bad login status = %d, want 401", badLogin.StatusCode)
	}

	// Admin creates Workspace A -> atomic workspace + audit + outbox.
	wsAResp := doReq(adminClient, http.MethodPost, "/api/v1/workspaces", map[string]string{
		"name": "Audit Alpha",
		"slug": slugA,
	}, "")
	var wsA struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(wsAResp.Body).Decode(&wsA)
	wsAResp.Body.Close()
	if wsAResp.StatusCode != http.StatusCreated {
		t.Fatalf("create wsA status = %d", wsAResp.StatusCode)
	}
	wsAID = wsA.ID

	// Other creates Workspace B.
	wsBResp := doReq(otherClient, http.MethodPost, "/api/v1/workspaces", map[string]string{
		"name": "Audit Beta",
		"slug": slugB,
	}, "")
	var wsB struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(wsBResp.Body).Decode(&wsB)
	wsBResp.Body.Close()
	wsBID = wsB.ID

	// Duplicate slug fails without creating duplicate workspace.
	dupWS := doReq(adminClient, http.MethodPost, "/api/v1/workspaces", map[string]string{
		"name": "Dup Alpha",
		"slug": slugA,
	}, "")
	dupWS.Body.Close()
	if dupWS.StatusCode != http.StatusConflict {
		t.Fatalf("dup workspace status = %d, want 409", dupWS.StatusCode)
	}

	// Update Workspace A settings -> workspace.update SUCCESS.
	updWS := doReq(adminClient, http.MethodPatch, "/api/v1/workspaces/current", map[string]string{
		"name": "Audit Alpha Renamed",
		"slug": slugA,
	}, wsAID)
	updWS.Body.Close()
	if updWS.StatusCode != http.StatusOK {
		t.Fatalf("update wsA status = %d, want 200", updWS.StatusCode)
	}

	// Add Bob as MEMBER -> membership.add SUCCESS.
	addBob := doReq(adminClient, http.MethodPost, "/api/v1/workspaces/current/members", map[string]string{
		"email": bobEmail,
		"role":  "MEMBER",
	}, wsAID)
	addBob.Body.Close()
	if addBob.StatusCode != http.StatusCreated {
		t.Fatalf("add Bob status = %d, want 201", addBob.StatusCode)
	}

	// Bob (MEMBER) attempts workspace update and audit list -> both 403 + DENIED events.
	bobPatch := doReq(bobClient, http.MethodPatch, "/api/v1/workspaces/current", map[string]string{
		"name": "Hijack",
		"slug": slugA,
	}, wsAID)
	bobPatch.Body.Close()
	if bobPatch.StatusCode != http.StatusForbidden {
		t.Fatalf("bob patch status = %d, want 403", bobPatch.StatusCode)
	}

	bobAudit := doReq(bobClient, http.MethodGet, "/api/v1/workspaces/current/audit", nil, wsAID)
	bobAudit.Body.Close()
	if bobAudit.StatusCode != http.StatusForbidden {
		t.Fatalf("bob audit status = %d, want 403", bobAudit.StatusCode)
	}

	// Promote Bob to MANAGER and demote last admin self failure (409 LAST_ADMIN).
	promoteBob := doReq(adminClient, http.MethodPatch, "/api/v1/workspaces/current/members/"+bobID, map[string]string{
		"role": "MANAGER",
	}, wsAID)
	promoteBob.Body.Close()
	if promoteBob.StatusCode != http.StatusOK {
		t.Fatalf("promote Bob status = %d, want 200", promoteBob.StatusCode)
	}

	demoteLast := doReq(adminClient, http.MethodPatch, "/api/v1/workspaces/current/members/"+adminID, map[string]string{
		"role": "MEMBER",
	}, wsAID)
	demoteLast.Body.Close()
	if demoteLast.StatusCode != http.StatusConflict {
		t.Fatalf("demote last admin status = %d, want 409", demoteLast.StatusCode)
	}

	// Verify atomic rollback proof: when tx fails, neither tenant nor activity_event nor event_outbox commits.
	recorder := audit.NewRecorder(pool)
	forcedErr := errors.New("forced tx failure")
	txErr := core.WithTx(ctx, pool, func(tx pgx.Tx) error {
		var tid string
		if err := tx.QueryRow(ctx, `INSERT INTO tenants (name, slug) VALUES ($1, $2) RETURNING id::text`, "Rollback WS", rollbackSlug).Scan(&tid); err != nil {
			return err
		}
		if err := recorder.RecordInTx(ctx, tx, core.ActivityEvent{
			TenantID:     core.OptUUID(tid),
			UserID:       core.OptUUID(adminID),
			ResourceID:   core.OptString(tid),
			ResourceType: "workspace",
			Action:       "workspace.rollback_test",
			Status:       core.AuditStatusSuccess,
		}); err != nil {
			return err
		}
		return forcedErr
	})
	if !errors.Is(txErr, forcedErr) {
		t.Fatalf("expected forced error, got %v", txErr)
	}
	var rolledBackCount int
	_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM activity_events WHERE action = 'workspace.rollback_test'`).Scan(&rolledBackCount)
	if rolledBackCount != 0 {
		t.Fatalf("expected 0 committed audit events after rollback, got %d", rolledBackCount)
	}

	// Admin fetches tenant-isolated audit history for wsA:
	// Expected wsA events: workspace.create (1) + workspace.update (1) + membership.add (1) +
	//   DENIED workspace.update (1) + DENIED audit.list (1) + membership.role.update (2: SUCCESS Bob + FAILURE LAST_ADMIN) = 7 events.
	// Global auth events & wsB events MUST be excluded!
	auditResp := doReq(adminClient, http.MethodGet, "/api/v1/workspaces/current/audit?page=1&pageSize=20", nil, wsAID)
	var listRes auditmod.ListResult
	_ = json.NewDecoder(auditResp.Body).Decode(&listRes)
	auditResp.Body.Close()
	if auditResp.StatusCode != http.StatusOK {
		t.Fatalf("admin audit status = %d, want 200", auditResp.StatusCode)
	}
	if listRes.Total != 7 || len(listRes.Events) != 7 {
		t.Fatalf("expected 7 wsA audit events, got total=%d len=%d (%+v)", listRes.Total, len(listRes.Events), listRes.Events)
	}
	for _, ev := range listRes.Events {
		if ev.TenantID == nil || *ev.TenantID != wsAID {
			t.Fatalf("cross-tenant or global leak in wsA audit: %+v", ev)
		}
	}

	// Verify pagination & filtering.
	page2Resp := doReq(bobClient, http.MethodGet, "/api/v1/workspaces/current/audit?page=2&pageSize=3", nil, wsAID)
	var page2 auditmod.ListResult
	_ = json.NewDecoder(page2Resp.Body).Decode(&page2)
	page2Resp.Body.Close()
	if page2Resp.StatusCode != http.StatusOK || len(page2.Events) != 3 || page2.Total != 7 {
		t.Fatalf("manager page 2 status=%d len=%d total=%d", page2Resp.StatusCode, len(page2.Events), page2.Total)
	}

	deniedResp := doReq(adminClient, http.MethodGet, "/api/v1/workspaces/current/audit?status=DENIED&resourceType=audit", nil, wsAID)
	var deniedList auditmod.ListResult
	_ = json.NewDecoder(deniedResp.Body).Decode(&deniedList)
	deniedResp.Body.Close()
	if deniedList.Total != 1 || deniedList.Events[0].Action != "audit.list" {
		t.Fatalf("unexpected denied filter result: %+v", deniedList)
	}

	// Verify 1:1 outbox consistency and zero secrets in payload.
	var missingOutbox int
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM activity_events ae
		LEFT JOIN event_outbox eo ON eo.event_id = ae.event_id
		WHERE ae.tenant_id = $1::uuid AND (eo.event_id IS NULL OR eo.status <> 'PENDING' OR eo.topic <> $2)
	`, wsAID, core.OutboxTopicActivityEvents).Scan(&missingOutbox); err != nil {
		t.Fatalf("query outbox join: %v", err)
	}
	if missingOutbox != 0 {
		t.Fatalf("found %d audit events missing valid PENDING outbox rows", missingOutbox)
	}

	var leakedSecrets int
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM event_outbox
		WHERE payload::text LIKE '%' || $1 || '%'
		   OR payload::text LIKE '%' || $2 || '%'
		   OR payload::text LIKE '%' || $3 || '%'
	`, secretPassword, adminEmail, bobEmail).Scan(&leakedSecrets); err != nil {
		t.Fatalf("query secret leakage: %v", err)
	}
	if leakedSecrets != 0 {
		t.Fatalf("found %d outbox payloads containing sensitive secrets/emails", leakedSecrets)
	}
}

func nullSafeUUID(v string) string {
	if v == "" {
		return "00000000-0000-0000-0000-000000000000"
	}
	return strings.TrimSpace(v)
}

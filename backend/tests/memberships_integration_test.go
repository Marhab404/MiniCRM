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
	"github.com/Marhab404/MiniCRM/backend/migrations"
)

func TestMembershipsPostgreSQLIntegrationAndRBAC(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("DATABASE_URL not set; skipping memberships integration test")
	}

	cfg, err := core.LoadConfig()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}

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
	adminEmail := "mem-admin-" + suffix + "@example.com"
	bobEmail := "mem-bob-" + suffix + "@example.com"
	outsiderEmail := "mem-outsider-" + suffix + "@example.com"
	slugA := "mem-ws-a-" + time.Now().Format("150405")
	slugB := "mem-ws-b-" + time.Now().Format("150405")

	defer func() {
		_, _ = pool.Exec(ctx, `DELETE FROM memberships WHERE tenant_id IN (SELECT id FROM tenants WHERE slug IN ($1, $2))`, slugA, slugB)
		_, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE slug IN ($1, $2)`, slugA, slugB)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE email IN ($1, $2, $3)`, adminEmail, bobEmail, outsiderEmail)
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
	adminID := registerUser(adminClient, "Admin User", adminEmail)

	bobClient := newClient()
	bobID := registerUser(bobClient, "Bob User", bobEmail)

	outsiderClient := newClient()
	outsiderID := registerUser(outsiderClient, "Outsider User", outsiderEmail)

	// Admin creates Workspace A.
	wsAResp := doReq(adminClient, http.MethodPost, "/api/v1/workspaces", map[string]string{
		"name": "Workspace A",
		"slug": slugA,
	}, "")
	var wsA struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(wsAResp.Body).Decode(&wsA)
	wsAResp.Body.Close()
	if wsAResp.StatusCode != http.StatusCreated {
		t.Fatalf("create workspace A status = %d", wsAResp.StatusCode)
	}

	// Outsider creates Workspace B.
	wsBResp := doReq(outsiderClient, http.MethodPost, "/api/v1/workspaces", map[string]string{
		"name": "Workspace B",
		"slug": slugB,
	}, "")
	var wsB struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(wsBResp.Body).Decode(&wsB)
	wsBResp.Body.Close()
	if wsBResp.StatusCode != http.StatusCreated {
		t.Fatalf("create workspace B status = %d", wsBResp.StatusCode)
	}

	// Admin adds Bob to Workspace A as MANAGER.
	addResp := doReq(adminClient, http.MethodPost, "/api/v1/workspaces/current/members", map[string]string{
		"email": bobEmail,
		"role":  "MANAGER",
	}, wsA.ID)
	addResp.Body.Close()
	if addResp.StatusCode != http.StatusCreated {
		t.Fatalf("add Bob as MANAGER status = %d, want 201", addResp.StatusCode)
	}

	// Bob (MANAGER) lists members in Workspace A -> 200, cannot add or modify or update workspace -> 403.
	listResp := doReq(bobClient, http.MethodGet, "/api/v1/workspaces/current/members", nil, wsA.ID)
	var listPayload struct {
		Members []struct {
			UserID string `json:"userId"`
			Role   string `json:"role"`
		} `json:"members"`
	}
	_ = json.NewDecoder(listResp.Body).Decode(&listPayload)
	listResp.Body.Close()
	if listResp.StatusCode != http.StatusOK || len(listPayload.Members) != 2 {
		t.Fatalf("manager list status = %d count = %d, want 200 with 2 members", listResp.StatusCode, len(listPayload.Members))
	}

	mgrPatchWS := doReq(bobClient, http.MethodPatch, "/api/v1/workspaces/current", map[string]string{
		"name": "Hijacked",
		"slug": slugA,
	}, wsA.ID)
	mgrPatchWS.Body.Close()
	if mgrPatchWS.StatusCode != http.StatusForbidden {
		t.Fatalf("manager update workspace status = %d, want 403", mgrPatchWS.StatusCode)
	}

	mgrUpdateRole := doReq(bobClient, http.MethodPatch, "/api/v1/workspaces/current/members/"+adminID, map[string]string{
		"role": "MEMBER",
	}, wsA.ID)
	mgrUpdateRole.Body.Close()
	if mgrUpdateRole.StatusCode != http.StatusForbidden {
		t.Fatalf("manager update role status = %d, want 403", mgrUpdateRole.StatusCode)
	}

	// Admin demotes Bob to MEMBER -> Bob can no longer list members -> 403.
	demoteBob := doReq(adminClient, http.MethodPatch, "/api/v1/workspaces/current/members/"+bobID, map[string]string{
		"role": "MEMBER",
	}, wsA.ID)
	demoteBob.Body.Close()
	if demoteBob.StatusCode != http.StatusOK {
		t.Fatalf("demote Bob status = %d, want 200", demoteBob.StatusCode)
	}

	memberList := doReq(bobClient, http.MethodGet, "/api/v1/workspaces/current/members", nil, wsA.ID)
	memberList.Body.Close()
	if memberList.StatusCode != http.StatusForbidden {
		t.Fatalf("member list status = %d, want 403", memberList.StatusCode)
	}

	// Last admin cannot demote or remove self -> 409 Conflict.
	demoteSelf := doReq(adminClient, http.MethodPatch, "/api/v1/workspaces/current/members/"+adminID, map[string]string{
		"role": "MANAGER",
	}, wsA.ID)
	demoteSelf.Body.Close()
	if demoteSelf.StatusCode != http.StatusConflict {
		t.Fatalf("demote last admin status = %d, want 409", demoteSelf.StatusCode)
	}

	removeSelf := doReq(adminClient, http.MethodDelete, "/api/v1/workspaces/current/members/"+adminID, nil, wsA.ID)
	removeSelf.Body.Close()
	if removeSelf.StatusCode != http.StatusConflict {
		t.Fatalf("remove last admin status = %d, want 409", removeSelf.StatusCode)
	}

	// Cross-tenant isolation: Admin of Workspace A cannot view or remove Outsider (member of Workspace B).
	crossList := doReq(adminClient, http.MethodGet, "/api/v1/workspaces/current/members", nil, wsB.ID)
	crossList.Body.Close()
	if crossList.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-tenant list status = %d, want 403", crossList.StatusCode)
	}

	crossRemove := doReq(adminClient, http.MethodDelete, "/api/v1/workspaces/current/members/"+outsiderID, nil, wsA.ID)
	crossRemove.Body.Close()
	if crossRemove.StatusCode != http.StatusNotFound {
		t.Fatalf("cross-tenant remove user status = %d, want 404", crossRemove.StatusCode)
	}

	// Promote Bob to ADMIN, then Admin removes self -> 204 No Content.
	promoteBob := doReq(adminClient, http.MethodPatch, "/api/v1/workspaces/current/members/"+bobID, map[string]string{
		"role": "ADMIN",
	}, wsA.ID)
	promoteBob.Body.Close()
	if promoteBob.StatusCode != http.StatusOK {
		t.Fatalf("promote Bob status = %d, want 200", promoteBob.StatusCode)
	}

	leaveAdmin := doReq(adminClient, http.MethodDelete, "/api/v1/workspaces/current/members/"+adminID, nil, wsA.ID)
	leaveAdmin.Body.Close()
	if leaveAdmin.StatusCode != http.StatusNoContent {
		t.Fatalf("former admin removal status = %d, want 204", leaveAdmin.StatusCode)
	}
}

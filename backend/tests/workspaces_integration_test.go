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

func TestWorkspacesPostgreSQLIntegrationAndIsolation(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("DATABASE_URL not set; skipping workspaces integration test")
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
	emailA := "ws-a-" + suffix + "@example.com"
	emailB := "ws-b-" + suffix + "@example.com"
	slugA := "acme-" + time.Now().Format("150405")
	slugAUpdated := slugA + "-v2"

	defer func() {
		_, _ = pool.Exec(ctx, `DELETE FROM memberships WHERE tenant_id IN (SELECT id FROM tenants WHERE slug IN ($1, $2))`, slugA, slugAUpdated)
		_, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE slug IN ($1, $2)`, slugA, slugAUpdated)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE email IN ($1, $2)`, emailA, emailB)
	}()

	newClient := func() *http.Client {
		jar, _ := cookiejar.New(nil)
		return &http.Client{Jar: jar}
	}

	doReq := func(client *http.Client, method, path string, payload any, tenantHeader string) *http.Response {
		var bodyReader io.Reader
		if payload != nil {
			b, _ := json.Marshal(payload)
			bodyReader = bytes.NewReader(b)
		}
		req, _ := http.NewRequest(method, srv.URL+path, bodyReader)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", cfg.AllowedOrigins[0])
		req.Header.Set("X-CSRF-Protection", "1")
		if tenantHeader != "" {
			req.Header.Set("X-Tenant-ID", tenantHeader)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s failed: %v", method, path, err)
		}
		return resp
	}

	clientA := newClient()
	clientB := newClient()

	// Register User A and User B.
	for _, u := range []struct {
		c     *http.Client
		name  string
		email string
	}{
		{clientA, "User A", emailA},
		{clientB, "User B", emailB},
	} {
		resp := doReq(u.c, http.MethodPost, "/api/v1/auth/register", map[string]string{
			"name":     u.name,
			"email":    u.email,
			"password": "password123",
		}, "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("register %s expected 201, got %d", u.email, resp.StatusCode)
		}
	}

	// User A creates workspace and receives ADMIN role + active cookie.
	createResp := doReq(clientA, http.MethodPost, "/api/v1/workspaces", map[string]string{
		"name": "Acme Workspace",
		"slug": slugA,
	}, "")
	var wsA map[string]any
	_ = json.NewDecoder(createResp.Body).Decode(&wsA)
	createResp.Body.Close()
	if createResp.StatusCode != http.StatusCreated || wsA["role"] != "ADMIN" {
		t.Fatalf("create workspace expected 201 + ADMIN, got %d body=%v", createResp.StatusCode, wsA)
	}
	tenantAID, _ := wsA["id"].(string)

	// User A updates active workspace settings.
	patchResp := doReq(clientA, http.MethodPatch, "/api/v1/workspaces/current", map[string]string{
		"name": "Acme Updated",
		"slug": slugAUpdated,
	}, "")
	var updatedA map[string]any
	_ = json.NewDecoder(patchResp.Body).Decode(&updatedA)
	patchResp.Body.Close()
	if patchResp.StatusCode != http.StatusOK || updatedA["name"] != "Acme Updated" {
		t.Fatalf("update workspace expected 200, got %d body=%v", patchResp.StatusCode, updatedA)
	}

	// User B cannot switch to, read, or modify User A's workspace.
	switchB := doReq(clientB, http.MethodPost, "/api/v1/workspaces/switch", map[string]string{
		"tenantId": tenantAID,
	}, "")
	switchB.Body.Close()
	if switchB.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-tenant switch expected 403, got %d", switchB.StatusCode)
	}

	readB := doReq(clientB, http.MethodGet, "/api/v1/workspaces/current", nil, tenantAID)
	readB.Body.Close()
	if readB.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-tenant read expected 403, got %d", readB.StatusCode)
	}

	patchB := doReq(clientB, http.MethodPatch, "/api/v1/workspaces/current", map[string]string{
		"name": "Hijacked",
		"slug": "hijacked",
	}, tenantAID)
	patchB.Body.Close()
	if patchB.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-tenant patch expected 403, got %d", patchB.StatusCode)
	}

	// User B's workspace list does not include User A's workspace.
	listB := doReq(clientB, http.MethodGet, "/api/v1/workspaces", nil, "")
	var listBody struct {
		Workspaces []map[string]any `json:"workspaces"`
	}
	_ = json.NewDecoder(listB.Body).Decode(&listBody)
	listB.Body.Close()
	if listB.StatusCode != http.StatusOK || len(listBody.Workspaces) != 0 {
		t.Fatalf("expected 0 workspaces for User B, got %d %v", listB.StatusCode, listBody.Workspaces)
	}
}

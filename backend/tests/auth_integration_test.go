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

func TestAuthPostgreSQLIntegration(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("DATABASE_URL not set; skipping auth integration test")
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

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	email := "auth-int-" + time.Now().Format("150405.000000") + "@example.com"
	defer func() {
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE email = $1`, email)
	}()

	postJSON := func(method, path string, payload any) *http.Response {
		b, _ := json.Marshal(payload)
		req, _ := http.NewRequest(method, srv.URL+path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", cfg.AllowedOrigins[0])
		req.Header.Set("X-CSRF-Protection", "1")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s failed: %v", method, path, err)
		}
		return resp
	}

	// Register
	regResp := postJSON(http.MethodPost, "/api/v1/auth/register", map[string]string{
		"name":     "Int User",
		"email":    email,
		"password": "password123",
	})
	regResp.Body.Close()
	if regResp.StatusCode != http.StatusCreated {
		t.Fatalf("register expected 201, got %d", regResp.StatusCode)
	}

	// Update profile
	profResp := postJSON(http.MethodPatch, "/api/v1/account/profile", map[string]string{
		"name": "Updated Int User",
	})
	var updated map[string]any
	_ = json.NewDecoder(profResp.Body).Decode(&updated)
	profResp.Body.Close()
	if profResp.StatusCode != http.StatusOK || updated["name"] != "Updated Int User" {
		t.Fatalf("profile update failed: status=%d body=%v", profResp.StatusCode, updated)
	}

	// Change password
	cpResp := postJSON(http.MethodPut, "/api/v1/account/password", map[string]string{
		"currentPassword": "password123",
		"newPassword":     "newpassword456",
	})
	cpResp.Body.Close()
	if cpResp.StatusCode != http.StatusNoContent {
		t.Fatalf("change password expected 204, got %d", cpResp.StatusCode)
	}

	// Logout
	outResp := postJSON(http.MethodPost, "/api/v1/auth/logout", map[string]string{})
	outResp.Body.Close()
	if outResp.StatusCode != http.StatusNoContent {
		t.Fatalf("logout expected 204, got %d", outResp.StatusCode)
	}

	// /me must now fail with 401
	meResp, err := client.Get(srv.URL + "/api/v1/auth/me")
	if err != nil {
		t.Fatalf("get me: %v", err)
	}
	meResp.Body.Close()
	if meResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 after logout, got %d", meResp.StatusCode)
	}

	// Login with new password succeeds
	loginResp := postJSON(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    email,
		"password": "newpassword456",
	})
	loginResp.Body.Close()
	if loginResp.StatusCode != http.StatusOK {
		t.Fatalf("login with new password expected 200, got %d", loginResp.StatusCode)
	}
}

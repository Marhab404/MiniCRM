package tests

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
)

func TestIsOriginAllowed(t *testing.T) {
	allowed := []string{"http://localhost:3000", "https://app.example.com"}

	if !core.IsOriginAllowed("http://localhost:3000", allowed) {
		t.Error("expected http://localhost:3000 to be allowed")
	}
	if core.IsOriginAllowed("https://evil.example.com", allowed) {
		t.Error("expected https://evil.example.com to be rejected")
	}
	if core.IsOriginAllowed("", allowed) {
		t.Error("expected empty origin to be rejected")
	}
}

func TestApplySecurityHeaders(t *testing.T) {
	rec := httptest.NewRecorder()
	core.ApplySecurityHeaders(rec)

	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("expected nosniff, got %q", got)
	}
	if got := rec.Header().Get("Content-Security-Policy"); got != "frame-ancestors 'none'" {
		t.Errorf("expected frame-ancestors 'none', got %q", got)
	}
}

func TestPasswordHashAndVerify(t *testing.T) {
	hash, err := core.HashPassword("super-secret-password")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	if !core.VerifyPassword("super-secret-password", hash) {
		t.Error("expected matching password to verify")
	}
	if core.VerifyPassword("wrong-password", hash) {
		t.Error("expected non-matching password to fail")
	}
}

func TestSessionTokenAndHash(t *testing.T) {
	tok1, err := core.GenerateSessionToken()
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}
	tok2, err := core.GenerateSessionToken()
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}
	if tok1 == tok2 {
		t.Error("expected unique session tokens")
	}
	if core.HashToken(tok1) == tok1 {
		t.Error("expected hashed token to differ from raw token")
	}
}

func TestValidateCSRF(t *testing.T) {
	allowed := []string{"http://localhost:3000"}

	getReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	if !core.ValidateCSRF(getReq, allowed) {
		t.Error("expected GET to pass CSRF")
	}

	postMissingHeader := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	postMissingHeader.Header.Set("Origin", "http://localhost:3000")
	if core.ValidateCSRF(postMissingHeader, allowed) {
		t.Error("expected POST without X-CSRF-Protection to fail")
	}

	postBadOrigin := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	postBadOrigin.Header.Set("Origin", "https://evil.example.com")
	postBadOrigin.Header.Set("X-CSRF-Protection", "1")
	if core.ValidateCSRF(postBadOrigin, allowed) {
		t.Error("expected POST from disallowed origin to fail")
	}

	postValid := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	postValid.Header.Set("Origin", "http://localhost:3000")
	postValid.Header.Set("X-CSRF-Protection", "1")
	if !core.ValidateCSRF(postValid, allowed) {
		t.Error("expected valid POST to pass CSRF")
	}
}

func TestRateLimiter(t *testing.T) {
	rl := core.NewRateLimiter(2, time.Minute)
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)

	if !rl.Allow("127.0.0.1", now) {
		t.Error("1st request should be allowed")
	}
	if !rl.Allow("127.0.0.1", now.Add(10*time.Second)) {
		t.Error("2nd request should be allowed")
	}
	if rl.Allow("127.0.0.1", now.Add(20*time.Second)) {
		t.Error("3rd request within window should be rejected")
	}
	if !rl.Allow("127.0.0.1", now.Add(61*time.Second)) {
		t.Error("request after window expires should be allowed")
	}
}

func TestTenantContext(t *testing.T) {
	if _, ok := core.TenantFromContext(t.Context()); ok {
		t.Error("expected no tenant context on fresh context")
	}
	ctx := core.WithTenantContext(t.Context(), core.TenantContext{
		TenantID: "tenant-1",
		Role:     "ADMIN",
	})
	tc, ok := core.TenantFromContext(ctx)
	if !ok || tc.TenantID != "tenant-1" || tc.Role != "ADMIN" {
		t.Fatalf("unexpected tenant context: %+v ok=%v", tc, ok)
	}
}

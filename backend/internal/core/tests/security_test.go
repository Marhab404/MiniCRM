package tests

import (
	"net/http/httptest"
	"testing"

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

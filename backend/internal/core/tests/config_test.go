package tests

import (
	"log/slog"
	"testing"
	"time"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
)

func TestLoadConfigDefaults(t *testing.T) {
	t.Setenv("PORT", "")
	t.Setenv("ENVIRONMENT", "")
	t.Setenv("ALLOWED_ORIGINS", "")
	t.Setenv("LOG_LEVEL", "")
	t.Setenv("DATABASE_URL", "postgres://minicrm:minicrm@localhost:5432/minicrm?sslmode=disable")

	cfg, err := core.LoadConfig()
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if cfg.Port != "8080" {
		t.Errorf("expected default port 8080, got %q", cfg.Port)
	}
	if cfg.Environment != "development" {
		t.Errorf("expected default environment development, got %q", cfg.Environment)
	}
	if cfg.LogLevel != slog.LevelInfo {
		t.Errorf("expected info log level, got %v", cfg.LogLevel)
	}
	if cfg.ReadHeaderTimeout != 5*time.Second {
		t.Errorf("expected 5s read header timeout, got %v", cfg.ReadHeaderTimeout)
	}
	if cfg.DBMaxConns != 10 || cfg.DBMinConns != 2 {
		t.Errorf("expected default pool 2..10, got %d..%d", cfg.DBMinConns, cfg.DBMaxConns)
	}
	if cfg.SessionCookieName != "minicrm_session" || cfg.TenantCookieName != "minicrm_tenant" || cfg.SessionTTL != 24*time.Hour {
		t.Errorf("unexpected session config: %q, %q, %v", cfg.SessionCookieName, cfg.TenantCookieName, cfg.SessionTTL)
	}
	if cfg.CookieSecure {
		t.Error("expected CookieSecure false in development by default")
	}
}

func TestLoadConfigMissingDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	if _, err := core.LoadConfig(); err == nil {
		t.Fatal("expected error when DATABASE_URL is missing")
	}
}

func TestLoadConfigInvalidDatabaseURLScheme(t *testing.T) {
	t.Setenv("DATABASE_URL", "mysql://localhost:3306/minicrm")
	if _, err := core.LoadConfig(); err == nil {
		t.Fatal("expected error for non-postgres DATABASE_URL")
	}
}

func TestLoadConfigInvalidPort(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://minicrm:minicrm@localhost:5432/minicrm?sslmode=disable")
	t.Setenv("PORT", "99999")
	if _, err := core.LoadConfig(); err == nil {
		t.Fatal("expected error for invalid PORT")
	}
}

func TestLoadConfigInvalidLogLevel(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://minicrm:minicrm@localhost:5432/minicrm?sslmode=disable")
	t.Setenv("LOG_LEVEL", "verbose")
	if _, err := core.LoadConfig(); err == nil {
		t.Fatal("expected error for invalid LOG_LEVEL")
	}
}

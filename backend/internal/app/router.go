package app

import (
	"log/slog"
	"net/http"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
	healthmod "github.com/Marhab404/MiniCRM/backend/internal/modules/health"
	"github.com/Marhab404/MiniCRM/backend/internal/plugs/analytics"
	"github.com/Marhab404/MiniCRM/backend/internal/plugs/audit"
	"github.com/Marhab404/MiniCRM/backend/internal/plugs/auth"
	"github.com/Marhab404/MiniCRM/backend/internal/plugs/companies"
	"github.com/Marhab404/MiniCRM/backend/internal/plugs/contacts"
	"github.com/Marhab404/MiniCRM/backend/internal/plugs/deals"
	"github.com/Marhab404/MiniCRM/backend/internal/plugs/health"
	"github.com/Marhab404/MiniCRM/backend/internal/plugs/memberships"
	"github.com/Marhab404/MiniCRM/backend/internal/plugs/workspaces"
	"github.com/jackc/pgx/v5/pgxpool"
)

// NewRouter constructs the root HTTP handler with all registered feature plugs and global middleware.
func NewRouter(cfg core.Config, logger *slog.Logger, pool *pgxpool.Pool) http.Handler {
	mux := http.NewServeMux()
	recorder := audit.NewRecorder(pool)
	health.Register(mux, cfg.Environment, pool)
	requireAuth := auth.Register(mux, cfg, logger, pool, recorder)
	requireTenant := workspaces.Register(mux, cfg, logger, pool, requireAuth, recorder)
	memberships.Register(mux, logger, pool, requireAuth, requireTenant, recorder)
	companies.Register(mux, logger, pool, requireAuth, requireTenant, recorder)
	contacts.Register(mux, logger, pool, requireAuth, requireTenant, recorder)
	deals.Register(mux, logger, pool, requireAuth, requireTenant, recorder)
	audit.Register(mux, logger, pool, requireAuth, requireTenant)
	analytics.Register(mux, logger, pool, requireAuth, requireTenant, recorder)
	return Chain(mux, cfg, logger)
}

// NewRouterWithHealthPinger constructs the root HTTP handler with an explicit health DBPinger for isolated tests.
func NewRouterWithHealthPinger(cfg core.Config, logger *slog.Logger, pinger healthmod.DBPinger) http.Handler {
	mux := http.NewServeMux()
	health.RegisterWithPinger(mux, cfg.Environment, pinger)
	return Chain(mux, cfg, logger)
}

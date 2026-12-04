package app

import (
	"log/slog"
	"net/http"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
	healthmod "github.com/Marhab404/MiniCRM/backend/internal/modules/health"
	"github.com/Marhab404/MiniCRM/backend/internal/plugs/auth"
	"github.com/Marhab404/MiniCRM/backend/internal/plugs/health"
	"github.com/Marhab404/MiniCRM/backend/internal/plugs/memberships"
	"github.com/Marhab404/MiniCRM/backend/internal/plugs/workspaces"
	"github.com/jackc/pgx/v5/pgxpool"
)

// NewRouter constructs the root HTTP handler with all registered feature plugs and global middleware.
func NewRouter(cfg core.Config, logger *slog.Logger, pool *pgxpool.Pool) http.Handler {
	mux := http.NewServeMux()
	health.Register(mux, cfg.Environment, pool)
	requireAuth := auth.Register(mux, cfg, logger, pool)
	requireTenant := workspaces.Register(mux, cfg, logger, pool, requireAuth)
	memberships.Register(mux, logger, pool, requireAuth, requireTenant)
	return Chain(mux, cfg, logger)
}

// NewRouterWithHealthPinger constructs the root HTTP handler with an explicit health DBPinger for isolated tests.
func NewRouterWithHealthPinger(cfg core.Config, logger *slog.Logger, pinger healthmod.DBPinger) http.Handler {
	mux := http.NewServeMux()
	health.RegisterWithPinger(mux, cfg.Environment, pinger)
	return Chain(mux, cfg, logger)
}

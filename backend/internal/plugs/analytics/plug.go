package analytics

import (
	"log/slog"
	"net/http"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
	analyticsmod "github.com/Marhab404/MiniCRM/backend/internal/modules/analytics"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Register wires PostgreSQL analytics snapshot dependencies and mounts read-only analytics routes.
func Register(
	mux *http.ServeMux,
	logger *slog.Logger,
	pool *pgxpool.Pool,
	requireAuth func(http.HandlerFunc) http.HandlerFunc,
	requireTenant func(http.HandlerFunc) http.HandlerFunc,
	recorder core.AuditRecorder,
) {
	repo := NewRepository(pool)
	RegisterWithPort(mux, logger, repo, recorder, requireAuth, requireTenant)
}

// RegisterWithPort mounts analytics routes using an explicit ReadPort and AuditRecorder.
func RegisterWithPort(
	mux *http.ServeMux,
	logger *slog.Logger,
	reads analyticsmod.ReadPort,
	recorder core.AuditRecorder,
	requireAuth func(http.HandlerFunc) http.HandlerFunc,
	requireTenant func(http.HandlerFunc) http.HandlerFunc,
) {
	queries := analyticsmod.NewQueries(reads)
	handler := NewHandler(queries, logger)

	guard := func(next http.HandlerFunc) http.HandlerFunc {
		return requireAuth(requireTenant(core.RequirePermissionWithAudit(core.PermAnalyticsRead, recorder, "analytics", "analytics.read")(next)))
	}

	mux.HandleFunc("GET /api/v1/workspaces/current/analytics/activity", guard(handler.WorkspaceActivity))
	mux.HandleFunc("GET /api/v1/workspaces/current/analytics/graph", guard(handler.WorkspaceGraph))
	mux.HandleFunc("GET /api/v1/analytics/demo/tenants", guard(handler.DemoTenants))
	mux.HandleFunc("GET /api/v1/analytics/demo/activity", guard(handler.DemoActivity))
	mux.HandleFunc("GET /api/v1/analytics/demo/graph", guard(handler.DemoGraph))
}

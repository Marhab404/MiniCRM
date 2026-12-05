package deals

import (
	"log/slog"
	"net/http"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
	dealmod "github.com/Marhab404/MiniCRM/backend/internal/modules/deals"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Register wires PostgreSQL deal dependencies and mounts tenant-scoped RBAC routes.
func Register(
	mux *http.ServeMux,
	logger *slog.Logger,
	pool *pgxpool.Pool,
	requireAuth func(http.HandlerFunc) http.HandlerFunc,
	requireTenant func(http.HandlerFunc) http.HandlerFunc,
	audit core.AuditRecorder,
) {
	repo := NewRepository(pool, audit)
	RegisterWithPorts(mux, logger, repo, repo, requireAuth, requireTenant, audit)
}

// RegisterWithPorts mounts deal routes using explicit ReadPort, WritePort, and AuditRecorder.
func RegisterWithPorts(
	mux *http.ServeMux,
	logger *slog.Logger,
	reads dealmod.ReadPort,
	writes dealmod.WritePort,
	requireAuth func(http.HandlerFunc) http.HandlerFunc,
	requireTenant func(http.HandlerFunc) http.HandlerFunc,
	audit core.AuditRecorder,
) {
	commands := dealmod.NewCommands(writes)
	queries := dealmod.NewQueries(reads)
	handler := NewHandler(commands, queries, logger, audit)

	mux.HandleFunc(
		"GET /api/v1/workspaces/current/deals",
		requireAuth(requireTenant(core.RequirePermissionWithAudit(core.PermDealsRead, audit, "deal", "deal.list")(handler.List))),
	)
	mux.HandleFunc(
		"GET /api/v1/workspaces/current/deals/summary",
		requireAuth(requireTenant(core.RequirePermissionWithAudit(core.PermDealsRead, audit, "deal", "deal.summary")(handler.Summary))),
	)
	mux.HandleFunc(
		"POST /api/v1/workspaces/current/deals",
		requireAuth(requireTenant(core.RequirePermissionWithAudit(core.PermDealsCreate, audit, "deal", "deal.create")(handler.Create))),
	)
	mux.HandleFunc(
		"GET /api/v1/workspaces/current/deals/{dealId}",
		requireAuth(requireTenant(core.RequirePermissionWithAudit(core.PermDealsRead, audit, "deal", "deal.read")(handler.Get))),
	)
	mux.HandleFunc(
		"PATCH /api/v1/workspaces/current/deals/{dealId}",
		requireAuth(requireTenant(core.RequirePermissionWithAudit(core.PermDealsUpdate, audit, "deal", "deal.update")(handler.Update))),
	)
	mux.HandleFunc(
		"PATCH /api/v1/workspaces/current/deals/{dealId}/stage",
		requireAuth(requireTenant(core.RequirePermissionWithAudit(core.PermDealsUpdate, audit, "deal", "deal.stage_change")(handler.TransitionStage))),
	)
	mux.HandleFunc(
		"DELETE /api/v1/workspaces/current/deals/{dealId}",
		requireAuth(requireTenant(core.RequirePermissionWithAudit(core.PermDealsDelete, audit, "deal", "deal.delete")(handler.Delete))),
	)
}

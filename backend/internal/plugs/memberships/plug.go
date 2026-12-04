package memberships

import (
	"log/slog"
	"net/http"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
	memmod "github.com/Marhab404/MiniCRM/backend/internal/modules/memberships"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Register wires the PostgreSQL membership repository and mounts tenant-scoped RBAC routes.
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

// RegisterWithPorts mounts membership routes using explicit ReadPort and WritePort.
func RegisterWithPorts(
	mux *http.ServeMux,
	logger *slog.Logger,
	reads memmod.ReadPort,
	writes memmod.WritePort,
	requireAuth func(http.HandlerFunc) http.HandlerFunc,
	requireTenant func(http.HandlerFunc) http.HandlerFunc,
	audit core.AuditRecorder,
) {
	commands := memmod.NewCommands(writes)
	queries := memmod.NewQueries(reads)
	handler := NewHandler(commands, queries, logger, audit)

	mux.HandleFunc(
		"GET /api/v1/workspaces/current/members",
		requireAuth(requireTenant(core.RequirePermissionWithAudit(core.PermMembersRead, audit, "membership", "membership.list")(handler.List))),
	)
	mux.HandleFunc(
		"POST /api/v1/workspaces/current/members",
		requireAuth(requireTenant(core.RequirePermissionWithAudit(core.PermMembersAdd, audit, "membership", "membership.add")(handler.Add))),
	)
	mux.HandleFunc(
		"PATCH /api/v1/workspaces/current/members/{userId}",
		requireAuth(requireTenant(core.RequirePermissionWithAudit(core.PermMembersUpdateRole, audit, "membership", "membership.role.update")(handler.UpdateRole))),
	)
	mux.HandleFunc(
		"DELETE /api/v1/workspaces/current/members/{userId}",
		requireAuth(requireTenant(core.RequirePermissionWithAudit(core.PermMembersRemove, audit, "membership", "membership.remove")(handler.Remove))),
	)
}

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
) {
	repo := NewRepository(pool)
	RegisterWithPorts(mux, logger, repo, repo, requireAuth, requireTenant)
}

// RegisterWithPorts mounts membership routes using explicit ReadPort and WritePort.
func RegisterWithPorts(
	mux *http.ServeMux,
	logger *slog.Logger,
	reads memmod.ReadPort,
	writes memmod.WritePort,
	requireAuth func(http.HandlerFunc) http.HandlerFunc,
	requireTenant func(http.HandlerFunc) http.HandlerFunc,
) {
	commands := memmod.NewCommands(writes)
	queries := memmod.NewQueries(reads)
	handler := NewHandler(commands, queries, logger)

	mux.HandleFunc(
		"GET /api/v1/workspaces/current/members",
		requireAuth(requireTenant(core.RequirePermission(core.PermMembersRead)(handler.List))),
	)
	mux.HandleFunc(
		"POST /api/v1/workspaces/current/members",
		requireAuth(requireTenant(core.RequirePermission(core.PermMembersAdd)(handler.Add))),
	)
	mux.HandleFunc(
		"PATCH /api/v1/workspaces/current/members/{userId}",
		requireAuth(requireTenant(core.RequirePermission(core.PermMembersUpdateRole)(handler.UpdateRole))),
	)
	mux.HandleFunc(
		"DELETE /api/v1/workspaces/current/members/{userId}",
		requireAuth(requireTenant(core.RequirePermission(core.PermMembersRemove)(handler.Remove))),
	)
}

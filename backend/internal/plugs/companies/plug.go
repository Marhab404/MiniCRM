package companies

import (
	"log/slog"
	"net/http"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
	compmod "github.com/Marhab404/MiniCRM/backend/internal/modules/companies"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Register wires PostgreSQL company dependencies and mounts tenant-scoped RBAC routes.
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

// RegisterWithPorts mounts company routes using explicit ReadPort, WritePort, and AuditRecorder.
func RegisterWithPorts(
	mux *http.ServeMux,
	logger *slog.Logger,
	reads compmod.ReadPort,
	writes compmod.WritePort,
	requireAuth func(http.HandlerFunc) http.HandlerFunc,
	requireTenant func(http.HandlerFunc) http.HandlerFunc,
	audit core.AuditRecorder,
) {
	commands := compmod.NewCommands(writes)
	queries := compmod.NewQueries(reads)
	handler := NewHandler(commands, queries, logger, audit)

	mux.HandleFunc(
		"GET /api/v1/workspaces/current/companies",
		requireAuth(requireTenant(core.RequirePermissionWithAudit(core.PermCompaniesRead, audit, "company", "company.list")(handler.List))),
	)
	mux.HandleFunc(
		"POST /api/v1/workspaces/current/companies",
		requireAuth(requireTenant(core.RequirePermissionWithAudit(core.PermCompaniesCreate, audit, "company", "company.create")(handler.Create))),
	)
	mux.HandleFunc(
		"GET /api/v1/workspaces/current/companies/{companyId}",
		requireAuth(requireTenant(core.RequirePermissionWithAudit(core.PermCompaniesRead, audit, "company", "company.read")(handler.Get))),
	)
	mux.HandleFunc(
		"PATCH /api/v1/workspaces/current/companies/{companyId}",
		requireAuth(requireTenant(core.RequirePermissionWithAudit(core.PermCompaniesUpdate, audit, "company", "company.update")(handler.Update))),
	)
	mux.HandleFunc(
		"DELETE /api/v1/workspaces/current/companies/{companyId}",
		requireAuth(requireTenant(core.RequirePermissionWithAudit(core.PermCompaniesDelete, audit, "company", "company.delete")(handler.Delete))),
	)
}

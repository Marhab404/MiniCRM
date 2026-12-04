package contacts

import (
	"log/slog"
	"net/http"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
	contmod "github.com/Marhab404/MiniCRM/backend/internal/modules/contacts"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Register wires PostgreSQL contact dependencies and mounts tenant-scoped RBAC routes.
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

// RegisterWithPorts mounts contact routes using explicit ReadPort, WritePort, and AuditRecorder.
func RegisterWithPorts(
	mux *http.ServeMux,
	logger *slog.Logger,
	reads contmod.ReadPort,
	writes contmod.WritePort,
	requireAuth func(http.HandlerFunc) http.HandlerFunc,
	requireTenant func(http.HandlerFunc) http.HandlerFunc,
	audit core.AuditRecorder,
) {
	commands := contmod.NewCommands(writes)
	queries := contmod.NewQueries(reads)
	handler := NewHandler(commands, queries, logger, audit)

	mux.HandleFunc(
		"GET /api/v1/workspaces/current/contacts",
		requireAuth(requireTenant(core.RequirePermissionWithAudit(core.PermContactsRead, audit, "contact", "contact.list")(handler.List))),
	)
	mux.HandleFunc(
		"POST /api/v1/workspaces/current/contacts",
		requireAuth(requireTenant(core.RequirePermissionWithAudit(core.PermContactsCreate, audit, "contact", "contact.create")(handler.Create))),
	)
	mux.HandleFunc(
		"GET /api/v1/workspaces/current/contacts/{contactId}",
		requireAuth(requireTenant(core.RequirePermissionWithAudit(core.PermContactsRead, audit, "contact", "contact.read")(handler.Get))),
	)
	mux.HandleFunc(
		"PATCH /api/v1/workspaces/current/contacts/{contactId}",
		requireAuth(requireTenant(core.RequirePermissionWithAudit(core.PermContactsUpdate, audit, "contact", "contact.update")(handler.Update))),
	)
	mux.HandleFunc(
		"DELETE /api/v1/workspaces/current/contacts/{contactId}",
		requireAuth(requireTenant(core.RequirePermissionWithAudit(core.PermContactsDelete, audit, "contact", "contact.delete")(handler.Delete))),
	)
}

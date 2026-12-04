package workspaces

import (
	"log/slog"
	"net/http"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
	wsmod "github.com/Marhab404/MiniCRM/backend/internal/modules/workspaces"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Register wires PostgreSQL workspace dependencies and mounts tenant-scoped workspace routes.
// It returns the RequireTenant middleware so sibling plugs can enforce membership without cross-plug imports.
func Register(
	mux *http.ServeMux,
	cfg core.Config,
	logger *slog.Logger,
	pool *pgxpool.Pool,
	requireAuth func(http.HandlerFunc) http.HandlerFunc,
	audit core.AuditRecorder,
) func(http.HandlerFunc) http.HandlerFunc {
	repo := NewRepository(pool, audit)
	return RegisterWithPorts(mux, cfg, logger, repo, repo, requireAuth, audit)
}

// RegisterWithPorts mounts workspace routes using explicit ReadPort and WritePort.
func RegisterWithPorts(
	mux *http.ServeMux,
	cfg core.Config,
	logger *slog.Logger,
	reads wsmod.ReadPort,
	writes wsmod.WritePort,
	requireAuth func(http.HandlerFunc) http.HandlerFunc,
	audit core.AuditRecorder,
) func(http.HandlerFunc) http.HandlerFunc {
	commands := wsmod.NewCommands(reads, writes)
	queries := wsmod.NewQueries(reads)
	handler := NewHandler(commands, queries, logger, audit, cfg.TenantCookieName, cfg.SessionTTL, cfg.CookieSecure)

	mux.HandleFunc("GET /api/v1/workspaces", requireAuth(handler.List))
	mux.HandleFunc("POST /api/v1/workspaces", requireAuth(handler.Create))
	mux.HandleFunc("POST /api/v1/workspaces/switch", requireAuth(handler.Switch))
	mux.HandleFunc("GET /api/v1/workspaces/current", requireAuth(handler.RequireTenant(core.RequirePermissionWithAudit(core.PermWorkspaceRead, audit, "workspace", "workspace.read")(handler.Current))))
	mux.HandleFunc("PATCH /api/v1/workspaces/current", requireAuth(handler.RequireTenant(core.RequirePermissionWithAudit(core.PermWorkspaceUpdate, audit, "workspace", "workspace.update")(handler.UpdateCurrent))))

	return handler.RequireTenant
}

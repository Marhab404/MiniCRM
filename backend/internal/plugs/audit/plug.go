package audit

import (
	"log/slog"
	"net/http"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
	auditmod "github.com/Marhab404/MiniCRM/backend/internal/modules/audit"
	"github.com/jackc/pgx/v5/pgxpool"
)

// NewRecorder constructs a core.AuditRecorder backed by PostgreSQL.
func NewRecorder(pool *pgxpool.Pool) core.AuditRecorder {
	return NewRepository(pool)
}

// Register wires PostgreSQL audit dependencies and mounts tenant-scoped audit routes.
func Register(
	mux *http.ServeMux,
	logger *slog.Logger,
	pool *pgxpool.Pool,
	requireAuth func(http.HandlerFunc) http.HandlerFunc,
	requireTenant func(http.HandlerFunc) http.HandlerFunc,
) core.AuditRecorder {
	repo := NewRepository(pool)
	RegisterWithPort(mux, logger, repo, repo, requireAuth, requireTenant)
	return repo
}

// RegisterWithPort mounts audit query routes using an explicit ReadPort and AuditRecorder.
func RegisterWithPort(
	mux *http.ServeMux,
	logger *slog.Logger,
	reads auditmod.ReadPort,
	recorder core.AuditRecorder,
	requireAuth func(http.HandlerFunc) http.HandlerFunc,
	requireTenant func(http.HandlerFunc) http.HandlerFunc,
) {
	queries := auditmod.NewQueries(reads)
	handler := NewHandler(queries, logger)

	mux.HandleFunc(
		"GET /api/v1/workspaces/current/audit",
		requireAuth(requireTenant(core.RequirePermissionWithAudit(core.PermAuditRead, recorder, "audit", "audit.list")(handler.List))),
	)
}

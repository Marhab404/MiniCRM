package health

import (
	"context"
	"net/http"
	"time"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
	healthmod "github.com/Marhab404/MiniCRM/backend/internal/modules/health"
	"github.com/jackc/pgx/v5/pgxpool"
)

type poolPinger struct {
	pool *pgxpool.Pool
}

func (p poolPinger) Ping(ctx context.Context) error {
	return core.Ping(ctx, p.pool)
}

// Handler translates HTTP health requests into health module queries.
type Handler struct {
	environment string
	db          healthmod.DBPinger
}

// NewHandler constructs a health HTTP handler.
func NewHandler(environment string, db healthmod.DBPinger) *Handler {
	return &Handler{environment: environment, db: db}
}

// GetHealth handles GET /api/v1/health.
func (h *Handler) GetHealth(w http.ResponseWriter, r *http.Request) {
	report, err := healthmod.Check(r.Context(), h.environment, time.Now().UTC(), h.db)
	if err != nil {
		_ = core.WriteProblem(w, core.ProblemDetail{
			Type:     "about:blank",
			Title:    "Service Unavailable",
			Status:   http.StatusServiceUnavailable,
			Detail:   "Database connectivity check failed.",
			Instance: r.URL.Path,
		})
		return
	}
	_ = core.WriteJSON(w, http.StatusOK, report)
}

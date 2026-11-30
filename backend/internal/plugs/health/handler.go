package health

import (
	"net/http"
	"time"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
	healthmod "github.com/Marhab404/MiniCRM/backend/internal/modules/health"
)

// Handler translates HTTP health requests into health module queries.
type Handler struct {
	environment string
}

// NewHandler constructs a health HTTP handler.
func NewHandler(environment string) *Handler {
	return &Handler{environment: environment}
}

// GetHealth handles GET /api/v1/health.
func (h *Handler) GetHealth(w http.ResponseWriter, r *http.Request) {
	report := healthmod.Check(r.Context(), h.environment, time.Now().UTC())
	_ = core.WriteJSON(w, http.StatusOK, report)
}

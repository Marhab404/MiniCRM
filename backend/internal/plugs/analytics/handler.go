package analytics

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
	analyticsmod "github.com/Marhab404/MiniCRM/backend/internal/modules/analytics"
)

// Handler translates HTTP requests for read-only workspace and demo analytics endpoints.
type Handler struct {
	queries *analyticsmod.Queries
	logger  *slog.Logger
}

// NewHandler constructs an analytics HTTP handler.
func NewHandler(queries *analyticsmod.Queries, logger *slog.Logger) *Handler {
	return &Handler{queries: queries, logger: logger}
}

// WorkspaceActivity handles GET /api/v1/workspaces/current/analytics/activity.
func (h *Handler) WorkspaceActivity(w http.ResponseWriter, r *http.Request) {
	tenantCtx, ok := h.requireContexts(w, r)
	if !ok {
		return
	}
	if !rejectNonRealSource(w, r) {
		return
	}

	res, err := h.queries.GetWorkspaceActivity(r.Context(), tenantCtx.TenantID, tenantCtx.Role, parseActivityFilter(r))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	_ = core.WriteJSON(w, http.StatusOK, res)
}

// WorkspaceGraph handles GET /api/v1/workspaces/current/analytics/graph.
func (h *Handler) WorkspaceGraph(w http.ResponseWriter, r *http.Request) {
	tenantCtx, ok := h.requireContexts(w, r)
	if !ok {
		return
	}
	if !rejectNonRealSource(w, r) {
		return
	}

	res, err := h.queries.GetWorkspaceGraph(r.Context(), tenantCtx.TenantID, tenantCtx.Role, parseGraphFilter(r))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	_ = core.WriteJSON(w, http.StatusOK, res)
}

// DemoTenants handles GET /api/v1/analytics/demo/tenants.
func (h *Handler) DemoTenants(w http.ResponseWriter, r *http.Request) {
	tenantCtx, ok := h.requireContexts(w, r)
	if !ok {
		return
	}

	tenants, err := h.queries.ListDemoTenants(r.Context(), tenantCtx.Role)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	_ = core.WriteJSON(w, http.StatusOK, map[string]any{"tenants": tenants})
}

// DemoActivity handles GET /api/v1/analytics/demo/activity.
func (h *Handler) DemoActivity(w http.ResponseWriter, r *http.Request) {
	tenantCtx, ok := h.requireContexts(w, r)
	if !ok {
		return
	}
	if !rejectNonSimulatedSource(w, r) {
		return
	}

	demoTenantID := r.URL.Query().Get("demoTenantId")
	res, err := h.queries.GetDemoActivity(r.Context(), demoTenantID, tenantCtx.Role, parseActivityFilter(r))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	_ = core.WriteJSON(w, http.StatusOK, res)
}

// DemoGraph handles GET /api/v1/analytics/demo/graph.
func (h *Handler) DemoGraph(w http.ResponseWriter, r *http.Request) {
	tenantCtx, ok := h.requireContexts(w, r)
	if !ok {
		return
	}
	if !rejectNonSimulatedSource(w, r) {
		return
	}

	demoTenantID := r.URL.Query().Get("demoTenantId")
	res, err := h.queries.GetDemoGraph(r.Context(), demoTenantID, tenantCtx.Role, parseGraphFilter(r))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	_ = core.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) requireContexts(w http.ResponseWriter, r *http.Request) (core.TenantContext, bool) {
	if _, ok := core.PrincipalFromContext(r.Context()); !ok {
		_ = core.WriteProblem(w, core.ProblemDetail{
			Type:     "about:blank",
			Title:    "Unauthorized",
			Status:   http.StatusUnauthorized,
			Detail:   "Authentication is required.",
			Instance: r.URL.Path,
		})
		return core.TenantContext{}, false
	}

	tenantCtx, ok := core.TenantFromContext(r.Context())
	if !ok {
		_ = core.WriteProblem(w, core.ProblemDetail{
			Type:     "about:blank",
			Title:    "Bad Request",
			Status:   http.StatusBadRequest,
			Detail:   "No active workspace selected.",
			Instance: r.URL.Path,
		})
		return core.TenantContext{}, false
	}
	return tenantCtx, true
}

func rejectNonRealSource(w http.ResponseWriter, r *http.Request) bool {
	src := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("source")))
	if src == "" || src == analyticsmod.SourceReal {
		return true
	}
	_ = core.WriteProblem(w, core.ProblemDetail{
		Type:     "about:blank",
		Title:    "Unprocessable Entity",
		Status:   http.StatusUnprocessableEntity,
		Detail:   "Workspace analytics endpoints serve REAL data only; use /api/v1/analytics/demo/* for synthetic data.",
		Instance: r.URL.Path,
		Errors:   []core.FieldError{{Field: "source", Message: "source must be REAL on workspace analytics endpoints"}},
	})
	return false
}

func rejectNonSimulatedSource(w http.ResponseWriter, r *http.Request) bool {
	src := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("source")))
	if src == "" || src == analyticsmod.SourceSimulated {
		return true
	}
	_ = core.WriteProblem(w, core.ProblemDetail{
		Type:     "about:blank",
		Title:    "Unprocessable Entity",
		Status:   http.StatusUnprocessableEntity,
		Detail:   "Demo analytics endpoints serve SIMULATED data only.",
		Instance: r.URL.Path,
		Errors:   []core.FieldError{{Field: "source", Message: "source must be SIMULATED on demo analytics endpoints"}},
	})
	return false
}

func parseActivityFilter(r *http.Request) analyticsmod.ActivityFilter {
	q := r.URL.Query()
	return analyticsmod.ActivityFilter{
		WindowType: q.Get("windowType"),
		Status:     q.Get("status"),
		From:       q.Get("from"),
		To:         q.Get("to"),
	}
}

func parseGraphFilter(r *http.Request) analyticsmod.GraphFilter {
	q := r.URL.Query()
	return analyticsmod.GraphFilter{
		From:         q.Get("from"),
		To:           q.Get("to"),
		ResourceType: q.Get("resourceType"),
		Action:       q.Get("action"),
		Relationship: q.Get("relationship"),
		VertexType:   q.Get("vertexType"),
	}
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	var valErrs *analyticsmod.ValidationErrors
	if errors.As(err, &valErrs) {
		fields := make([]core.FieldError, 0, len(valErrs.Fields))
		for _, f := range valErrs.Fields {
			fields = append(fields, core.FieldError{Field: f.Field, Message: f.Message})
		}
		_ = core.WriteProblem(w, core.ProblemDetail{
			Type:     "about:blank",
			Title:    "Unprocessable Entity",
			Status:   http.StatusUnprocessableEntity,
			Detail:   "Input validation failed.",
			Instance: r.URL.Path,
			Errors:   fields,
		})
		return
	}

	if errors.Is(err, analyticsmod.ErrForbidden) {
		_ = core.WriteProblem(w, core.ProblemDetail{
			Type:     "about:blank",
			Title:    "Forbidden",
			Status:   http.StatusForbidden,
			Detail:   "You do not have permission to view workspace analytics.",
			Instance: r.URL.Path,
		})
		return
	}

	if errors.Is(err, analyticsmod.ErrDemoTenantNotFound) {
		_ = core.WriteProblem(w, core.ProblemDetail{
			Type:     "about:blank",
			Title:    "Not Found",
			Status:   http.StatusNotFound,
			Detail:   "Synthetic demo tenant not found.",
			Instance: r.URL.Path,
		})
		return
	}

	if h.logger != nil {
		h.logger.ErrorContext(r.Context(), "analytics request failed",
			"request_id", core.RequestIDFromContext(r.Context()),
			"path", r.URL.Path,
			"error", err,
		)
	}
	_ = core.WriteProblem(w, core.ProblemDetail{
		Type:     "about:blank",
		Title:    "Internal Server Error",
		Status:   http.StatusInternalServerError,
		Detail:   "An unexpected error occurred.",
		Instance: r.URL.Path,
	})
}

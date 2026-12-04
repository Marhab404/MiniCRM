package audit

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
	auditmod "github.com/Marhab404/MiniCRM/backend/internal/modules/audit"
)

// Handler translates HTTP requests for tenant-isolated audit queries.
type Handler struct {
	queries *auditmod.Queries
	logger  *slog.Logger
}

// NewHandler constructs an audit HTTP handler.
func NewHandler(queries *auditmod.Queries, logger *slog.Logger) *Handler {
	return &Handler{queries: queries, logger: logger}
}

// List handles GET /api/v1/workspaces/current/audit.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	if _, ok := core.PrincipalFromContext(r.Context()); !ok {
		_ = core.WriteProblem(w, core.ProblemDetail{
			Type:     "about:blank",
			Title:    "Unauthorized",
			Status:   http.StatusUnauthorized,
			Detail:   "Authentication is required.",
			Instance: r.URL.Path,
		})
		return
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
		return
	}

	filter, fieldErrs := parseListQuery(r)
	if len(fieldErrs) > 0 {
		_ = core.WriteProblem(w, core.ProblemDetail{
			Type:     "about:blank",
			Title:    "Unprocessable Entity",
			Status:   http.StatusUnprocessableEntity,
			Detail:   "Input validation failed.",
			Instance: r.URL.Path,
			Errors:   fieldErrs,
		})
		return
	}

	res, err := h.queries.ListEvents(r.Context(), tenantCtx.TenantID, tenantCtx.Role, filter)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	_ = core.WriteJSON(w, http.StatusOK, res)
}

func parseListQuery(r *http.Request) (auditmod.ListFilter, []core.FieldError) {
	q := r.URL.Query()
	var fieldErrs []core.FieldError

	page := 0
	if rawPage := q.Get("page"); rawPage != "" {
		v, err := strconv.Atoi(rawPage)
		if err != nil || v <= 0 {
			fieldErrs = append(fieldErrs, core.FieldError{
				Field:   "page",
				Message: "Page must be a positive integer",
			})
		} else {
			page = v
		}
	}

	pageSize := 0
	if rawSize := q.Get("pageSize"); rawSize != "" {
		v, err := strconv.Atoi(rawSize)
		if err != nil || v <= 0 {
			fieldErrs = append(fieldErrs, core.FieldError{
				Field:   "pageSize",
				Message: "Page size must be between 1 and 100",
			})
		} else {
			pageSize = v
		}
	}

	return auditmod.ListFilter{
		Status:       q.Get("status"),
		ResourceType: q.Get("resourceType"),
		Action:       q.Get("action"),
		Page:         page,
		PageSize:     pageSize,
	}, fieldErrs
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	var valErrs *auditmod.ValidationErrors
	if errors.As(err, &valErrs) {
		fields := make([]core.FieldError, 0, len(valErrs.Fields))
		for _, f := range valErrs.Fields {
			fields = append(fields, core.FieldError{
				Field:   f.Field,
				Message: f.Message,
			})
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

	if errors.Is(err, auditmod.ErrForbidden) {
		_ = core.WriteProblem(w, core.ProblemDetail{
			Type:     "about:blank",
			Title:    "Forbidden",
			Status:   http.StatusForbidden,
			Detail:   "You do not have permission to view workspace audit events.",
			Instance: r.URL.Path,
		})
		return
	}

	if h.logger != nil {
		h.logger.ErrorContext(r.Context(), "audit request failed",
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

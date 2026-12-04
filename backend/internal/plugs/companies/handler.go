package companies

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
	compmod "github.com/Marhab404/MiniCRM/backend/internal/modules/companies"
)

const maxCompanyBodyBytes int64 = 64 * 1024

// Handler translates HTTP requests into company module commands and queries.
type Handler struct {
	commands *compmod.Commands
	queries  *compmod.Queries
	logger   *slog.Logger
	audit    core.AuditRecorder
}

// NewHandler constructs a companies HTTP handler.
func NewHandler(commands *compmod.Commands, queries *compmod.Queries, logger *slog.Logger, audit core.AuditRecorder) *Handler {
	return &Handler{
		commands: commands,
		queries:  queries,
		logger:   logger,
		audit:    audit,
	}
}

// List handles GET /api/v1/workspaces/current/companies.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	tenantCtx, ok := h.requireContext(w, r)
	if !ok {
		return
	}

	filter, fieldErrs := parseListQuery(r)
	if len(fieldErrs) > 0 {
		h.writeValidationErrors(w, r, fieldErrs)
		return
	}

	res, err := h.queries.ListCompanies(r.Context(), tenantCtx.TenantID, tenantCtx.Role, filter)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	_ = core.WriteJSON(w, http.StatusOK, res)
}

// Get handles GET /api/v1/workspaces/current/companies/{companyId}.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	tenantCtx, ok := h.requireContext(w, r)
	if !ok {
		return
	}

	company, err := h.queries.GetCompany(r.Context(), tenantCtx.TenantID, r.PathValue("companyId"), tenantCtx.Role)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	_ = core.WriteJSON(w, http.StatusOK, company)
}

// Create handles POST /api/v1/workspaces/current/companies.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	tenantCtx, ok := h.requireContext(w, r)
	if !ok {
		return
	}

	var input compmod.CompanyFields
	if err := core.DecodeJSON(w, r, maxCompanyBodyBytes, &input); err != nil {
		h.recordCompanyAudit(r, tenantCtx, "", "company.create", core.AuditStatusFailure, "BAD_REQUEST")
		h.writeBadRequest(w, r, "Invalid JSON request payload.")
		return
	}

	company, err := h.commands.CreateCompany(r.Context(), tenantCtx.TenantID, tenantCtx.Role, input)
	if err != nil {
		h.recordCompanyAudit(r, tenantCtx, "", "company.create", companyAuditStatus(err), companyErrorCode(err))
		h.writeError(w, r, err)
		return
	}

	_ = core.WriteJSON(w, http.StatusCreated, company)
}

// Update handles PATCH /api/v1/workspaces/current/companies/{companyId}.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	tenantCtx, ok := h.requireContext(w, r)
	if !ok {
		return
	}

	companyID := r.PathValue("companyId")
	var input compmod.CompanyFields
	if err := core.DecodeJSON(w, r, maxCompanyBodyBytes, &input); err != nil {
		h.recordCompanyAudit(r, tenantCtx, companyID, "company.update", core.AuditStatusFailure, "BAD_REQUEST")
		h.writeBadRequest(w, r, "Invalid JSON request payload.")
		return
	}

	company, err := h.commands.UpdateCompany(r.Context(), tenantCtx.TenantID, companyID, tenantCtx.Role, input)
	if err != nil {
		h.recordCompanyAudit(r, tenantCtx, companyID, "company.update", companyAuditStatus(err), companyErrorCode(err))
		h.writeError(w, r, err)
		return
	}

	_ = core.WriteJSON(w, http.StatusOK, company)
}

// Delete handles DELETE /api/v1/workspaces/current/companies/{companyId}.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	tenantCtx, ok := h.requireContext(w, r)
	if !ok {
		return
	}

	companyID := r.PathValue("companyId")
	if err := h.commands.DeleteCompany(r.Context(), tenantCtx.TenantID, companyID, tenantCtx.Role); err != nil {
		h.recordCompanyAudit(r, tenantCtx, companyID, "company.delete", companyAuditStatus(err), companyErrorCode(err))
		h.writeError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) requireContext(w http.ResponseWriter, r *http.Request) (core.TenantContext, bool) {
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
		h.writeBadRequest(w, r, "No active workspace selected.")
		return core.TenantContext{}, false
	}
	return tenantCtx, true
}

func parseListQuery(r *http.Request) (compmod.ListFilter, []core.FieldError) {
	q := r.URL.Query()
	var fieldErrs []core.FieldError

	page := 0
	if rawPage := q.Get("page"); rawPage != "" {
		v, err := strconv.Atoi(rawPage)
		if err != nil || v <= 0 {
			fieldErrs = append(fieldErrs, core.FieldError{Field: "page", Message: "Page must be a positive integer"})
		} else {
			page = v
		}
	}

	pageSize := 0
	if rawSize := q.Get("pageSize"); rawSize != "" {
		v, err := strconv.Atoi(rawSize)
		if err != nil || v <= 0 {
			fieldErrs = append(fieldErrs, core.FieldError{Field: "pageSize", Message: "Page size must be between 1 and 100"})
		} else {
			pageSize = v
		}
	}

	return compmod.ListFilter{
		Query:    q.Get("q"),
		Industry: q.Get("industry"),
		SortBy:   q.Get("sortBy"),
		SortDir:  q.Get("sortDir"),
		Page:     page,
		PageSize: pageSize,
	}, fieldErrs
}

func (h *Handler) recordCompanyAudit(
	r *http.Request,
	tenantCtx core.TenantContext,
	resourceID string,
	action string,
	status core.AuditStatus,
	errorCode string,
) {
	principal, _ := core.PrincipalFromContext(r.Context())
	core.RecordAuditStandalone(r.Context(), h.audit, core.ActivityEvent{
		TenantID:     core.OptUUID(tenantCtx.TenantID),
		UserID:       core.OptUUID(principal.UserID),
		RoleID:       core.OptString(tenantCtx.Role),
		ResourceID:   core.OptUUID(resourceID),
		ResourceType: "company",
		Action:       action,
		Status:       status,
		ErrorCode:    core.OptString(errorCode),
		DurationMS:   core.DurationSinceStart(r.Context()),
	})
}

func (h *Handler) writeBadRequest(w http.ResponseWriter, r *http.Request, detail string) {
	_ = core.WriteProblem(w, core.ProblemDetail{
		Type:     "about:blank",
		Title:    "Bad Request",
		Status:   http.StatusBadRequest,
		Detail:   detail,
		Instance: r.URL.Path,
	})
}

func (h *Handler) writeValidationErrors(w http.ResponseWriter, r *http.Request, fields []core.FieldError) {
	_ = core.WriteProblem(w, core.ProblemDetail{
		Type:     "about:blank",
		Title:    "Unprocessable Entity",
		Status:   http.StatusUnprocessableEntity,
		Detail:   "Input validation failed.",
		Instance: r.URL.Path,
		Errors:   fields,
	})
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	var valErrs *compmod.ValidationErrors
	if errors.As(err, &valErrs) {
		fields := make([]core.FieldError, 0, len(valErrs.Fields))
		for _, f := range valErrs.Fields {
			fields = append(fields, core.FieldError{Field: f.Field, Message: f.Message})
		}
		h.writeValidationErrors(w, r, fields)
		return
	}

	switch {
	case errors.Is(err, compmod.ErrForbidden):
		_ = core.WriteProblem(w, core.ProblemDetail{
			Type:     "about:blank",
			Title:    "Forbidden",
			Status:   http.StatusForbidden,
			Detail:   "You do not have permission to perform this action.",
			Instance: r.URL.Path,
		})
	case errors.Is(err, compmod.ErrNotFound):
		_ = core.WriteProblem(w, core.ProblemDetail{
			Type:     "about:blank",
			Title:    "Not Found",
			Status:   http.StatusNotFound,
			Detail:   "Company not found.",
			Instance: r.URL.Path,
		})
	default:
		if h.logger != nil {
			h.logger.ErrorContext(r.Context(), "company request failed",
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
}

func companyAuditStatus(err error) core.AuditStatus {
	if errors.Is(err, compmod.ErrForbidden) {
		return core.AuditStatusDenied
	}
	return core.AuditStatusFailure
}

func companyErrorCode(err error) string {
	var valErrs *compmod.ValidationErrors
	switch {
	case errors.As(err, &valErrs):
		return "VALIDATION_ERROR"
	case errors.Is(err, compmod.ErrForbidden):
		return "FORBIDDEN"
	case errors.Is(err, compmod.ErrNotFound):
		return "NOT_FOUND"
	default:
		return "INTERNAL_ERROR"
	}
}

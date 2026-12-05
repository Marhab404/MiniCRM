package deals

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
	dealmod "github.com/Marhab404/MiniCRM/backend/internal/modules/deals"
)

const maxDealBodyBytes int64 = 64 * 1024

// Handler translates HTTP requests into deal module commands and queries.
type Handler struct {
	commands *dealmod.Commands
	queries  *dealmod.Queries
	logger   *slog.Logger
	audit    core.AuditRecorder
}

// NewHandler constructs a deals HTTP handler.
func NewHandler(commands *dealmod.Commands, queries *dealmod.Queries, logger *slog.Logger, audit core.AuditRecorder) *Handler {
	return &Handler{
		commands: commands,
		queries:  queries,
		logger:   logger,
		audit:    audit,
	}
}

// List handles GET /api/v1/workspaces/current/deals.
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

	res, err := h.queries.ListDeals(r.Context(), tenantCtx.TenantID, tenantCtx.Role, filter)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	_ = core.WriteJSON(w, http.StatusOK, res)
}

// Summary handles GET /api/v1/workspaces/current/deals/summary.
func (h *Handler) Summary(w http.ResponseWriter, r *http.Request) {
	tenantCtx, ok := h.requireContext(w, r)
	if !ok {
		return
	}

	kpis, err := h.queries.GetPipelineKPIs(r.Context(), tenantCtx.TenantID, tenantCtx.Role)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	_ = core.WriteJSON(w, http.StatusOK, kpis)
}

// Get handles GET /api/v1/workspaces/current/deals/{dealId}.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	tenantCtx, ok := h.requireContext(w, r)
	if !ok {
		return
	}

	detail, err := h.queries.GetDeal(r.Context(), tenantCtx.TenantID, r.PathValue("dealId"), tenantCtx.Role)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	_ = core.WriteJSON(w, http.StatusOK, detail)
}

// Create handles POST /api/v1/workspaces/current/deals.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	tenantCtx, ok := h.requireContext(w, r)
	if !ok {
		return
	}

	var input dealmod.DealFields
	if err := core.DecodeJSON(w, r, maxDealBodyBytes, &input); err != nil {
		h.recordDealAudit(r, tenantCtx, "", "deal.create", core.AuditStatusFailure, "BAD_REQUEST")
		h.writeBadRequest(w, r, "Invalid JSON request payload.")
		return
	}

	deal, err := h.commands.CreateDeal(r.Context(), tenantCtx.TenantID, tenantCtx.Role, input)
	if err != nil {
		h.recordDealAudit(r, tenantCtx, "", "deal.create", dealAuditStatus(err), dealErrorCode(err))
		h.writeError(w, r, err)
		return
	}

	_ = core.WriteJSON(w, http.StatusCreated, deal)
}

// Update handles PATCH /api/v1/workspaces/current/deals/{dealId}.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	tenantCtx, ok := h.requireContext(w, r)
	if !ok {
		return
	}

	dealID := r.PathValue("dealId")
	var input dealmod.DealFields
	if err := core.DecodeJSON(w, r, maxDealBodyBytes, &input); err != nil {
		h.recordDealAudit(r, tenantCtx, dealID, "deal.update", core.AuditStatusFailure, "BAD_REQUEST")
		h.writeBadRequest(w, r, "Invalid JSON request payload.")
		return
	}

	deal, err := h.commands.UpdateDeal(r.Context(), tenantCtx.TenantID, dealID, tenantCtx.Role, input)
	if err != nil {
		h.recordDealAudit(r, tenantCtx, dealID, "deal.update", dealAuditStatus(err), dealErrorCode(err))
		h.writeError(w, r, err)
		return
	}

	_ = core.WriteJSON(w, http.StatusOK, deal)
}

// TransitionStage handles PATCH /api/v1/workspaces/current/deals/{dealId}/stage.
func (h *Handler) TransitionStage(w http.ResponseWriter, r *http.Request) {
	tenantCtx, ok := h.requireContext(w, r)
	if !ok {
		return
	}

	dealID := r.PathValue("dealId")
	var input dealmod.StageTransitionInput
	if err := core.DecodeJSON(w, r, maxDealBodyBytes, &input); err != nil {
		h.recordDealAudit(r, tenantCtx, dealID, "deal.stage_change", core.AuditStatusFailure, "BAD_REQUEST")
		h.writeBadRequest(w, r, "Invalid JSON request payload.")
		return
	}

	deal, err := h.commands.TransitionDealStage(r.Context(), tenantCtx.TenantID, dealID, tenantCtx.Role, input)
	if err != nil {
		h.recordDealAudit(r, tenantCtx, dealID, "deal.stage_change", dealAuditStatus(err), dealErrorCode(err))
		h.writeError(w, r, err)
		return
	}

	_ = core.WriteJSON(w, http.StatusOK, deal)
}

// Delete handles DELETE /api/v1/workspaces/current/deals/{dealId}.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	tenantCtx, ok := h.requireContext(w, r)
	if !ok {
		return
	}

	dealID := r.PathValue("dealId")
	if err := h.commands.DeleteDeal(r.Context(), tenantCtx.TenantID, dealID, tenantCtx.Role); err != nil {
		h.recordDealAudit(r, tenantCtx, dealID, "deal.delete", dealAuditStatus(err), dealErrorCode(err))
		h.writeError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) requireContext(w http.ResponseWriter, r *http.Request) (core.TenantContext, bool) {
	tenantCtx, ok := core.TenantFromContext(r.Context())
	if !ok || tenantCtx.TenantID == "" {
		_ = core.WriteProblem(w, core.ProblemDetail{
			Type:     "about:blank",
			Title:    "Bad Request",
			Status:   http.StatusBadRequest,
			Detail:   "X-Tenant-ID header is required.",
			Instance: r.URL.Path,
		})
		return core.TenantContext{}, false
	}
	return tenantCtx, true
}

func parseListQuery(r *http.Request) (dealmod.ListFilter, []core.FieldError) {
	q := r.URL.Query()
	var fieldErrs []core.FieldError

	page := 0
	if raw := q.Get("page"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			fieldErrs = append(fieldErrs, core.FieldError{Field: "page", Message: "Page must be an integer"})
		} else {
			page = parsed
		}
	}

	pageSize := 0
	if raw := q.Get("pageSize"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			fieldErrs = append(fieldErrs, core.FieldError{Field: "pageSize", Message: "Page size must be an integer"})
		} else {
			pageSize = parsed
		}
	}

	return dealmod.ListFilter{
		Query:            q.Get("q"),
		Stage:            q.Get("stage"),
		CompanyID:        q.Get("companyId"),
		ContactID:        q.Get("contactId"),
		AssignedToUserID: q.Get("assignedToUserId"),
		SortBy:           q.Get("sortBy"),
		SortDir:          q.Get("sortDir"),
		Page:             page,
		PageSize:         pageSize,
	}, fieldErrs
}

func (h *Handler) recordDealAudit(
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
		ResourceType: "deal",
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
	var valErrs *dealmod.ValidationErrors
	if errors.As(err, &valErrs) {
		fields := make([]core.FieldError, 0, len(valErrs.Fields))
		for _, f := range valErrs.Fields {
			fields = append(fields, core.FieldError{Field: f.Field, Message: f.Message})
		}
		h.writeValidationErrors(w, r, fields)
		return
	}

	switch {
	case errors.Is(err, dealmod.ErrInvalidCompany):
		h.writeValidationErrors(w, r, []core.FieldError{
			{Field: "companyId", Message: "Selected company does not belong to the active workspace"},
		})
	case errors.Is(err, dealmod.ErrInvalidContact):
		h.writeValidationErrors(w, r, []core.FieldError{
			{Field: "contactId", Message: "Selected contact does not belong to the active workspace"},
		})
	case errors.Is(err, dealmod.ErrInvalidAssignee):
		h.writeValidationErrors(w, r, []core.FieldError{
			{Field: "assignedToUserId", Message: "Selected assignee is not a member of the active workspace"},
		})
	case errors.Is(err, dealmod.ErrDealClosed):
		_ = core.WriteProblem(w, core.ProblemDetail{
			Type:     "about:blank",
			Title:    "Conflict",
			Status:   http.StatusConflict,
			Detail:   "Closed deals cannot change pipeline stages.",
			Instance: r.URL.Path,
		})
	case errors.Is(err, dealmod.ErrInvalidStageTransition):
		_ = core.WriteProblem(w, core.ProblemDetail{
			Type:     "about:blank",
			Title:    "Conflict",
			Status:   http.StatusConflict,
			Detail:   "Deal is already in the selected pipeline stage.",
			Instance: r.URL.Path,
		})
	case errors.Is(err, dealmod.ErrForbidden):
		_ = core.WriteProblem(w, core.ProblemDetail{
			Type:     "about:blank",
			Title:    "Forbidden",
			Status:   http.StatusForbidden,
			Detail:   "You do not have permission to perform this action.",
			Instance: r.URL.Path,
		})
	case errors.Is(err, dealmod.ErrNotFound):
		_ = core.WriteProblem(w, core.ProblemDetail{
			Type:     "about:blank",
			Title:    "Not Found",
			Status:   http.StatusNotFound,
			Detail:   "Deal not found.",
			Instance: r.URL.Path,
		})
	default:
		if h.logger != nil {
			h.logger.ErrorContext(r.Context(), "deal request failed",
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

func dealAuditStatus(err error) core.AuditStatus {
	if errors.Is(err, dealmod.ErrForbidden) {
		return core.AuditStatusDenied
	}
	return core.AuditStatusFailure
}

func dealErrorCode(err error) string {
	var valErrs *dealmod.ValidationErrors
	switch {
	case errors.Is(err, dealmod.ErrForbidden):
		return "FORBIDDEN"
	case errors.Is(err, dealmod.ErrNotFound):
		return "NOT_FOUND"
	case errors.Is(err, dealmod.ErrDealClosed):
		return "DEAL_CLOSED"
	case errors.Is(err, dealmod.ErrInvalidStageTransition):
		return "INVALID_STAGE_TRANSITION"
	case errors.Is(err, dealmod.ErrInvalidCompany):
		return "INVALID_COMPANY"
	case errors.Is(err, dealmod.ErrInvalidContact):
		return "INVALID_CONTACT"
	case errors.Is(err, dealmod.ErrInvalidAssignee):
		return "INVALID_ASSIGNEE"
	case errors.As(err, &valErrs):
		return "VALIDATION_FAILED"
	default:
		return "INTERNAL_ERROR"
	}
}

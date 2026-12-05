package contacts

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
	contmod "github.com/Marhab404/MiniCRM/backend/internal/modules/contacts"
)

const maxContactBodyBytes int64 = 64 * 1024

// Handler translates HTTP requests into contact module commands and queries.
type Handler struct {
	commands *contmod.Commands
	queries  *contmod.Queries
	logger   *slog.Logger
	audit    core.AuditRecorder
}

// NewHandler constructs a contacts HTTP handler.
func NewHandler(commands *contmod.Commands, queries *contmod.Queries, logger *slog.Logger, audit core.AuditRecorder) *Handler {
	return &Handler{
		commands: commands,
		queries:  queries,
		logger:   logger,
		audit:    audit,
	}
}

// List handles GET /api/v1/workspaces/current/contacts.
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

	res, err := h.queries.ListContacts(r.Context(), tenantCtx.TenantID, tenantCtx.Role, filter)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	_ = core.WriteJSON(w, http.StatusOK, res)
}

// Get handles GET /api/v1/workspaces/current/contacts/{contactId}.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	tenantCtx, ok := h.requireContext(w, r)
	if !ok {
		return
	}

	contact, err := h.queries.GetContact(r.Context(), tenantCtx.TenantID, r.PathValue("contactId"), tenantCtx.Role)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	_ = core.WriteJSON(w, http.StatusOK, contact)
}

// Create handles POST /api/v1/workspaces/current/contacts.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	tenantCtx, ok := h.requireContext(w, r)
	if !ok {
		return
	}

	var input contmod.ContactFields
	if err := core.DecodeJSON(w, r, maxContactBodyBytes, &input); err != nil {
		h.recordContactAudit(r, tenantCtx, "", "contact.create", core.AuditStatusFailure, "BAD_REQUEST")
		h.writeBadRequest(w, r, "Invalid JSON request payload.")
		return
	}

	contact, err := h.commands.CreateContact(r.Context(), tenantCtx.TenantID, tenantCtx.Role, input)
	if err != nil {
		h.recordContactAudit(r, tenantCtx, "", "contact.create", contactAuditStatus(err), contactErrorCode(err))
		h.writeError(w, r, err)
		return
	}

	_ = core.WriteJSON(w, http.StatusCreated, contact)
}

// Update handles PATCH /api/v1/workspaces/current/contacts/{contactId}.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	tenantCtx, ok := h.requireContext(w, r)
	if !ok {
		return
	}

	contactID := r.PathValue("contactId")
	var input contmod.ContactFields
	if err := core.DecodeJSON(w, r, maxContactBodyBytes, &input); err != nil {
		h.recordContactAudit(r, tenantCtx, contactID, "contact.update", core.AuditStatusFailure, "BAD_REQUEST")
		h.writeBadRequest(w, r, "Invalid JSON request payload.")
		return
	}

	contact, err := h.commands.UpdateContact(r.Context(), tenantCtx.TenantID, contactID, tenantCtx.Role, input)
	if err != nil {
		h.recordContactAudit(r, tenantCtx, contactID, "contact.update", contactAuditStatus(err), contactErrorCode(err))
		h.writeError(w, r, err)
		return
	}

	_ = core.WriteJSON(w, http.StatusOK, contact)
}

// Delete handles DELETE /api/v1/workspaces/current/contacts/{contactId}.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	tenantCtx, ok := h.requireContext(w, r)
	if !ok {
		return
	}

	contactID := r.PathValue("contactId")
	if err := h.commands.DeleteContact(r.Context(), tenantCtx.TenantID, contactID, tenantCtx.Role); err != nil {
		h.recordContactAudit(r, tenantCtx, contactID, "contact.delete", contactAuditStatus(err), contactErrorCode(err))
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

func parseListQuery(r *http.Request) (contmod.ListFilter, []core.FieldError) {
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

	return contmod.ListFilter{
		Query:     q.Get("q"),
		CompanyID: q.Get("companyId"),
		SortBy:    q.Get("sortBy"),
		SortDir:   q.Get("sortDir"),
		Page:      page,
		PageSize:  pageSize,
	}, fieldErrs
}

func (h *Handler) recordContactAudit(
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
		ResourceType: "contact",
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
	var valErrs *contmod.ValidationErrors
	if errors.As(err, &valErrs) {
		fields := make([]core.FieldError, 0, len(valErrs.Fields))
		for _, f := range valErrs.Fields {
			fields = append(fields, core.FieldError{Field: f.Field, Message: f.Message})
		}
		h.writeValidationErrors(w, r, fields)
		return
	}

	if errors.Is(err, contmod.ErrInvalidCompany) {
		h.writeValidationErrors(w, r, []core.FieldError{
			{Field: "companyId", Message: "Selected company does not belong to the active workspace"},
		})
		return
	}

	switch {
	case errors.Is(err, contmod.ErrForbidden):
		_ = core.WriteProblem(w, core.ProblemDetail{
			Type:     "about:blank",
			Title:    "Forbidden",
			Status:   http.StatusForbidden,
			Detail:   "You do not have permission to perform this action.",
			Instance: r.URL.Path,
		})
	case errors.Is(err, contmod.ErrNotFound):
		_ = core.WriteProblem(w, core.ProblemDetail{
			Type:     "about:blank",
			Title:    "Not Found",
			Status:   http.StatusNotFound,
			Detail:   "Contact not found.",
			Instance: r.URL.Path,
		})
	default:
		if h.logger != nil {
			h.logger.ErrorContext(r.Context(), "contact request failed",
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

func contactAuditStatus(err error) core.AuditStatus {
	if errors.Is(err, contmod.ErrForbidden) {
		return core.AuditStatusDenied
	}
	return core.AuditStatusFailure
}

func contactErrorCode(err error) string {
	var valErrs *contmod.ValidationErrors
	switch {
	case errors.As(err, &valErrs):
		return "VALIDATION_ERROR"
	case errors.Is(err, contmod.ErrInvalidCompany):
		return "INVALID_COMPANY"
	case errors.Is(err, contmod.ErrForbidden):
		return "FORBIDDEN"
	case errors.Is(err, contmod.ErrNotFound):
		return "NOT_FOUND"
	default:
		return "INTERNAL_ERROR"
	}
}

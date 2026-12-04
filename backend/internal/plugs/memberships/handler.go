package memberships

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
	memmod "github.com/Marhab404/MiniCRM/backend/internal/modules/memberships"
)

const maxMembershipBodyBytes int64 = 64 * 1024

// Handler translates HTTP requests to membership commands and queries.
type Handler struct {
	commands *memmod.Commands
	queries  *memmod.Queries
	logger   *slog.Logger
	audit    core.AuditRecorder
}

// NewHandler constructs a memberships HTTP handler.
func NewHandler(commands *memmod.Commands, queries *memmod.Queries, logger *slog.Logger, audit core.AuditRecorder) *Handler {
	return &Handler{
		commands: commands,
		queries:  queries,
		logger:   logger,
		audit:    audit,
	}
}

// List handles GET /api/v1/workspaces/current/members.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	tenantCtx, ok := h.requireContext(w, r)
	if !ok {
		return
	}

	items, err := h.queries.ListMembers(r.Context(), tenantCtx.TenantID, memmod.Role(tenantCtx.Role))
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	_ = core.WriteJSON(w, http.StatusOK, map[string]any{
		"members": items,
	})
}

// Add handles POST /api/v1/workspaces/current/members.
func (h *Handler) Add(w http.ResponseWriter, r *http.Request) {
	tenantCtx, ok := h.requireContext(w, r)
	if !ok {
		return
	}

	var input memmod.AddMemberInput
	if err := core.DecodeJSON(w, r, maxMembershipBodyBytes, &input); err != nil {
		h.recordMembershipAudit(r, tenantCtx, "", "membership.add", core.AuditStatusFailure, "BAD_REQUEST")
		h.writeBadRequest(w, r, "Invalid JSON request payload.")
		return
	}

	member, err := h.commands.AddMember(r.Context(), tenantCtx.TenantID, memmod.Role(tenantCtx.Role), input)
	if err != nil {
		h.recordMembershipAudit(r, tenantCtx, "", "membership.add", membershipAuditStatus(err), membershipErrorCode(err))
		h.writeError(w, r, err)
		return
	}

	_ = core.WriteJSON(w, http.StatusCreated, member)
}

// UpdateRole handles PATCH /api/v1/workspaces/current/members/{userId}.
func (h *Handler) UpdateRole(w http.ResponseWriter, r *http.Request) {
	tenantCtx, ok := h.requireContext(w, r)
	if !ok {
		return
	}

	targetUserID := r.PathValue("userId")
	var input memmod.UpdateMemberRoleInput
	if err := core.DecodeJSON(w, r, maxMembershipBodyBytes, &input); err != nil {
		h.recordMembershipAudit(r, tenantCtx, targetUserID, "membership.role.update", core.AuditStatusFailure, "BAD_REQUEST")
		h.writeBadRequest(w, r, "Invalid JSON request payload.")
		return
	}

	member, err := h.commands.UpdateMemberRole(
		r.Context(),
		tenantCtx.TenantID,
		targetUserID,
		memmod.Role(tenantCtx.Role),
		input,
	)
	if err != nil {
		h.recordMembershipAudit(r, tenantCtx, targetUserID, "membership.role.update", membershipAuditStatus(err), membershipErrorCode(err))
		h.writeError(w, r, err)
		return
	}

	_ = core.WriteJSON(w, http.StatusOK, member)
}

// Remove handles DELETE /api/v1/workspaces/current/members/{userId}.
func (h *Handler) Remove(w http.ResponseWriter, r *http.Request) {
	tenantCtx, ok := h.requireContext(w, r)
	if !ok {
		return
	}

	targetUserID := r.PathValue("userId")
	if err := h.commands.RemoveMember(
		r.Context(),
		tenantCtx.TenantID,
		targetUserID,
		memmod.Role(tenantCtx.Role),
	); err != nil {
		h.recordMembershipAudit(r, tenantCtx, targetUserID, "membership.remove", membershipAuditStatus(err), membershipErrorCode(err))
		h.writeError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) requireContext(w http.ResponseWriter, r *http.Request) (core.TenantContext, bool) {
	if _, ok := core.PrincipalFromContext(r.Context()); !ok {
		h.writeUnauthorized(w, r)
		return core.TenantContext{}, false
	}
	tenantCtx, ok := core.TenantFromContext(r.Context())
	if !ok {
		h.writeBadRequest(w, r, "No active workspace selected.")
		return core.TenantContext{}, false
	}
	return tenantCtx, true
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

func (h *Handler) writeUnauthorized(w http.ResponseWriter, r *http.Request) {
	_ = core.WriteProblem(w, core.ProblemDetail{
		Type:     "about:blank",
		Title:    "Unauthorized",
		Status:   http.StatusUnauthorized,
		Detail:   "Authentication is required.",
		Instance: r.URL.Path,
	})
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	var valErrs *memmod.ValidationErrors
	if errors.As(err, &valErrs) {
		fieldErrors := make([]core.FieldError, 0, len(valErrs.Fields))
		for _, f := range valErrs.Fields {
			fieldErrors = append(fieldErrors, core.FieldError{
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
			Errors:   fieldErrors,
		})
		return
	}

	switch {
	case errors.Is(err, memmod.ErrForbidden):
		_ = core.WriteProblem(w, core.ProblemDetail{
			Type:     "about:blank",
			Title:    "Forbidden",
			Status:   http.StatusForbidden,
			Detail:   "You do not have permission to perform this action.",
			Instance: r.URL.Path,
		})
	case errors.Is(err, memmod.ErrUserNotFound):
		_ = core.WriteProblem(w, core.ProblemDetail{
			Type:     "about:blank",
			Title:    "Not Found",
			Status:   http.StatusNotFound,
			Detail:   "No registered user found with that email address.",
			Instance: r.URL.Path,
		})
	case errors.Is(err, memmod.ErrNotFound):
		_ = core.WriteProblem(w, core.ProblemDetail{
			Type:     "about:blank",
			Title:    "Not Found",
			Status:   http.StatusNotFound,
			Detail:   "Membership not found.",
			Instance: r.URL.Path,
		})
	case errors.Is(err, memmod.ErrAlreadyMember):
		_ = core.WriteProblem(w, core.ProblemDetail{
			Type:     "about:blank",
			Title:    "Conflict",
			Status:   http.StatusConflict,
			Detail:   "User is already a member of this workspace.",
			Instance: r.URL.Path,
		})
	case errors.Is(err, memmod.ErrLastAdmin):
		_ = core.WriteProblem(w, core.ProblemDetail{
			Type:     "about:blank",
			Title:    "Conflict",
			Status:   http.StatusConflict,
			Detail:   "Cannot remove or demote the last workspace admin.",
			Instance: r.URL.Path,
		})
	default:
		if h.logger != nil {
			h.logger.ErrorContext(r.Context(), "membership request failed",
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

func (h *Handler) recordMembershipAudit(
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
		ResourceType: "membership",
		Action:       action,
		Status:       status,
		ErrorCode:    core.OptString(errorCode),
		DurationMS:   core.DurationSinceStart(r.Context()),
	})
}

func membershipAuditStatus(err error) core.AuditStatus {
	if errors.Is(err, memmod.ErrForbidden) {
		return core.AuditStatusDenied
	}
	return core.AuditStatusFailure
}

func membershipErrorCode(err error) string {
	var valErrs *memmod.ValidationErrors
	switch {
	case errors.As(err, &valErrs):
		return "VALIDATION_ERROR"
	case errors.Is(err, memmod.ErrForbidden):
		return "FORBIDDEN"
	case errors.Is(err, memmod.ErrUserNotFound):
		return "USER_NOT_FOUND"
	case errors.Is(err, memmod.ErrNotFound):
		return "NOT_FOUND"
	case errors.Is(err, memmod.ErrAlreadyMember):
		return "ALREADY_MEMBER"
	case errors.Is(err, memmod.ErrLastAdmin):
		return "LAST_ADMIN"
	default:
		return "INTERNAL_ERROR"
	}
}

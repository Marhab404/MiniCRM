package workspaces

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
	wsmod "github.com/Marhab404/MiniCRM/backend/internal/modules/workspaces"
)

const maxWorkspaceBodyBytes int64 = 64 * 1024

// Handler translates HTTP requests to workspace commands and queries.
type Handler struct {
	commands         *wsmod.Commands
	queries          *wsmod.Queries
	logger           *slog.Logger
	audit            core.AuditRecorder
	tenantCookieName string
	sessionTTL       time.Duration
	cookieSecure     bool
}

// NewHandler constructs a workspaces HTTP handler.
func NewHandler(
	commands *wsmod.Commands,
	queries *wsmod.Queries,
	logger *slog.Logger,
	audit core.AuditRecorder,
	tenantCookieName string,
	sessionTTL time.Duration,
	cookieSecure bool,
) *Handler {
	return &Handler{
		commands:         commands,
		queries:          queries,
		logger:           logger,
		audit:            audit,
		tenantCookieName: tenantCookieName,
		sessionTTL:       sessionTTL,
		cookieSecure:     cookieSecure,
	}
}

// List handles GET /api/v1/workspaces.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	principal, ok := core.PrincipalFromContext(r.Context())
	if !ok {
		h.writeUnauthorized(w, r)
		return
	}

	items, err := h.queries.ListWorkspaces(r.Context(), principal.UserID)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	_ = core.WriteJSON(w, http.StatusOK, map[string]any{
		"workspaces": items,
	})
}

// Create handles POST /api/v1/workspaces.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	principal, ok := core.PrincipalFromContext(r.Context())
	if !ok {
		h.writeUnauthorized(w, r)
		return
	}

	var input wsmod.CreateWorkspaceInput
	if err := core.DecodeJSON(w, r, maxWorkspaceBodyBytes, &input); err != nil {
		h.recordWorkspaceAudit(r, "", principal.UserID, "", "", "workspace.create", core.AuditStatusFailure, "BAD_REQUEST")
		h.writeBadRequest(w, r, "Invalid JSON request payload.")
		return
	}

	ws, err := h.commands.CreateWorkspace(r.Context(), principal.UserID, input)
	if err != nil {
		h.recordWorkspaceAudit(r, "", principal.UserID, "", "", "workspace.create", core.AuditStatusFailure, workspaceErrorCode(err))
		h.writeError(w, r, err)
		return
	}

	h.setTenantCookie(w, ws.ID)
	_ = core.WriteJSON(w, http.StatusCreated, ws)
}

// Switch handles POST /api/v1/workspaces/switch.
func (h *Handler) Switch(w http.ResponseWriter, r *http.Request) {
	principal, ok := core.PrincipalFromContext(r.Context())
	if !ok {
		h.writeUnauthorized(w, r)
		return
	}

	var input wsmod.SwitchWorkspaceInput
	if err := core.DecodeJSON(w, r, maxWorkspaceBodyBytes, &input); err != nil {
		h.recordWorkspaceAudit(r, "", principal.UserID, "", "", "workspace.switch", core.AuditStatusFailure, "BAD_REQUEST")
		h.writeBadRequest(w, r, "Invalid JSON request payload.")
		return
	}

	ws, err := h.commands.SwitchWorkspace(r.Context(), principal.UserID, input)
	if err != nil {
		status := core.AuditStatusFailure
		if errors.Is(err, wsmod.ErrForbidden) {
			status = core.AuditStatusDenied
		}
		h.recordWorkspaceAudit(r, input.TenantID, principal.UserID, "", input.TenantID, "workspace.switch", status, workspaceErrorCode(err))
		h.writeError(w, r, err)
		return
	}

	h.setTenantCookie(w, ws.ID)
	_ = core.WriteJSON(w, http.StatusOK, ws)
}

// Current handles GET /api/v1/workspaces/current.
func (h *Handler) Current(w http.ResponseWriter, r *http.Request) {
	principal, ok := core.PrincipalFromContext(r.Context())
	if !ok {
		h.writeUnauthorized(w, r)
		return
	}
	tenantCtx, ok := core.TenantFromContext(r.Context())
	if !ok {
		h.writeBadRequest(w, r, "No active workspace selected.")
		return
	}

	ws, err := h.queries.GetCurrentWorkspace(r.Context(), principal.UserID, tenantCtx.TenantID)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	_ = core.WriteJSON(w, http.StatusOK, ws)
}

// UpdateCurrent handles PATCH /api/v1/workspaces/current.
func (h *Handler) UpdateCurrent(w http.ResponseWriter, r *http.Request) {
	principal, ok := core.PrincipalFromContext(r.Context())
	if !ok {
		h.writeUnauthorized(w, r)
		return
	}
	tenantCtx, ok := core.TenantFromContext(r.Context())
	if !ok {
		h.writeBadRequest(w, r, "No active workspace selected.")
		return
	}

	var input wsmod.UpdateWorkspaceInput
	if err := core.DecodeJSON(w, r, maxWorkspaceBodyBytes, &input); err != nil {
		h.recordWorkspaceAudit(r, tenantCtx.TenantID, principal.UserID, tenantCtx.Role, tenantCtx.TenantID, "workspace.update", core.AuditStatusFailure, "BAD_REQUEST")
		h.writeBadRequest(w, r, "Invalid JSON request payload.")
		return
	}

	ws, err := h.commands.UpdateWorkspace(
		r.Context(),
		principal.UserID,
		tenantCtx.TenantID,
		wsmod.Role(tenantCtx.Role),
		input,
	)
	if err != nil {
		status := core.AuditStatusFailure
		if errors.Is(err, wsmod.ErrForbidden) {
			status = core.AuditStatusDenied
		}
		h.recordWorkspaceAudit(r, tenantCtx.TenantID, principal.UserID, tenantCtx.Role, tenantCtx.TenantID, "workspace.update", status, workspaceErrorCode(err))
		h.writeError(w, r, err)
		return
	}

	_ = core.WriteJSON(w, http.StatusOK, ws)
}

// RequireTenant resolves the active tenant from X-Tenant-ID or cookie and validates user membership.
func (h *Handler) RequireTenant(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		principal, ok := core.PrincipalFromContext(r.Context())
		if !ok {
			h.writeUnauthorized(w, r)
			return
		}

		tenantID := h.resolveTenantID(r)
		if tenantID == "" {
			_ = core.WriteProblem(w, core.ProblemDetail{
				Type:     "about:blank",
				Title:    "Bad Request",
				Status:   http.StatusBadRequest,
				Detail:   "No active workspace selected.",
				Instance: r.URL.Path,
			})
			return
		}

		membership, err := h.queries.ValidateMembership(r.Context(), principal.UserID, tenantID)
		if err != nil {
			if errors.Is(err, wsmod.ErrForbidden) {
				h.clearTenantCookie(w)
				h.recordWorkspaceAudit(r, tenantID, principal.UserID, "", tenantID, "workspace.access", core.AuditStatusDenied, "FORBIDDEN")
			}
			h.writeError(w, r, err)
			return
		}

		ctx := core.WithTenantContext(r.Context(), core.TenantContext{
			TenantID: membership.TenantID,
			Role:     string(membership.Role),
		})
		next(w, r.WithContext(ctx))
	}
}

func (h *Handler) resolveTenantID(r *http.Request) string {
	if headerVal := strings.TrimSpace(r.Header.Get("X-Tenant-ID")); headerVal != "" {
		return headerVal
	}
	cookie, err := r.Cookie(h.tenantCookieName)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(cookie.Value)
}

func (h *Handler) setTenantCookie(w http.ResponseWriter, tenantID string) {
	http.SetCookie(w, &http.Cookie{
		Name:     h.tenantCookieName,
		Value:    tenantID,
		Path:     "/",
		Expires:  time.Now().UTC().Add(h.sessionTTL),
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *Handler) clearTenantCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     h.tenantCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Expires:  time.Unix(0, 0).UTC(),
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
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
	var valErrs *wsmod.ValidationErrors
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
	case errors.Is(err, wsmod.ErrSlugTaken):
		_ = core.WriteProblem(w, core.ProblemDetail{
			Type:     "about:blank",
			Title:    "Conflict",
			Status:   http.StatusConflict,
			Detail:   "A workspace with this slug already exists.",
			Instance: r.URL.Path,
		})
	case errors.Is(err, wsmod.ErrForbidden):
		_ = core.WriteProblem(w, core.ProblemDetail{
			Type:     "about:blank",
			Title:    "Forbidden",
			Status:   http.StatusForbidden,
			Detail:   "You do not have access to this workspace.",
			Instance: r.URL.Path,
		})
	case errors.Is(err, wsmod.ErrNotFound):
		_ = core.WriteProblem(w, core.ProblemDetail{
			Type:     "about:blank",
			Title:    "Not Found",
			Status:   http.StatusNotFound,
			Detail:   "Workspace not found.",
			Instance: r.URL.Path,
		})
	default:
		if h.logger != nil {
			h.logger.ErrorContext(r.Context(), "workspace request failed",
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

func (h *Handler) recordWorkspaceAudit(
	r *http.Request,
	tenantID string,
	userID string,
	roleID string,
	resourceID string,
	action string,
	status core.AuditStatus,
	errorCode string,
) {
	core.RecordAuditStandalone(r.Context(), h.audit, core.ActivityEvent{
		TenantID:     core.OptUUID(tenantID),
		UserID:       core.OptUUID(userID),
		RoleID:       core.OptString(roleID),
		ResourceID:   core.OptUUID(resourceID),
		ResourceType: "workspace",
		Action:       action,
		Status:       status,
		ErrorCode:    core.OptString(errorCode),
		DurationMS:   core.DurationSinceStart(r.Context()),
	})
}

func workspaceErrorCode(err error) string {
	var valErrs *wsmod.ValidationErrors
	switch {
	case errors.As(err, &valErrs):
		return "VALIDATION_ERROR"
	case errors.Is(err, wsmod.ErrSlugTaken):
		return "SLUG_TAKEN"
	case errors.Is(err, wsmod.ErrForbidden):
		return "FORBIDDEN"
	case errors.Is(err, wsmod.ErrNotFound):
		return "NOT_FOUND"
	default:
		return "INTERNAL_ERROR"
	}
}

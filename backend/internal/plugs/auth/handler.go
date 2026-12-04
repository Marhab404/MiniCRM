package auth

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
	authmod "github.com/Marhab404/MiniCRM/backend/internal/modules/auth"
)

const maxAuthBodyBytes int64 = 64 * 1024

// Handler translates HTTP requests to auth module commands and queries.
type Handler struct {
	commands         *authmod.Commands
	queries          *authmod.Queries
	limiter          *core.RateLimiter
	logger           *slog.Logger
	audit            core.AuditRecorder
	cookieName       string
	tenantCookieName string
	cookieSecure     bool
}

// NewHandler constructs an auth HTTP handler.
func NewHandler(
	commands *authmod.Commands,
	queries *authmod.Queries,
	limiter *core.RateLimiter,
	logger *slog.Logger,
	audit core.AuditRecorder,
	cookieName string,
	tenantCookieName string,
	cookieSecure bool,
) *Handler {
	return &Handler{
		commands:         commands,
		queries:          queries,
		limiter:          limiter,
		logger:           logger,
		audit:            audit,
		cookieName:       cookieName,
		tenantCookieName: tenantCookieName,
		cookieSecure:     cookieSecure,
	}
}

// Register handles POST /api/v1/auth/register.
func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	if !h.checkRateLimit(w, r, "register", "auth.register") {
		return
	}

	var input authmod.RegisterInput
	if err := core.DecodeJSON(w, r, maxAuthBodyBytes, &input); err != nil {
		h.recordAuthAudit(r, "auth", "auth.register", core.AuditStatusFailure, "", "BAD_REQUEST")
		h.writeBadRequest(w, r)
		return
	}

	res, err := h.commands.Register(r.Context(), input, time.Now().UTC())
	if err != nil {
		h.recordAuthAudit(r, "auth", "auth.register", core.AuditStatusFailure, "", authErrorCode(err))
		h.writeAuthError(w, r, err)
		return
	}

	h.setSessionCookie(w, res.SessionToken, res.ExpiresAt)
	_ = core.WriteJSON(w, http.StatusCreated, res.User)
}

// Login handles POST /api/v1/auth/login.
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	if !h.checkRateLimit(w, r, "login", "auth.login") {
		return
	}

	var input authmod.LoginInput
	if err := core.DecodeJSON(w, r, maxAuthBodyBytes, &input); err != nil {
		h.recordAuthAudit(r, "auth", "auth.login", core.AuditStatusFailure, "", "BAD_REQUEST")
		h.writeBadRequest(w, r)
		return
	}

	currentSessionID := h.sessionIDFromCookie(r)
	res, err := h.commands.Login(r.Context(), input, currentSessionID, time.Now().UTC())
	if err != nil {
		h.recordAuthAudit(r, "auth", "auth.login", core.AuditStatusFailure, "", authErrorCode(err))
		h.writeAuthError(w, r, err)
		return
	}

	h.setSessionCookie(w, res.SessionToken, res.ExpiresAt)
	_ = core.WriteJSON(w, http.StatusOK, res.User)
}

// Logout handles POST /api/v1/auth/logout.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	sessionID := h.sessionIDFromCookie(r)
	if err := h.commands.Logout(r.Context(), sessionID); err != nil {
		h.writeAuthError(w, r, err)
		return
	}

	h.clearSessionCookie(w)
	h.clearTenantCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

// Me handles GET /api/v1/auth/me.
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	principal, ok := core.PrincipalFromContext(r.Context())
	if !ok {
		h.writeUnauthorized(w, r)
		return
	}

	user, err := h.queries.GetCurrentUser(r.Context(), principal.UserID)
	if err != nil {
		h.writeAuthError(w, r, err)
		return
	}

	_ = core.WriteJSON(w, http.StatusOK, user)
}

// UpdateProfile handles PATCH /api/v1/account/profile.
func (h *Handler) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	principal, ok := core.PrincipalFromContext(r.Context())
	if !ok {
		h.writeUnauthorized(w, r)
		return
	}

	var input authmod.UpdateProfileInput
	if err := core.DecodeJSON(w, r, maxAuthBodyBytes, &input); err != nil {
		h.recordAuthAudit(r, "account", "account.profile.update", core.AuditStatusFailure, principal.UserID, "BAD_REQUEST")
		h.writeBadRequest(w, r)
		return
	}

	user, err := h.commands.UpdateProfile(r.Context(), principal.UserID, input)
	if err != nil {
		h.recordAuthAudit(r, "account", "account.profile.update", core.AuditStatusFailure, principal.UserID, authErrorCode(err))
		h.writeAuthError(w, r, err)
		return
	}

	_ = core.WriteJSON(w, http.StatusOK, user)
}

// ChangePassword handles PUT /api/v1/account/password.
func (h *Handler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	principal, ok := core.PrincipalFromContext(r.Context())
	if !ok {
		h.writeUnauthorized(w, r)
		return
	}

	var input authmod.ChangePasswordInput
	if err := core.DecodeJSON(w, r, maxAuthBodyBytes, &input); err != nil {
		h.recordAuthAudit(r, "account", "account.password.change", core.AuditStatusFailure, principal.UserID, "BAD_REQUEST")
		h.writeBadRequest(w, r)
		return
	}

	res, err := h.commands.ChangePassword(r.Context(), principal.UserID, principal.SessionID, input, time.Now().UTC())
	if err != nil {
		h.recordAuthAudit(r, "account", "account.password.change", core.AuditStatusFailure, principal.UserID, authErrorCode(err))
		h.writeAuthError(w, r, err)
		return
	}

	h.setSessionCookie(w, res.SessionToken, res.ExpiresAt)
	w.WriteHeader(http.StatusNoContent)
}

// RequireAuth enforces a valid, unexpired session cookie and injects core.Principal into context.
func (h *Handler) RequireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sessionID := h.sessionIDFromCookie(r)
		session, err := h.queries.AuthenticateSession(r.Context(), sessionID, time.Now().UTC())
		if err != nil {
			h.clearSessionCookie(w)
			h.writeUnauthorized(w, r)
			return
		}

		ctx := core.WithPrincipal(r.Context(), core.Principal{
			UserID:    session.UserID,
			SessionID: session.ID,
		})
		next(w, r.WithContext(ctx))
	}
}

func (h *Handler) checkRateLimit(w http.ResponseWriter, r *http.Request, keyPrefix, auditAction string) bool {
	if h.limiter == nil {
		return true
	}
	key := keyPrefix + ":" + core.ClientIP(r)
	if !h.limiter.Allow(key, time.Now().UTC()) {
		h.recordAuthAudit(r, "auth", auditAction, core.AuditStatusDenied, "", "RATE_LIMITED")
		_ = core.WriteProblem(w, core.ProblemDetail{
			Type:     "about:blank",
			Title:    "Too Many Requests",
			Status:   http.StatusTooManyRequests,
			Detail:   "Too many authentication attempts. Please try again later.",
			Instance: r.URL.Path,
		})
		return false
	}
	return true
}

func (h *Handler) recordAuthAudit(
	r *http.Request,
	resourceType string,
	action string,
	status core.AuditStatus,
	userID string,
	errorCode string,
) {
	core.RecordAuditStandalone(r.Context(), h.audit, core.ActivityEvent{
		UserID:       core.OptUUID(userID),
		ResourceID:   core.OptString(userID),
		ResourceType: resourceType,
		Action:       action,
		Status:       status,
		ErrorCode:    core.OptString(errorCode),
		DurationMS:   core.DurationSinceStart(r.Context()),
	})
}

func authErrorCode(err error) string {
	var valErrs *authmod.ValidationErrors
	switch {
	case errors.As(err, &valErrs):
		return "VALIDATION_ERROR"
	case errors.Is(err, authmod.ErrEmailTaken):
		return "EMAIL_TAKEN"
	case errors.Is(err, authmod.ErrInvalidCredentials):
		return "INVALID_CREDENTIALS"
	case errors.Is(err, authmod.ErrUnauthorized):
		return "UNAUTHORIZED"
	default:
		return "INTERNAL_ERROR"
	}
}

func (h *Handler) sessionIDFromCookie(r *http.Request) string {
	cookie, err := r.Cookie(h.cookieName)
	if err != nil || cookie.Value == "" {
		return ""
	}
	return core.HashToken(cookie.Value)
}

func (h *Handler) setSessionCookie(w http.ResponseWriter, rawToken string, expiresAt time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     h.cookieName,
		Value:    rawToken,
		Path:     "/",
		Expires:  expiresAt,
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *Handler) clearSessionCookie(w http.ResponseWriter) {
	h.clearCookie(w, h.cookieName)
}

func (h *Handler) clearTenantCookie(w http.ResponseWriter) {
	if h.tenantCookieName != "" {
		h.clearCookie(w, h.tenantCookieName)
	}
}

func (h *Handler) clearCookie(w http.ResponseWriter, name string) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Expires:  time.Unix(0, 0).UTC(),
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *Handler) writeBadRequest(w http.ResponseWriter, r *http.Request) {
	_ = core.WriteProblem(w, core.ProblemDetail{
		Type:     "about:blank",
		Title:    "Bad Request",
		Status:   http.StatusBadRequest,
		Detail:   "Invalid JSON request payload.",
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

func (h *Handler) writeAuthError(w http.ResponseWriter, r *http.Request, err error) {
	var valErrs *authmod.ValidationErrors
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
	case errors.Is(err, authmod.ErrEmailTaken):
		_ = core.WriteProblem(w, core.ProblemDetail{
			Type:     "about:blank",
			Title:    "Conflict",
			Status:   http.StatusConflict,
			Detail:   "An account with this email already exists.",
			Instance: r.URL.Path,
		})
	case errors.Is(err, authmod.ErrInvalidCredentials):
		_ = core.WriteProblem(w, core.ProblemDetail{
			Type:     "about:blank",
			Title:    "Unauthorized",
			Status:   http.StatusUnauthorized,
			Detail:   "Invalid email or password.",
			Instance: r.URL.Path,
		})
	case errors.Is(err, authmod.ErrUnauthorized):
		h.writeUnauthorized(w, r)
	default:
		if h.logger != nil {
			h.logger.ErrorContext(r.Context(), "auth request failed",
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

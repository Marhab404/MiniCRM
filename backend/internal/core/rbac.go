package core

import "net/http"

// Role represents a user's workspace-scoped authorization role.
type Role string

const (
	// RoleAdmin grants full workspace and membership administration access.
	RoleAdmin Role = "ADMIN"
	// RoleManager grants read access to workspace settings and member lists.
	RoleManager Role = "MANAGER"
	// RoleMember grants standard workspace read access.
	RoleMember Role = "MEMBER"
)

// Permission represents a discrete capability checked against a workspace role.
type Permission string

const (
	PermWorkspaceRead     Permission = "workspace:read"
	PermWorkspaceUpdate   Permission = "workspace:update"
	PermMembersRead       Permission = "members:read"
	PermMembersAdd        Permission = "members:add"
	PermMembersUpdateRole Permission = "members:update_role"
	PermMembersRemove     Permission = "members:remove"
	PermAuditRead         Permission = "audit:read"
	PermAnalyticsRead     Permission = "analytics:read"
	PermCompaniesRead     Permission = "companies:read"
	PermCompaniesCreate   Permission = "companies:create"
	PermCompaniesUpdate   Permission = "companies:update"
	PermCompaniesDelete   Permission = "companies:delete"
	PermContactsRead      Permission = "contacts:read"
	PermContactsCreate    Permission = "contacts:create"
	PermContactsUpdate    Permission = "contacts:update"
	PermContactsDelete    Permission = "contacts:delete"
	PermDealsRead         Permission = "deals:read"
	PermDealsCreate       Permission = "deals:create"
	PermDealsUpdate       Permission = "deals:update"
	PermDealsDelete       Permission = "deals:delete"
)

var rolePermissions = map[Role]map[Permission]bool{
	RoleAdmin: {
		PermWorkspaceRead:     true,
		PermWorkspaceUpdate:   true,
		PermMembersRead:       true,
		PermMembersAdd:        true,
		PermMembersUpdateRole: true,
		PermMembersRemove:     true,
		PermAuditRead:         true,
		PermAnalyticsRead:     true,
		PermCompaniesRead:     true,
		PermCompaniesCreate:   true,
		PermCompaniesUpdate:   true,
		PermCompaniesDelete:   true,
		PermContactsRead:      true,
		PermContactsCreate:    true,
		PermContactsUpdate:    true,
		PermContactsDelete:    true,
		PermDealsRead:         true,
		PermDealsCreate:       true,
		PermDealsUpdate:       true,
		PermDealsDelete:       true,
	},
	RoleManager: {
		PermWorkspaceRead:   true,
		PermMembersRead:     true,
		PermAuditRead:       true,
		PermAnalyticsRead:   true,
		PermCompaniesRead:   true,
		PermCompaniesCreate: true,
		PermCompaniesUpdate: true,
		PermCompaniesDelete: true,
		PermContactsRead:    true,
		PermContactsCreate:  true,
		PermContactsUpdate:  true,
		PermContactsDelete:  true,
		PermDealsRead:       true,
		PermDealsCreate:     true,
		PermDealsUpdate:     true,
		PermDealsDelete:     true,
	},
	RoleMember: {
		PermWorkspaceRead: true,
		PermCompaniesRead: true,
		PermContactsRead:  true,
		PermDealsRead:     true,
	},
}

// IsValidRole reports whether role is one of ADMIN, MANAGER, or MEMBER.
func IsValidRole(role string) bool {
	_, ok := rolePermissions[Role(role)]
	return ok
}

// HasPermission reports whether the given role grants the requested permission.
func HasPermission(role Role, perm Permission) bool {
	perms, ok := rolePermissions[role]
	if !ok {
		return false
	}
	return perms[perm]
}

// RequirePermission enforces that the active tenant role in context grants perm.
func RequirePermission(perm Permission) func(http.HandlerFunc) http.HandlerFunc {
	return RequirePermissionWithAudit(perm, nil, "", "")
}

// RequirePermissionWithAudit enforces perm and records a DENIED audit event on RBAC rejection.
func RequirePermissionWithAudit(
	perm Permission,
	recorder AuditRecorder,
	resourceType string,
	action string,
) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			tenantCtx, ok := TenantFromContext(r.Context())
			if !ok {
				_ = WriteProblem(w, ProblemDetail{
					Type:     "about:blank",
					Title:    "Bad Request",
					Status:   http.StatusBadRequest,
					Detail:   "No active workspace selected.",
					Instance: r.URL.Path,
				})
				return
			}

			if !HasPermission(Role(tenantCtx.Role), perm) {
				principal, _ := PrincipalFromContext(r.Context())
				if resourceType != "" && action != "" {
					RecordAuditStandalone(r.Context(), recorder, ActivityEvent{
						TenantID:     OptUUID(tenantCtx.TenantID),
						UserID:       OptUUID(principal.UserID),
						RoleID:       OptString(tenantCtx.Role),
						ResourceType: resourceType,
						Action:       action,
						Status:       AuditStatusDenied,
						ErrorCode:    OptString("FORBIDDEN"),
						DurationMS:   DurationSinceStart(r.Context()),
					})
				}
				_ = WriteProblem(w, ProblemDetail{
					Type:     "about:blank",
					Title:    "Forbidden",
					Status:   http.StatusForbidden,
					Detail:   "You do not have permission to perform this action.",
					Instance: r.URL.Path,
				})
				return
			}

			next(w, r)
		}
	}
}

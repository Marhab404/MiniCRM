package memberships

import "time"

// Role represents a workspace membership role within this module.
type Role string

const (
	RoleAdmin   Role = "ADMIN"
	RoleManager Role = "MANAGER"
	RoleMember  Role = "MEMBER"
)

// IsValidRole reports whether role matches an allowed CRM-7 role.
func IsValidRole(role Role) bool {
	return role == RoleAdmin || role == RoleManager || role == RoleMember
}

// Member is the workspace membership read model returned to callers.
type Member struct {
	UserID   string    `json:"userId"`
	Name     string    `json:"name"`
	Email    string    `json:"email"`
	Role     Role      `json:"role"`
	JoinedAt time.Time `json:"joinedAt"`
}

// AddMemberInput is the command input for adding an existing user to a workspace.
type AddMemberInput struct {
	Email string `json:"email"`
	Role  Role   `json:"role"`
}

// UpdateMemberRoleInput is the command input for changing an existing member's role.
type UpdateMemberRoleInput struct {
	Role Role `json:"role"`
}

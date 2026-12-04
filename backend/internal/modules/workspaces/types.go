package workspaces

import "time"

// Role represents a user's membership role within a workspace.
type Role string

const (
	RoleAdmin   Role = "ADMIN"
	RoleManager Role = "MANAGER"
	RoleMember  Role = "MEMBER"
)

// Workspace is the tenant read model enriched with the caller's membership role.
type Workspace struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Slug      string    `json:"slug"`
	Role      Role      `json:"role"`
	CreatedAt time.Time `json:"createdAt"`
}

// Membership represents a user's validated access inside a tenant.
type Membership struct {
	TenantID string
	UserID   string
	Role     Role
}

// CreateWorkspaceInput is the command input for creating a workspace.
type CreateWorkspaceInput struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
}

// SwitchWorkspaceInput is the command input for selecting an active workspace.
type SwitchWorkspaceInput struct {
	TenantID string `json:"tenantId"`
}

// UpdateWorkspaceInput is the command input for updating workspace settings.
type UpdateWorkspaceInput struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
}

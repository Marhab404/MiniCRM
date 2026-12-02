package workspaces

import "context"

// ReadPort defines side-effect-free workspace and membership persistence reads.
type ReadPort interface {
	ListUserWorkspaces(ctx context.Context, userID string) ([]Workspace, error)
	GetUserWorkspace(ctx context.Context, userID, tenantID string) (Workspace, error)
	GetMembership(ctx context.Context, userID, tenantID string) (Membership, error)
}

// WritePort defines transactional workspace persistence mutations.
type WritePort interface {
	CreateWorkspaceWithAdmin(ctx context.Context, userID, name, slug string) (Workspace, error)
	UpdateWorkspace(ctx context.Context, tenantID, userID, name, slug string) (Workspace, error)
}

package workspaces

import (
	"context"
	"errors"
)

// Queries encapsulates side-effect-free workspace and membership read operations.
type Queries struct {
	reads ReadPort
}

// NewQueries constructs a Queries handler.
func NewQueries(reads ReadPort) *Queries {
	return &Queries{reads: reads}
}

// ListWorkspaces returns all workspaces the user belongs to.
func (q *Queries) ListWorkspaces(ctx context.Context, userID string) ([]Workspace, error) {
	items, err := q.reads.ListUserWorkspaces(ctx, userID)
	if err != nil {
		return nil, err
	}
	if items == nil {
		return []Workspace{}, nil
	}
	return items, nil
}

// ValidateMembership verifies that userID is a member of tenantID.
func (q *Queries) ValidateMembership(ctx context.Context, userID, tenantID string) (Membership, error) {
	if userID == "" || tenantID == "" {
		return Membership{}, ErrForbidden
	}
	m, err := q.reads.GetMembership(ctx, userID, tenantID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Membership{}, ErrForbidden
		}
		return Membership{}, err
	}
	return m, nil
}

// GetCurrentWorkspace returns the workspace read model scoped to (userID, tenantID).
func (q *Queries) GetCurrentWorkspace(ctx context.Context, userID, tenantID string) (Workspace, error) {
	ws, err := q.reads.GetUserWorkspace(ctx, userID, tenantID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Workspace{}, ErrForbidden
		}
		return Workspace{}, err
	}
	return ws, nil
}

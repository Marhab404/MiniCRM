package memberships

import "context"

// Queries encapsulates workspace membership read operations.
type Queries struct {
	reads ReadPort
}

// NewQueries constructs a Queries handler.
func NewQueries(reads ReadPort) *Queries {
	return &Queries{reads: reads}
}

// ListMembers returns all members of tenantID when the actor holds ADMIN or MANAGER role.
func (q *Queries) ListMembers(ctx context.Context, tenantID string, actorRole Role) ([]Member, error) {
	if actorRole != RoleAdmin && actorRole != RoleManager {
		return nil, ErrForbidden
	}
	items, err := q.reads.ListMembers(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if items == nil {
		return []Member{}, nil
	}
	return items, nil
}

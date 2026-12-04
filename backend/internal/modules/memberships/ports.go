package memberships

import "context"

// ReadPort provides tenant-scoped membership read access.
type ReadPort interface {
	ListMembers(ctx context.Context, tenantID string) ([]Member, error)
}

// WritePort provides atomic tenant-scoped membership state mutations.
type WritePort interface {
	AddMemberByEmail(ctx context.Context, tenantID, email string, role Role) (Member, error)
	UpdateMemberRole(ctx context.Context, tenantID, targetUserID string, newRole Role) (Member, error)
	RemoveMember(ctx context.Context, tenantID, targetUserID string) error
}

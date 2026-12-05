package contacts

import "context"

// ReadPort provides tenant-scoped contact query operations.
type ReadPort interface {
	ListContacts(ctx context.Context, tenantID string, filter ListFilter) (ListResult, error)
	GetContact(ctx context.Context, tenantID, contactID string) (Contact, error)
}

// WritePort provides atomic tenant-scoped contact mutations.
type WritePort interface {
	CreateContact(ctx context.Context, tenantID string, fields ContactFields) (Contact, error)
	UpdateContact(ctx context.Context, tenantID, contactID string, fields ContactFields) (Contact, error)
	DeleteContact(ctx context.Context, tenantID, contactID string) error
}

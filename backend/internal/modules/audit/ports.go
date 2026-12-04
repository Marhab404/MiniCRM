package audit

import "context"

// ReadPort provides tenant-isolated audit history queries.
type ReadPort interface {
	ListTenantEvents(ctx context.Context, tenantID string, filter ListFilter) (ListResult, error)
}

package companies

import "context"

// ReadPort provides tenant-scoped company query operations.
type ReadPort interface {
	ListCompanies(ctx context.Context, tenantID string, filter ListFilter) (ListResult, error)
	GetCompany(ctx context.Context, tenantID, companyID string) (Company, error)
}

// WritePort provides atomic tenant-scoped company mutations.
type WritePort interface {
	CreateCompany(ctx context.Context, tenantID string, fields CompanyFields) (Company, error)
	UpdateCompany(ctx context.Context, tenantID, companyID string, fields CompanyFields) (Company, error)
	DeleteCompany(ctx context.Context, tenantID, companyID string) error
}

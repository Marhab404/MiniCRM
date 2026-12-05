package deals

import "context"

// ReadPort defines tenant-scoped deal read queries.
type ReadPort interface {
	ListDeals(ctx context.Context, tenantID string, filter ListFilter) (ListResult, error)
	GetDeal(ctx context.Context, tenantID, dealID string) (DealDetail, error)
	GetPipelineKPIs(ctx context.Context, tenantID string) (PipelineKPIs, error)
}

// WritePort defines tenant-scoped deal mutations.
type WritePort interface {
	CreateDeal(ctx context.Context, tenantID string, fields DealFields) (Deal, error)
	UpdateDeal(ctx context.Context, tenantID, dealID string, fields DealFields) (Deal, error)
	TransitionDealStage(ctx context.Context, tenantID, dealID, targetStage string) (Deal, error)
	DeleteDeal(ctx context.Context, tenantID, dealID string) error
}

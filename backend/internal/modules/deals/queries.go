package deals

import (
	"context"
	"strings"
)

// Queries encapsulates tenant-scoped deal read operations.
type Queries struct {
	reads ReadPort
}

// NewQueries constructs a Queries handler.
func NewQueries(reads ReadPort) *Queries {
	return &Queries{reads: reads}
}

// ListDeals returns filtered, sorted, paginated deals strictly scoped to tenantID.
func (q *Queries) ListDeals(ctx context.Context, tenantID, actorRole string, filter ListFilter) (ListResult, error) {
	if !canReadDeals(actorRole) {
		return ListResult{}, ErrForbidden
	}

	normalized, fields := normalizeFilter(filter)
	if len(fields) > 0 {
		return ListResult{}, &ValidationErrors{Fields: fields}
	}

	res, err := q.reads.ListDeals(ctx, tenantID, normalized)
	if err != nil {
		return ListResult{}, err
	}
	if res.Deals == nil {
		res.Deals = []Deal{}
	}
	res.Page = normalized.Page
	res.PageSize = normalized.PageSize
	return res, nil
}

// GetDeal returns a single deal with its stage history strictly within tenantID.
func (q *Queries) GetDeal(ctx context.Context, tenantID, dealID, actorRole string) (DealDetail, error) {
	if !canReadDeals(actorRole) {
		return DealDetail{}, ErrForbidden
	}
	if strings.TrimSpace(dealID) == "" {
		return DealDetail{}, ErrNotFound
	}
	detail, err := q.reads.GetDeal(ctx, tenantID, strings.TrimSpace(dealID))
	if err != nil {
		return DealDetail{}, err
	}
	if detail.History == nil {
		detail.History = []DealStatusHistory{}
	}
	return detail, nil
}

// GetPipelineKPIs returns pipeline KPIs strictly scoped to tenantID.
func (q *Queries) GetPipelineKPIs(ctx context.Context, tenantID, actorRole string) (PipelineKPIs, error) {
	if !canReadDeals(actorRole) {
		return PipelineKPIs{}, ErrForbidden
	}
	kpis, err := q.reads.GetPipelineKPIs(ctx, tenantID)
	if err != nil {
		return PipelineKPIs{}, err
	}
	kpis.ConversionRate = CalculateConversionRate(kpis.WonDeals, kpis.LostDeals)
	return kpis, nil
}

func canReadDeals(actorRole string) bool {
	return actorRole == "ADMIN" || actorRole == "MANAGER" || actorRole == "MEMBER"
}

func normalizeFilter(raw ListFilter) (ListFilter, []ValidationError) {
	var fields []ValidationError

	query := strings.ToLower(strings.TrimSpace(raw.Query))
	if len(query) > 100 {
		fields = append(fields, ValidationError{Field: "q", Message: "Search query must be at most 100 characters"})
	}

	stage := strings.ToUpper(strings.TrimSpace(raw.Stage))
	if stage != "" && !IsValidStage(stage) {
		fields = append(fields, ValidationError{Field: "stage", Message: "Stage filter must be NEW, CONTACTED, NEGOTIATION, WON, or LOST"})
	}

	companyID := strings.ToLower(strings.TrimSpace(raw.CompanyID))
	if companyID != "" && !isCanonicalUUID(companyID) {
		fields = append(fields, ValidationError{Field: "companyId", Message: "Company filter must be a valid UUID"})
	}

	contactID := strings.ToLower(strings.TrimSpace(raw.ContactID))
	if contactID != "" && !isCanonicalUUID(contactID) {
		fields = append(fields, ValidationError{Field: "contactId", Message: "Contact filter must be a valid UUID"})
	}

	assignedToUserID := strings.ToLower(strings.TrimSpace(raw.AssignedToUserID))
	if assignedToUserID != "" && !isCanonicalUUID(assignedToUserID) {
		fields = append(fields, ValidationError{Field: "assignedToUserId", Message: "Assigned member filter must be a valid UUID"})
	}

	sortBy := strings.TrimSpace(raw.SortBy)
	if sortBy == "" {
		sortBy = "createdAt"
	}
	switch sortBy {
	case "title", "stage", "amountCents", "expectedCloseDate", "createdAt", "updatedAt":
	default:
		fields = append(fields, ValidationError{
			Field:   "sortBy",
			Message: "Sort field must be title, stage, amountCents, expectedCloseDate, createdAt, or updatedAt",
		})
	}

	sortDir := strings.ToLower(strings.TrimSpace(raw.SortDir))
	if sortDir == "" {
		if sortBy == "title" {
			sortDir = "asc"
		} else {
			sortDir = "desc"
		}
	}
	switch sortDir {
	case "asc", "desc":
	default:
		fields = append(fields, ValidationError{
			Field:   "sortDir",
			Message: "Sort direction must be asc or desc",
		})
	}

	page := raw.Page
	if page == 0 {
		page = DefaultPage
	} else if page < 1 {
		fields = append(fields, ValidationError{Field: "page", Message: "Page must be at least 1"})
	}

	pageSize := raw.PageSize
	if pageSize == 0 {
		pageSize = DefaultPageSize
	} else if pageSize < 1 || pageSize > MaxPageSize {
		fields = append(fields, ValidationError{Field: "pageSize", Message: "Page size must be between 1 and 100"})
	}

	return ListFilter{
		Query:            query,
		Stage:            stage,
		CompanyID:        companyID,
		ContactID:        contactID,
		AssignedToUserID: assignedToUserID,
		SortBy:           sortBy,
		SortDir:          sortDir,
		Page:             page,
		PageSize:         pageSize,
	}, fields
}

package companies

import (
	"context"
	"strings"
)

// Queries encapsulates tenant-scoped company read operations.
type Queries struct {
	reads ReadPort
}

// NewQueries constructs a Queries handler.
func NewQueries(reads ReadPort) *Queries {
	return &Queries{reads: reads}
}

// ListCompanies returns filtered, sorted, paginated companies strictly scoped to tenantID.
func (q *Queries) ListCompanies(ctx context.Context, tenantID, actorRole string, filter ListFilter) (ListResult, error) {
	if !canReadCompanies(actorRole) {
		return ListResult{}, ErrForbidden
	}

	normalized, fields := normalizeFilter(filter)
	if len(fields) > 0 {
		return ListResult{}, &ValidationErrors{Fields: fields}
	}

	res, err := q.reads.ListCompanies(ctx, tenantID, normalized)
	if err != nil {
		return ListResult{}, err
	}
	if res.Companies == nil {
		res.Companies = []Company{}
	}
	res.Page = normalized.Page
	res.PageSize = normalized.PageSize
	return res, nil
}

// GetCompany returns a single company by ID strictly within tenantID.
func (q *Queries) GetCompany(ctx context.Context, tenantID, companyID, actorRole string) (Company, error) {
	if !canReadCompanies(actorRole) {
		return Company{}, ErrForbidden
	}
	if strings.TrimSpace(companyID) == "" {
		return Company{}, ErrNotFound
	}
	return q.reads.GetCompany(ctx, tenantID, strings.TrimSpace(companyID))
}

func canReadCompanies(actorRole string) bool {
	return actorRole == "ADMIN" || actorRole == "MANAGER" || actorRole == "MEMBER"
}

func normalizeFilter(raw ListFilter) (ListFilter, []ValidationError) {
	var fields []ValidationError

	query := strings.ToLower(strings.TrimSpace(raw.Query))
	if len(query) > 100 {
		fields = append(fields, ValidationError{Field: "q", Message: "Search query must be at most 100 characters"})
	}

	industry := strings.ToLower(strings.TrimSpace(raw.Industry))
	if len(industry) > maxIndustryLength {
		fields = append(fields, ValidationError{Field: "industry", Message: "Industry filter must be at most 80 characters"})
	}

	sortBy := strings.TrimSpace(raw.SortBy)
	if sortBy == "" {
		sortBy = "createdAt"
	}
	switch sortBy {
	case "name", "industry", "createdAt", "updatedAt":
	default:
		fields = append(fields, ValidationError{
			Field:   "sortBy",
			Message: "Sort field must be name, industry, createdAt, or updatedAt",
		})
	}

	sortDir := strings.ToLower(strings.TrimSpace(raw.SortDir))
	if sortDir == "" {
		if sortBy == "name" {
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
	} else if page < 0 {
		fields = append(fields, ValidationError{Field: "page", Message: "Page must be a positive integer"})
	}

	pageSize := raw.PageSize
	if pageSize == 0 {
		pageSize = DefaultPageSize
	} else if pageSize < 0 || pageSize > MaxPageSize {
		fields = append(fields, ValidationError{Field: "pageSize", Message: "Page size must be between 1 and 100"})
	}

	return ListFilter{
		Query:    query,
		Industry: industry,
		SortBy:   sortBy,
		SortDir:  sortDir,
		Page:     page,
		PageSize: pageSize,
	}, fields
}

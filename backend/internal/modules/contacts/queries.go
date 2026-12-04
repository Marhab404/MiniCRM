package contacts

import (
	"context"
	"strings"
)

// Queries encapsulates tenant-scoped contact read operations.
type Queries struct {
	reads ReadPort
}

// NewQueries constructs a Queries handler.
func NewQueries(reads ReadPort) *Queries {
	return &Queries{reads: reads}
}

// ListContacts returns filtered, sorted, paginated contacts strictly scoped to tenantID.
func (q *Queries) ListContacts(ctx context.Context, tenantID, actorRole string, filter ListFilter) (ListResult, error) {
	if !canReadContacts(actorRole) {
		return ListResult{}, ErrForbidden
	}

	normalized, fields := normalizeFilter(filter)
	if len(fields) > 0 {
		return ListResult{}, &ValidationErrors{Fields: fields}
	}

	res, err := q.reads.ListContacts(ctx, tenantID, normalized)
	if err != nil {
		return ListResult{}, err
	}
	if res.Contacts == nil {
		res.Contacts = []Contact{}
	}
	res.Page = normalized.Page
	res.PageSize = normalized.PageSize
	return res, nil
}

// GetContact returns a single contact by ID strictly within tenantID.
func (q *Queries) GetContact(ctx context.Context, tenantID, contactID, actorRole string) (Contact, error) {
	if !canReadContacts(actorRole) {
		return Contact{}, ErrForbidden
	}
	if strings.TrimSpace(contactID) == "" {
		return Contact{}, ErrNotFound
	}
	return q.reads.GetContact(ctx, tenantID, strings.TrimSpace(contactID))
}

func canReadContacts(actorRole string) bool {
	return actorRole == "ADMIN" || actorRole == "MANAGER" || actorRole == "MEMBER"
}

func normalizeFilter(raw ListFilter) (ListFilter, []ValidationError) {
	var fields []ValidationError

	query := strings.ToLower(strings.TrimSpace(raw.Query))
	if len(query) > 100 {
		fields = append(fields, ValidationError{Field: "q", Message: "Search query must be at most 100 characters"})
	}

	companyID := strings.ToLower(strings.TrimSpace(raw.CompanyID))
	if companyID != "" && !isCanonicalUUID(companyID) {
		fields = append(fields, ValidationError{Field: "companyId", Message: "Company filter must be a valid UUID"})
	}

	sortBy := strings.TrimSpace(raw.SortBy)
	if sortBy == "" {
		sortBy = "createdAt"
	}
	switch sortBy {
	case "name", "firstName", "lastName", "email", "jobTitle", "createdAt", "updatedAt":
	default:
		fields = append(fields, ValidationError{
			Field:   "sortBy",
			Message: "Sort field must be name, firstName, lastName, email, jobTitle, createdAt, or updatedAt",
		})
	}

	sortDir := strings.ToLower(strings.TrimSpace(raw.SortDir))
	if sortDir == "" {
		if sortBy == "name" || sortBy == "firstName" || sortBy == "lastName" {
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
		Query:     query,
		CompanyID: companyID,
		SortBy:    sortBy,
		SortDir:   sortDir,
		Page:      page,
		PageSize:  pageSize,
	}, fields
}

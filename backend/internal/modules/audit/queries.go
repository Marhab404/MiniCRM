package audit

import (
	"context"
	"strings"
)

// Queries encapsulates read-only audit history operations.
type Queries struct {
	reads ReadPort
}

// NewQueries constructs a Queries handler.
func NewQueries(reads ReadPort) *Queries {
	return &Queries{reads: reads}
}

// ListEvents returns filtered, paginated audit events strictly scoped to tenantID.
func (q *Queries) ListEvents(ctx context.Context, tenantID, actorRole string, filter ListFilter) (ListResult, error) {
	if actorRole != "ADMIN" && actorRole != "MANAGER" {
		return ListResult{}, ErrForbidden
	}

	normalized, fields := normalizeFilter(filter)
	if len(fields) > 0 {
		return ListResult{}, &ValidationErrors{Fields: fields}
	}

	res, err := q.reads.ListTenantEvents(ctx, tenantID, normalized)
	if err != nil {
		return ListResult{}, err
	}
	if res.Events == nil {
		res.Events = []Event{}
	}
	res.Page = normalized.Page
	res.PageSize = normalized.PageSize
	return res, nil
}

func normalizeFilter(raw ListFilter) (ListFilter, []ValidationError) {
	var fields []ValidationError

	status := strings.ToUpper(strings.TrimSpace(raw.Status))
	if status != "" && status != StatusSuccess && status != StatusFailure && status != StatusDenied {
		fields = append(fields, ValidationError{
			Field:   "status",
			Message: "Status must be SUCCESS, FAILURE, or DENIED",
		})
	}

	resourceType := strings.ToLower(strings.TrimSpace(raw.ResourceType))
	if len(resourceType) > 64 {
		fields = append(fields, ValidationError{
			Field:   "resourceType",
			Message: "Resource type must be at most 64 characters",
		})
	}

	action := strings.ToLower(strings.TrimSpace(raw.Action))
	if len(action) > 100 {
		fields = append(fields, ValidationError{
			Field:   "action",
			Message: "Action filter must be at most 100 characters",
		})
	}

	page := raw.Page
	if page == 0 {
		page = DefaultPage
	} else if page < 0 {
		fields = append(fields, ValidationError{
			Field:   "page",
			Message: "Page must be a positive integer",
		})
	}

	pageSize := raw.PageSize
	if pageSize == 0 {
		pageSize = DefaultPageSize
	} else if pageSize < 0 || pageSize > MaxPageSize {
		fields = append(fields, ValidationError{
			Field:   "pageSize",
			Message: "Page size must be between 1 and 100",
		})
	}

	return ListFilter{
		Status:       status,
		ResourceType: resourceType,
		Action:       action,
		Page:         page,
		PageSize:     pageSize,
	}, fields
}

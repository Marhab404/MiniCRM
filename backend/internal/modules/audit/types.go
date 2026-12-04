package audit

import "time"

const (
	StatusSuccess = "SUCCESS"
	StatusFailure = "FAILURE"
	StatusDenied  = "DENIED"
)

const (
	DefaultPage     = 1
	DefaultPageSize = 20
	MaxPageSize     = 100
)

// Event represents an append-only audit log entry matching the standardized event contract.
type Event struct {
	EventID      string    `json:"event_id"`
	TenantID     *string   `json:"tenant_id"`
	UserID       *string   `json:"user_id"`
	RoleID       *string   `json:"role_id"`
	ResourceID   *string   `json:"resource_id"`
	ResourceType string    `json:"resource_type"`
	Action       string    `json:"action"`
	Status       string    `json:"status"`
	ErrorCode    *string   `json:"error_code"`
	DurationMS   int64     `json:"duration_ms"`
	EventTime    time.Time `json:"event_time"`
}

// ListFilter configures tenant-scoped audit filtering and pagination.
type ListFilter struct {
	Status       string
	ResourceType string
	Action       string
	Page         int
	PageSize     int
}

// ListResult holds a page of tenant-scoped audit events and total row count.
type ListResult struct {
	Events   []Event `json:"events"`
	Total    int64   `json:"total"`
	Page     int     `json:"page"`
	PageSize int     `json:"pageSize"`
}

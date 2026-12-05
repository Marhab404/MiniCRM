package contacts

import "time"

const (
	DefaultPage     = 1
	DefaultPageSize = 20
	MaxPageSize     = 100
)

// Contact represents a tenant-scoped CRM contact record with optional company association.
type Contact struct {
	ID          string    `json:"id"`
	TenantID    string    `json:"tenantId"`
	CompanyID   string    `json:"companyId"`
	CompanyName string    `json:"companyName"`
	FirstName   string    `json:"firstName"`
	LastName    string    `json:"lastName"`
	Email       string    `json:"email"`
	Phone       string    `json:"phone"`
	JobTitle    string    `json:"jobTitle"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// ContactFields holds normalized contact attributes for create and update commands.
type ContactFields struct {
	CompanyID string `json:"companyId"`
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
	Email     string `json:"email"`
	Phone     string `json:"phone"`
	JobTitle  string `json:"jobTitle"`
}

// ListFilter configures tenant-scoped contact search, filtering, sorting, and pagination.
type ListFilter struct {
	Query     string
	CompanyID string
	SortBy    string
	SortDir   string
	Page      int
	PageSize  int
}

// ListResult holds a page of tenant-scoped contacts and total row count.
type ListResult struct {
	Contacts []Contact `json:"contacts"`
	Total    int64     `json:"total"`
	Page     int       `json:"page"`
	PageSize int       `json:"pageSize"`
}

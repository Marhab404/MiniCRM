package companies

import "time"

const (
	DefaultPage     = 1
	DefaultPageSize = 20
	MaxPageSize     = 100
)

// Company represents a tenant-scoped CRM company record.
type Company struct {
	ID        string    `json:"id"`
	TenantID  string    `json:"tenantId"`
	Name      string    `json:"name"`
	Industry  string    `json:"industry"`
	Website   string    `json:"website"`
	Email     string    `json:"email"`
	Phone     string    `json:"phone"`
	Address   string    `json:"address"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// CompanyFields holds normalized company attributes for create and update commands.
type CompanyFields struct {
	Name     string `json:"name"`
	Industry string `json:"industry"`
	Website  string `json:"website"`
	Email    string `json:"email"`
	Phone    string `json:"phone"`
	Address  string `json:"address"`
}

// ListFilter configures tenant-scoped search, filtering, sorting, and pagination.
type ListFilter struct {
	Query    string
	Industry string
	SortBy   string
	SortDir  string
	Page     int
	PageSize int
}

// ListResult holds a page of tenant-scoped companies and total row count.
type ListResult struct {
	Companies []Company `json:"companies"`
	Total     int64     `json:"total"`
	Page      int       `json:"page"`
	PageSize  int       `json:"pageSize"`
}

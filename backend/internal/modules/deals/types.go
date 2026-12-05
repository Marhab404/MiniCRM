package deals

import (
	"math"
	"time"
)

const (
	DefaultPage     = 1
	DefaultPageSize = 20
	MaxPageSize     = 100
)

const (
	StageNew         = "NEW"
	StageContacted   = "CONTACTED"
	StageNegotiation = "NEGOTIATION"
	StageWon         = "WON"
	StageLost        = "LOST"
)

// AllStages lists pipeline stages in canonical sales order.
var AllStages = []string{
	StageNew,
	StageContacted,
	StageNegotiation,
	StageWon,
	StageLost,
}

// IsValidStage reports whether stage is a recognized pipeline stage.
func IsValidStage(stage string) bool {
	switch stage {
	case StageNew, StageContacted, StageNegotiation, StageWon, StageLost:
		return true
	default:
		return false
	}
}

// IsClosedStage reports whether stage is a terminal outcome (WON or LOST).
func IsClosedStage(stage string) bool {
	return stage == StageWon || stage == StageLost
}

// Deal represents a tenant-scoped sales pipeline opportunity.
type Deal struct {
	ID                string     `json:"id"`
	TenantID          string     `json:"tenantId"`
	Title             string     `json:"title"`
	Stage             string     `json:"stage"`
	AmountCents       int64      `json:"amountCents"`
	ExpectedCloseDate string     `json:"expectedCloseDate"`
	ClosedAt          *time.Time `json:"closedAt,omitempty"`
	AssignedToUserID  string     `json:"assignedToUserId"`
	AssignedToName    string     `json:"assignedToName"`
	CompanyID         string     `json:"companyId"`
	CompanyName       string     `json:"companyName"`
	ContactID         string     `json:"contactId"`
	ContactName       string     `json:"contactName"`
	CreatedAt         time.Time  `json:"createdAt"`
	UpdatedAt         time.Time  `json:"updatedAt"`
}

// DealStatusHistory records a single immutable pipeline stage transition.
type DealStatusHistory struct {
	ID              string    `json:"id"`
	DealID          string    `json:"dealId"`
	FromStage       string    `json:"fromStage"`
	ToStage         string    `json:"toStage"`
	ChangedByUserID string    `json:"changedByUserId"`
	ChangedByName   string    `json:"changedByName"`
	ChangedAt       time.Time `json:"changedAt"`
}

// DealDetail pairs a deal record with its chronological stage transition history.
type DealDetail struct {
	Deal    Deal                `json:"deal"`
	History []DealStatusHistory `json:"history"`
}

// DealFields holds normalized attributes for deal create and update commands.
type DealFields struct {
	Title             string `json:"title"`
	Stage             string `json:"stage"`
	AmountCents       int64  `json:"amountCents"`
	ExpectedCloseDate string `json:"expectedCloseDate"`
	AssignedToUserID  string `json:"assignedToUserId"`
	CompanyID         string `json:"companyId"`
	ContactID         string `json:"contactId"`
}

// StageTransitionInput holds the target pipeline stage for a stage transition command.
type StageTransitionInput struct {
	Stage string `json:"stage"`
}

// ListFilter configures tenant-scoped deal search, filtering, sorting, and pagination.
type ListFilter struct {
	Query            string
	Stage            string
	CompanyID        string
	ContactID        string
	AssignedToUserID string
	SortBy           string
	SortDir          string
	Page             int
	PageSize         int
}

// ListResult holds a page of tenant-scoped deals and total matching row count.
type ListResult struct {
	Deals    []Deal `json:"deals"`
	Total    int64  `json:"total"`
	Page     int    `json:"page"`
	PageSize int    `json:"pageSize"`
}

// PipelineKPIs summarizes pipeline counts, value in exact cents, and closed win rate.
type PipelineKPIs struct {
	TotalDeals      int64   `json:"totalDeals"`
	OpenDeals       int64   `json:"openDeals"`
	WonDeals        int64   `json:"wonDeals"`
	LostDeals       int64   `json:"lostDeals"`
	TotalValueCents int64   `json:"totalValueCents"`
	OpenValueCents  int64   `json:"openValueCents"`
	WonValueCents   int64   `json:"wonValueCents"`
	ConversionRate  float64 `json:"conversionRate"`
}

// CalculateConversionRate computes wonDeals / (wonDeals + lostDeals) * 100 rounded to one decimal place.
func CalculateConversionRate(wonDeals, lostDeals int64) float64 {
	closed := wonDeals + lostDeals
	if closed <= 0 || wonDeals <= 0 {
		return 0
	}
	return math.Round((float64(wonDeals)/float64(closed))*1000) / 10
}

// CalculatePipelineKPIs aggregates counts, exact-cent totals, and win rate across deals.
func CalculatePipelineKPIs(deals []Deal) PipelineKPIs {
	var out PipelineKPIs
	for _, d := range deals {
		out.TotalDeals++
		out.TotalValueCents += d.AmountCents
		switch d.Stage {
		case StageWon:
			out.WonDeals++
			out.WonValueCents += d.AmountCents
		case StageLost:
			out.LostDeals++
		default:
			out.OpenDeals++
			out.OpenValueCents += d.AmountCents
		}
	}
	out.ConversionRate = CalculateConversionRate(out.WonDeals, out.LostDeals)
	return out
}

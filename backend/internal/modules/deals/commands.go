package deals

import (
	"context"
	"strings"
	"time"
)

const (
	maxTitleLength  = 200
	expectedDateFmt = "2006-01-02"
)

// Commands encapsulates tenant-scoped deal mutations.
type Commands struct {
	writes WritePort
}

// NewCommands constructs a Commands handler.
func NewCommands(writes WritePort) *Commands {
	return &Commands{writes: writes}
}

// CreateDeal validates input and creates a deal scoped to tenantID.
func (c *Commands) CreateDeal(ctx context.Context, tenantID, actorRole string, input DealFields) (Deal, error) {
	if !canMutateDeals(actorRole) {
		return Deal{}, ErrForbidden
	}
	if strings.TrimSpace(input.Stage) == "" {
		input.Stage = StageNew
	}
	normalized, fields := validateAndNormalize(input)
	if len(fields) > 0 {
		return Deal{}, &ValidationErrors{Fields: fields}
	}
	return c.writes.CreateDeal(ctx, tenantID, normalized)
}

// UpdateDeal validates input and updates dealID strictly within tenantID.
func (c *Commands) UpdateDeal(ctx context.Context, tenantID, dealID, actorRole string, input DealFields) (Deal, error) {
	if !canMutateDeals(actorRole) {
		return Deal{}, ErrForbidden
	}
	if strings.TrimSpace(dealID) == "" {
		return Deal{}, ErrNotFound
	}
	normalized, fields := validateAndNormalize(input)
	if len(fields) > 0 {
		return Deal{}, &ValidationErrors{Fields: fields}
	}
	return c.writes.UpdateDeal(ctx, tenantID, strings.TrimSpace(dealID), normalized)
}

// TransitionDealStage validates the target stage and advances dealID within tenantID.
func (c *Commands) TransitionDealStage(ctx context.Context, tenantID, dealID, actorRole string, input StageTransitionInput) (Deal, error) {
	if !canMutateDeals(actorRole) {
		return Deal{}, ErrForbidden
	}
	if strings.TrimSpace(dealID) == "" {
		return Deal{}, ErrNotFound
	}
	targetStage := strings.ToUpper(strings.TrimSpace(input.Stage))
	if !IsValidStage(targetStage) {
		return Deal{}, &ValidationErrors{
			Fields: []ValidationError{{
				Field:   "stage",
				Message: "Stage must be NEW, CONTACTED, NEGOTIATION, WON, or LOST",
			}},
		}
	}
	return c.writes.TransitionDealStage(ctx, tenantID, strings.TrimSpace(dealID), targetStage)
}

// DeleteDeal removes dealID strictly within tenantID.
func (c *Commands) DeleteDeal(ctx context.Context, tenantID, dealID, actorRole string) error {
	if !canMutateDeals(actorRole) {
		return ErrForbidden
	}
	if strings.TrimSpace(dealID) == "" {
		return ErrNotFound
	}
	return c.writes.DeleteDeal(ctx, tenantID, strings.TrimSpace(dealID))
}

// ValidateStageTransition verifies pipeline stage rules and closing constraints.
func ValidateStageTransition(currentStage, targetStage string, amountCents int64) error {
	if IsClosedStage(currentStage) {
		return ErrDealClosed
	}
	if currentStage == targetStage {
		return ErrInvalidStageTransition
	}
	if targetStage == StageWon && amountCents <= 0 {
		return &ValidationErrors{
			Fields: []ValidationError{{
				Field:   "amountCents",
				Message: "Deal amount must be greater than zero before closing as WON",
			}},
		}
	}
	return nil
}

func canMutateDeals(actorRole string) bool {
	return actorRole == "ADMIN" || actorRole == "MANAGER"
}

func validateAndNormalize(raw DealFields) (DealFields, []ValidationError) {
	out := DealFields{
		Title:             strings.TrimSpace(raw.Title),
		Stage:             strings.ToUpper(strings.TrimSpace(raw.Stage)),
		AmountCents:       raw.AmountCents,
		ExpectedCloseDate: strings.TrimSpace(raw.ExpectedCloseDate),
		AssignedToUserID:  strings.ToLower(strings.TrimSpace(raw.AssignedToUserID)),
		CompanyID:         strings.ToLower(strings.TrimSpace(raw.CompanyID)),
		ContactID:         strings.ToLower(strings.TrimSpace(raw.ContactID)),
	}

	var errs []ValidationError
	if out.Title == "" {
		errs = append(errs, ValidationError{Field: "title", Message: "Deal title is required"})
	} else if len(out.Title) > maxTitleLength {
		errs = append(errs, ValidationError{Field: "title", Message: "Deal title must be at most 200 characters"})
	}

	if !IsValidStage(out.Stage) {
		errs = append(errs, ValidationError{Field: "stage", Message: "Stage must be NEW, CONTACTED, NEGOTIATION, WON, or LOST"})
	}

	if out.AmountCents < 0 {
		errs = append(errs, ValidationError{Field: "amountCents", Message: "Deal amount cannot be negative"})
	} else if out.Stage == StageWon && out.AmountCents <= 0 {
		errs = append(errs, ValidationError{Field: "amountCents", Message: "Won deal amount must be greater than zero"})
	}

	if out.ExpectedCloseDate != "" {
		if _, err := time.Parse(expectedDateFmt, out.ExpectedCloseDate); err != nil {
			errs = append(errs, ValidationError{Field: "expectedCloseDate", Message: "Expected closing date must be in YYYY-MM-DD format"})
		}
	}

	if out.AssignedToUserID != "" && !isCanonicalUUID(out.AssignedToUserID) {
		errs = append(errs, ValidationError{Field: "assignedToUserId", Message: "Assigned member ID must be a valid UUID"})
	}
	if out.CompanyID != "" && !isCanonicalUUID(out.CompanyID) {
		errs = append(errs, ValidationError{Field: "companyId", Message: "Company ID must be a valid UUID"})
	}
	if out.ContactID != "" && !isCanonicalUUID(out.ContactID) {
		errs = append(errs, ValidationError{Field: "contactId", Message: "Contact ID must be a valid UUID"})
	}

	return out, errs
}

func isCanonicalUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
				return false
			}
		}
	}
	return true
}

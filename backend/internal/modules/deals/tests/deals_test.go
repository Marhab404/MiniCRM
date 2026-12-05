package tests

import (
	"context"
	"errors"
	"testing"

	"github.com/Marhab404/MiniCRM/backend/internal/modules/deals"
)

type fakeDealRepo struct {
	lastFilter deals.ListFilter
	lastFields deals.DealFields
	lastStage  string
	listResult deals.ListResult
	detail     deals.DealDetail
	kpis       deals.PipelineKPIs
	deal       deals.Deal
	err        error
}

func (f *fakeDealRepo) ListDeals(_ context.Context, _ string, filter deals.ListFilter) (deals.ListResult, error) {
	f.lastFilter = filter
	return f.listResult, f.err
}

func (f *fakeDealRepo) GetDeal(_ context.Context, _, _ string) (deals.DealDetail, error) {
	return f.detail, f.err
}

func (f *fakeDealRepo) GetPipelineKPIs(_ context.Context, _ string) (deals.PipelineKPIs, error) {
	return f.kpis, f.err
}

func (f *fakeDealRepo) CreateDeal(_ context.Context, tenantID string, fields deals.DealFields) (deals.Deal, error) {
	f.lastFields = fields
	if f.err != nil {
		return deals.Deal{}, f.err
	}
	out := f.deal
	out.TenantID = tenantID
	out.Title = fields.Title
	out.Stage = fields.Stage
	out.AmountCents = fields.AmountCents
	return out, nil
}

func (f *fakeDealRepo) UpdateDeal(_ context.Context, _, _ string, fields deals.DealFields) (deals.Deal, error) {
	f.lastFields = fields
	return f.deal, f.err
}

func (f *fakeDealRepo) TransitionDealStage(_ context.Context, _, _, targetStage string) (deals.Deal, error) {
	f.lastStage = targetStage
	return f.deal, f.err
}

func (f *fakeDealRepo) DeleteDeal(_ context.Context, _, _ string) error {
	return f.err
}

func TestDealCommandsRBACAndValidation(t *testing.T) {
	repo := &fakeDealRepo{}
	cmds := deals.NewCommands(repo)

	if _, err := cmds.CreateDeal(context.Background(), "t-1", "MEMBER", deals.DealFields{Title: "Acme", AmountCents: 1000}); !errors.Is(err, deals.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for MEMBER create, got %v", err)
	}

	if _, err := cmds.TransitionDealStage(context.Background(), "t-1", "d-1", "MEMBER", deals.StageTransitionInput{Stage: "WON"}); !errors.Is(err, deals.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for MEMBER stage transition, got %v", err)
	}

	if err := cmds.DeleteDeal(context.Background(), "t-1", "d-1", "MEMBER"); !errors.Is(err, deals.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for MEMBER delete, got %v", err)
	}

	// Winning a deal requires positive amountCents.
	_, err := cmds.CreateDeal(context.Background(), "t-1", "ADMIN", deals.DealFields{
		Title:       "Zero Won",
		Stage:       deals.StageWon,
		AmountCents: 0,
	})
	var valErrs *deals.ValidationErrors
	if !errors.As(err, &valErrs) || len(valErrs.Fields) != 1 || valErrs.Fields[0].Field != "amountCents" {
		t.Fatalf("expected amountCents validation error for WON deal with 0 cents, got %v", err)
	}

	// Invalid date, negative amount, bad UUIDs caught cleanly.
	_, err = cmds.CreateDeal(context.Background(), "t-1", "MANAGER", deals.DealFields{
		Title:             " ",
		Stage:             "BOGUS",
		AmountCents:       -5,
		ExpectedCloseDate: "05-12-2026",
		AssignedToUserID:  "not-uuid",
		CompanyID:         "not-uuid",
		ContactID:         "not-uuid",
	})
	if !errors.As(err, &valErrs) || len(valErrs.Fields) != 7 {
		t.Fatalf("expected 7 field validation errors, got %#v (%v)", valErrs, err)
	}

	created, err := cmds.CreateDeal(context.Background(), "t-1", "MANAGER", deals.DealFields{
		Title:             "  Annual Renewal  ",
		AmountCents:       250000,
		ExpectedCloseDate: "2026-12-31",
		CompanyID:         "11111111-1111-1111-1111-111111111111",
	})
	if err != nil {
		t.Fatalf("expected valid deal creation, got %v", err)
	}
	if created.Stage != deals.StageNew || repo.lastFields.Title != "Annual Renewal" {
		t.Fatalf("expected normalized NEW deal, got stage=%q title=%q", created.Stage, repo.lastFields.Title)
	}
}

func TestValidateStageTransitionAndKPIs(t *testing.T) {
	if err := deals.ValidateStageTransition(deals.StageWon, deals.StageNegotiation, 1000); !errors.Is(err, deals.ErrDealClosed) {
		t.Fatalf("expected ErrDealClosed from WON, got %v", err)
	}
	if err := deals.ValidateStageTransition(deals.StageLost, deals.StageNew, 1000); !errors.Is(err, deals.ErrDealClosed) {
		t.Fatalf("expected ErrDealClosed from LOST, got %v", err)
	}
	if err := deals.ValidateStageTransition(deals.StageNew, deals.StageNew, 1000); !errors.Is(err, deals.ErrInvalidStageTransition) {
		t.Fatalf("expected ErrInvalidStageTransition for same stage, got %v", err)
	}

	err := deals.ValidateStageTransition(deals.StageNegotiation, deals.StageWon, 0)
	var valErrs *deals.ValidationErrors
	if !errors.As(err, &valErrs) {
		t.Fatalf("expected ValidationErrors closing 0-cent deal as WON, got %v", err)
	}
	if err := deals.ValidateStageTransition(deals.StageNegotiation, deals.StageWon, 50000); err != nil {
		t.Fatalf("expected valid close as WON with positive amount, got %v", err)
	}

	kpis := deals.CalculatePipelineKPIs([]deals.Deal{
		{Stage: deals.StageNew, AmountCents: 100000},
		{Stage: deals.StageContacted, AmountCents: 200000},
		{Stage: deals.StageNegotiation, AmountCents: 300000},
		{Stage: deals.StageWon, AmountCents: 400000},
		{Stage: deals.StageWon, AmountCents: 150000},
		{Stage: deals.StageLost, AmountCents: 50000},
	})
	if kpis.TotalDeals != 6 || kpis.OpenDeals != 3 || kpis.WonDeals != 2 || kpis.LostDeals != 1 {
		t.Fatalf("unexpected deal counts: %+v", kpis)
	}
	if kpis.TotalValueCents != 1200000 || kpis.OpenValueCents != 600000 || kpis.WonValueCents != 550000 {
		t.Fatalf("unexpected cent totals: %+v", kpis)
	}
	// 2 / (2 + 1) * 100 = 66.7
	if kpis.ConversionRate != 66.7 {
		t.Fatalf("expected ConversionRate 66.7, got %v", kpis.ConversionRate)
	}
	if rate := deals.CalculateConversionRate(0, 0); rate != 0 {
		t.Fatalf("expected 0 conversion rate with zero closed deals, got %v", rate)
	}
}

func TestDealQueriesNormalization(t *testing.T) {
	repo := &fakeDealRepo{}
	queries := deals.NewQueries(repo)

	if _, err := queries.ListDeals(context.Background(), "t-1", "GUEST", deals.ListFilter{}); !errors.Is(err, deals.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for unknown role, got %v", err)
	}

	res, err := queries.ListDeals(context.Background(), "t-1", "MEMBER", deals.ListFilter{
		Query:  "  Enterprise ",
		Stage:  "negotiation",
		SortBy: "amountCents",
	})
	if err != nil {
		t.Fatalf("expected list query to succeed for MEMBER, got %v", err)
	}
	if res.Page != 1 || res.PageSize != 20 || repo.lastFilter.Stage != deals.StageNegotiation || repo.lastFilter.SortDir != "desc" {
		t.Fatalf("unexpected normalized list filter: %+v res=%+v", repo.lastFilter, res)
	}
}

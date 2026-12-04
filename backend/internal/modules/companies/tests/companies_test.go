package tests

import (
	"context"
	"errors"
	"testing"
	"time"

	compmod "github.com/Marhab404/MiniCRM/backend/internal/modules/companies"
)

type stubPort struct {
	items map[string]compmod.Company
}

func newStubPort() *stubPort {
	return &stubPort{items: make(map[string]compmod.Company)}
}

func (s *stubPort) ListCompanies(_ context.Context, _ string, _ compmod.ListFilter) (compmod.ListResult, error) {
	out := make([]compmod.Company, 0, len(s.items))
	for _, c := range s.items {
		out = append(out, c)
	}
	return compmod.ListResult{Companies: out, Total: int64(len(out))}, nil
}

func (s *stubPort) GetCompany(_ context.Context, tenantID, companyID string) (compmod.Company, error) {
	c, ok := s.items[tenantID+":"+companyID]
	if !ok {
		return compmod.Company{}, compmod.ErrNotFound
	}
	return c, nil
}

func (s *stubPort) CreateCompany(_ context.Context, tenantID string, fields compmod.CompanyFields) (compmod.Company, error) {
	now := time.Now().UTC()
	c := compmod.Company{
		ID:        "c-1",
		TenantID:  tenantID,
		Name:      fields.Name,
		Industry:  fields.Industry,
		Website:   fields.Website,
		Email:     fields.Email,
		Phone:     fields.Phone,
		Address:   fields.Address,
		CreatedAt: now,
		UpdatedAt: now,
	}
	s.items[tenantID+":c-1"] = c
	return c, nil
}

func (s *stubPort) UpdateCompany(_ context.Context, tenantID, companyID string, fields compmod.CompanyFields) (compmod.Company, error) {
	key := tenantID + ":" + companyID
	c, ok := s.items[key]
	if !ok {
		return compmod.Company{}, compmod.ErrNotFound
	}
	c.Name = fields.Name
	c.Industry = fields.Industry
	c.Website = fields.Website
	c.Email = fields.Email
	c.Phone = fields.Phone
	c.Address = fields.Address
	c.UpdatedAt = time.Now().UTC()
	s.items[key] = c
	return c, nil
}

func (s *stubPort) DeleteCompany(_ context.Context, tenantID, companyID string) error {
	key := tenantID + ":" + companyID
	if _, ok := s.items[key]; !ok {
		return compmod.ErrNotFound
	}
	delete(s.items, key)
	return nil
}

func TestCompaniesModuleCQRSValidationAndRoles(t *testing.T) {
	ctx := context.Background()
	port := newStubPort()
	commands := compmod.NewCommands(port)
	queries := compmod.NewQueries(port)

	// MEMBER cannot mutate.
	if _, err := commands.CreateCompany(ctx, "t-1", "MEMBER", compmod.CompanyFields{Name: "Acme"}); !errors.Is(err, compmod.ErrForbidden) {
		t.Fatalf("member create err = %v, want ErrForbidden", err)
	}

	// Invalid website and email rejected.
	if _, err := commands.CreateCompany(ctx, "t-1", "MANAGER", compmod.CompanyFields{
		Name:    "Acme",
		Website: "ftp://bad.local",
		Email:   "not-email",
	}); !errors.Is(err, compmod.ErrValidation) {
		t.Fatalf("validation err = %v, want ErrValidation", err)
	}

	// MANAGER creates, ADMIN updates, MEMBER reads.
	created, err := commands.CreateCompany(ctx, "t-1", "MANAGER", compmod.CompanyFields{
		Name:     "  Acme Corp ",
		Industry: "Software",
		Website:  "https://acme.example.com",
		Email:    "Sales@Acme.Example.com",
	})
	if err != nil || created.Name != "Acme Corp" || created.Email != "sales@acme.example.com" {
		t.Fatalf("unexpected created company: %+v, err=%v", created, err)
	}

	got, err := queries.GetCompany(ctx, "t-1", created.ID, "MEMBER")
	if err != nil || got.ID != created.ID {
		t.Fatalf("member get err = %v", err)
	}

	if _, err := queries.ListCompanies(ctx, "t-1", "MEMBER", compmod.ListFilter{SortBy: "invalid"}); !errors.Is(err, compmod.ErrValidation) {
		t.Fatalf("invalid sortBy err = %v, want ErrValidation", err)
	}

	if err := commands.DeleteCompany(ctx, "t-1", created.ID, "ADMIN"); err != nil {
		t.Fatalf("admin delete err = %v", err)
	}
}

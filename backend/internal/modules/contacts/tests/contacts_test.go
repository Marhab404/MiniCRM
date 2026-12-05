package tests

import (
	"context"
	"errors"
	"testing"
	"time"

	contmod "github.com/Marhab404/MiniCRM/backend/internal/modules/contacts"
)

type stubPort struct {
	items map[string]contmod.Contact
}

func newStubPort() *stubPort {
	return &stubPort{items: make(map[string]contmod.Contact)}
}

func (s *stubPort) ListContacts(_ context.Context, _ string, _ contmod.ListFilter) (contmod.ListResult, error) {
	out := make([]contmod.Contact, 0, len(s.items))
	for _, c := range s.items {
		out = append(out, c)
	}
	return contmod.ListResult{Contacts: out, Total: int64(len(out))}, nil
}

func (s *stubPort) GetContact(_ context.Context, tenantID, contactID string) (contmod.Contact, error) {
	c, ok := s.items[tenantID+":"+contactID]
	if !ok {
		return contmod.Contact{}, contmod.ErrNotFound
	}
	return c, nil
}

func (s *stubPort) CreateContact(_ context.Context, tenantID string, fields contmod.ContactFields) (contmod.Contact, error) {
	now := time.Now().UTC()
	c := contmod.Contact{
		ID:        "ct-1",
		TenantID:  tenantID,
		CompanyID: fields.CompanyID,
		FirstName: fields.FirstName,
		LastName:  fields.LastName,
		Email:     fields.Email,
		Phone:     fields.Phone,
		JobTitle:  fields.JobTitle,
		CreatedAt: now,
		UpdatedAt: now,
	}
	s.items[tenantID+":ct-1"] = c
	return c, nil
}

func (s *stubPort) UpdateContact(_ context.Context, tenantID, contactID string, fields contmod.ContactFields) (contmod.Contact, error) {
	key := tenantID + ":" + contactID
	c, ok := s.items[key]
	if !ok {
		return contmod.Contact{}, contmod.ErrNotFound
	}
	c.CompanyID = fields.CompanyID
	c.FirstName = fields.FirstName
	c.LastName = fields.LastName
	c.Email = fields.Email
	c.Phone = fields.Phone
	c.JobTitle = fields.JobTitle
	s.items[key] = c
	return c, nil
}

func (s *stubPort) DeleteContact(_ context.Context, tenantID, contactID string) error {
	key := tenantID + ":" + contactID
	if _, ok := s.items[key]; !ok {
		return contmod.ErrNotFound
	}
	delete(s.items, key)
	return nil
}

func TestContactsModuleCQRSValidationAndRoles(t *testing.T) {
	ctx := context.Background()
	port := newStubPort()
	commands := contmod.NewCommands(port)
	queries := contmod.NewQueries(port)

	if _, err := commands.CreateContact(ctx, "t-1", "MEMBER", contmod.ContactFields{FirstName: "Ada", LastName: "Lovelace"}); !errors.Is(err, contmod.ErrForbidden) {
		t.Fatalf("member create err = %v, want ErrForbidden", err)
	}

	if _, err := commands.CreateContact(ctx, "t-1", "MANAGER", contmod.ContactFields{
		FirstName: "Ada",
		LastName:  "Lovelace",
		CompanyID: "bad-uuid",
		Email:     "not-an-email",
	}); !errors.Is(err, contmod.ErrValidation) {
		t.Fatalf("validation err = %v, want ErrValidation", err)
	}

	companyID := "11111111-1111-4111-8111-111111111111"
	created, err := commands.CreateContact(ctx, "t-1", "MANAGER", contmod.ContactFields{
		CompanyID: companyID,
		FirstName: "  Ada  ",
		LastName:  " Lovelace ",
		Email:     "Ada@Example.COM",
		JobTitle:  "CTO",
	})
	if err != nil || created.FirstName != "Ada" || created.Email != "ada@example.com" {
		t.Fatalf("unexpected created contact: %+v err=%v", created, err)
	}

	got, err := queries.GetContact(ctx, "t-1", created.ID, "MEMBER")
	if err != nil || got.ID != created.ID {
		t.Fatalf("member get err = %v", err)
	}

	if _, err := queries.ListContacts(ctx, "t-1", "MEMBER", contmod.ListFilter{SortBy: "bad"}); !errors.Is(err, contmod.ErrValidation) {
		t.Fatalf("invalid sortBy err = %v, want ErrValidation", err)
	}

	if err := commands.DeleteContact(ctx, "t-1", created.ID, "ADMIN"); err != nil {
		t.Fatalf("admin delete err = %v", err)
	}
}

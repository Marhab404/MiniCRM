package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Marhab404/MiniCRM/backend/internal/app"
	"github.com/Marhab404/MiniCRM/backend/internal/core"
	contmod "github.com/Marhab404/MiniCRM/backend/internal/modules/contacts"
	"github.com/Marhab404/MiniCRM/backend/internal/plugs/contacts"
	"github.com/jackc/pgx/v5"
)

type stubContactStore struct {
	companies  map[string]string
	items      map[string]contmod.Contact
	standalone []core.ActivityEvent
	seq        int
}

func newStubContactStore() *stubContactStore {
	return &stubContactStore{
		companies: map[string]string{
			"22222222-2222-4222-8222-222222222222:11111111-1111-4111-8111-111111111111": "Acme Corp",
		},
		items: make(map[string]contmod.Contact),
	}
}

func (s *stubContactStore) RecordInTx(_ context.Context, _ pgx.Tx, _ core.ActivityEvent) error {
	return nil
}

func (s *stubContactStore) RecordStandalone(_ context.Context, ev core.ActivityEvent) error {
	s.standalone = append(s.standalone, ev)
	return nil
}

func (s *stubContactStore) ListContacts(_ context.Context, tenantID string, _ contmod.ListFilter) (contmod.ListResult, error) {
	out := make([]contmod.Contact, 0)
	for _, c := range s.items {
		if c.TenantID == tenantID {
			out = append(out, c)
		}
	}
	return contmod.ListResult{Contacts: out, Total: int64(len(out))}, nil
}

func (s *stubContactStore) GetContact(_ context.Context, tenantID, contactID string) (contmod.Contact, error) {
	c, ok := s.items[tenantID+":"+contactID]
	if !ok {
		return contmod.Contact{}, contmod.ErrNotFound
	}
	return c, nil
}

func (s *stubContactStore) CreateContact(_ context.Context, tenantID string, fields contmod.ContactFields) (contmod.Contact, error) {
	var companyName string
	if fields.CompanyID != "" {
		name, ok := s.companies[tenantID+":"+fields.CompanyID]
		if !ok {
			return contmod.Contact{}, contmod.ErrInvalidCompany
		}
		companyName = name
	}
	s.seq++
	id := fmt.Sprintf("44444444-4444-4444-8444-4444444444%02d", s.seq)
	now := time.Now().UTC()
	c := contmod.Contact{
		ID:          id,
		TenantID:    tenantID,
		CompanyID:   fields.CompanyID,
		CompanyName: companyName,
		FirstName:   fields.FirstName,
		LastName:    fields.LastName,
		Email:       fields.Email,
		Phone:       fields.Phone,
		JobTitle:    fields.JobTitle,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	s.items[tenantID+":"+id] = c
	return c, nil
}

func (s *stubContactStore) UpdateContact(_ context.Context, tenantID, contactID string, fields contmod.ContactFields) (contmod.Contact, error) {
	c, ok := s.items[tenantID+":"+contactID]
	if !ok {
		return contmod.Contact{}, contmod.ErrNotFound
	}
	if fields.CompanyID != "" {
		name, exists := s.companies[tenantID+":"+fields.CompanyID]
		if !exists {
			return contmod.Contact{}, contmod.ErrInvalidCompany
		}
		c.CompanyName = name
	} else {
		c.CompanyName = ""
	}
	c.CompanyID = fields.CompanyID
	c.FirstName = fields.FirstName
	c.LastName = fields.LastName
	c.Email = fields.Email
	c.Phone = fields.Phone
	c.JobTitle = fields.JobTitle
	s.items[tenantID+":"+contactID] = c
	return c, nil
}

func (s *stubContactStore) DeleteContact(_ context.Context, tenantID, contactID string) error {
	if _, ok := s.items[tenantID+":"+contactID]; !ok {
		return contmod.ErrNotFound
	}
	delete(s.items, tenantID+":"+contactID)
	return nil
}

func testContactServer(store *stubContactStore) http.Handler {
	cfg := core.Config{
		Port:           "8080",
		Environment:    "test",
		AllowedOrigins: []string{"http://localhost:3000"},
		LogLevel:       slog.LevelError,
		RequestTimeout: 5 * time.Second,
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	mux := http.NewServeMux()

	requireAuth := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			uid := r.Header.Get("X-Test-User")
			if uid == "" {
				_ = core.WriteProblem(w, core.ProblemDetail{Status: http.StatusUnauthorized, Detail: "Unauthorized"})
				return
			}
			next(w, r.WithContext(core.WithPrincipal(r.Context(), core.Principal{UserID: uid, SessionID: "s-1"})))
		}
	}
	requireTenant := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			role := r.Header.Get("X-Test-Role")
			if role == "" {
				role = "ADMIN"
			}
			tid := r.Header.Get("X-Tenant-ID")
			if tid == "" {
				tid = "22222222-2222-4222-8222-222222222222"
			}
			next(w, r.WithContext(core.WithTenantContext(r.Context(), core.TenantContext{TenantID: tid, Role: role})))
		}
	}

	contacts.RegisterWithPorts(mux, logger, store, store, requireAuth, requireTenant, store)
	return app.Chain(mux, cfg, logger)
}

func TestContactsHTTPRBACCompanyScopeAndValidation(t *testing.T) {
	store := newStubContactStore()
	handler := testContactServer(store)

	do := func(method, path, role, tid string, body any) *httptest.ResponseRecorder {
		var r io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			r = bytes.NewReader(b)
		}
		req := httptest.NewRequest(method, path, r)
		req.Header.Set("X-Test-User", "33333333-3333-4333-8333-333333333333")
		req.Header.Set("X-Test-Role", role)
		if tid != "" {
			req.Header.Set("X-Tenant-ID", tid)
		}
		req.Header.Set("Origin", "http://localhost:3000")
		req.Header.Set("X-CSRF-Protection", "1")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	// MEMBER cannot create -> 403 + DENIED recorded.
	denyRec := do(http.MethodPost, "/api/v1/workspaces/current/contacts", "MEMBER", "", map[string]string{
		"firstName": "Ada",
		"lastName":  "Lovelace",
	})
	if denyRec.Code != http.StatusForbidden {
		t.Fatalf("member create status = %d, want 403", denyRec.Code)
	}
	if len(store.standalone) != 1 || store.standalone[0].Status != core.AuditStatusDenied {
		t.Fatalf("expected 1 DENIED event, got %+v", store.standalone)
	}

	// Cross-tenant/unknown companyId returns 422 + FAILURE INVALID_COMPANY recorded.
	badCompRec := do(http.MethodPost, "/api/v1/workspaces/current/contacts", "MANAGER", "", map[string]string{
		"firstName": "Ada",
		"lastName":  "Lovelace",
		"companyId": "99999999-9999-4999-8999-999999999999",
	})
	if badCompRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid company status = %d, want 422", badCompRec.Code)
	}

	// Valid creation with same-tenant companyId -> 201 with companyName populated.
	createRec := do(http.MethodPost, "/api/v1/workspaces/current/contacts", "MANAGER", "", map[string]string{
		"companyId": "11111111-1111-4111-8111-111111111111",
		"firstName": "Ada",
		"lastName":  "Lovelace",
		"email":     "ada@acme.example.com",
		"jobTitle":  "CTO",
	})
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", createRec.Code, createRec.Body.String())
	}
	var created contmod.Contact
	_ = json.NewDecoder(createRec.Body).Decode(&created)
	if created.CompanyName != "Acme Corp" {
		t.Fatalf("companyName = %q, want Acme Corp", created.CompanyName)
	}

	// MEMBER can read -> 200; other tenant cannot read -> 404.
	if getRec := do(http.MethodGet, "/api/v1/workspaces/current/contacts/"+created.ID, "MEMBER", "", nil); getRec.Code != http.StatusOK {
		t.Fatalf("member get status = %d, want 200", getRec.Code)
	}
	if crossRec := do(http.MethodGet, "/api/v1/workspaces/current/contacts/"+created.ID, "ADMIN", "99999999-9999-4999-8999-999999999999", nil); crossRec.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant get status = %d, want 404", crossRec.Code)
	}

	if delRec := do(http.MethodDelete, "/api/v1/workspaces/current/contacts/"+created.ID, "ADMIN", "", nil); delRec.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want 204", delRec.Code)
	}
}

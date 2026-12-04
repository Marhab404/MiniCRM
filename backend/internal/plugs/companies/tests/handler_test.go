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
	compmod "github.com/Marhab404/MiniCRM/backend/internal/modules/companies"
	"github.com/Marhab404/MiniCRM/backend/internal/plugs/companies"
	"github.com/jackc/pgx/v5"
)

type stubCompanyStore struct {
	items      map[string]compmod.Company
	standalone []core.ActivityEvent
	seq        int
}

func newStubCompanyStore() *stubCompanyStore {
	return &stubCompanyStore{items: make(map[string]compmod.Company)}
}

func (s *stubCompanyStore) RecordInTx(_ context.Context, _ pgx.Tx, _ core.ActivityEvent) error {
	return nil
}

func (s *stubCompanyStore) RecordStandalone(_ context.Context, ev core.ActivityEvent) error {
	s.standalone = append(s.standalone, ev)
	return nil
}

func (s *stubCompanyStore) ListCompanies(_ context.Context, tenantID string, _ compmod.ListFilter) (compmod.ListResult, error) {
	out := make([]compmod.Company, 0)
	for _, c := range s.items {
		if c.TenantID == tenantID {
			out = append(out, c)
		}
	}
	return compmod.ListResult{Companies: out, Total: int64(len(out))}, nil
}

func (s *stubCompanyStore) GetCompany(_ context.Context, tenantID, companyID string) (compmod.Company, error) {
	c, ok := s.items[tenantID+":"+companyID]
	if !ok {
		return compmod.Company{}, compmod.ErrNotFound
	}
	return c, nil
}

func (s *stubCompanyStore) CreateCompany(_ context.Context, tenantID string, fields compmod.CompanyFields) (compmod.Company, error) {
	s.seq++
	id := fmt.Sprintf("11111111-1111-4111-8111-1111111111%02d", s.seq)
	now := time.Now().UTC()
	c := compmod.Company{
		ID:        id,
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
	s.items[tenantID+":"+id] = c
	return c, nil
}

func (s *stubCompanyStore) UpdateCompany(_ context.Context, tenantID, companyID string, fields compmod.CompanyFields) (compmod.Company, error) {
	c, ok := s.items[tenantID+":"+companyID]
	if !ok {
		return compmod.Company{}, compmod.ErrNotFound
	}
	c.Name = fields.Name
	c.Industry = fields.Industry
	c.Website = fields.Website
	c.Email = fields.Email
	c.Phone = fields.Phone
	c.Address = fields.Address
	s.items[tenantID+":"+companyID] = c
	return c, nil
}

func (s *stubCompanyStore) DeleteCompany(_ context.Context, tenantID, companyID string) error {
	if _, ok := s.items[tenantID+":"+companyID]; !ok {
		return compmod.ErrNotFound
	}
	delete(s.items, tenantID+":"+companyID)
	return nil
}

func testCompanyServer(store *stubCompanyStore) http.Handler {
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

	companies.RegisterWithPorts(mux, logger, store, store, requireAuth, requireTenant, store)
	return app.Chain(mux, cfg, logger)
}

func TestCompaniesHTTPRBACAndValidation(t *testing.T) {
	store := newStubCompanyStore()
	handler := testCompanyServer(store)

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

	// MEMBER cannot create (403 + DENIED recorded).
	denyRec := do(http.MethodPost, "/api/v1/workspaces/current/companies", "MEMBER", "", map[string]string{"name": "Acme"})
	if denyRec.Code != http.StatusForbidden {
		t.Fatalf("member create status = %d, want 403", denyRec.Code)
	}
	if len(store.standalone) != 1 || store.standalone[0].Status != core.AuditStatusDenied {
		t.Fatalf("expected 1 DENIED audit event, got %+v", store.standalone)
	}

	// Invalid payload returns 422 + FAILURE recorded.
	badRec := do(http.MethodPost, "/api/v1/workspaces/current/companies", "MANAGER", "", map[string]string{"name": ""})
	if badRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid create status = %d, want 422", badRec.Code)
	}

	// MANAGER creates -> 201; MEMBER can list/read -> 200; Tenant 2 cannot read Tenant 1 company -> 404.
	createRec := do(http.MethodPost, "/api/v1/workspaces/current/companies", "MANAGER", "", map[string]string{
		"name":     "Acme Corp",
		"industry": "Software",
		"website":  "https://acme.example.com",
	})
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", createRec.Code, createRec.Body.String())
	}
	var created compmod.Company
	_ = json.NewDecoder(createRec.Body).Decode(&created)

	getRec := do(http.MethodGet, "/api/v1/workspaces/current/companies/"+created.ID, "MEMBER", "", nil)
	if getRec.Code != http.StatusOK {
		t.Fatalf("member get status = %d, want 200", getRec.Code)
	}

	crossRec := do(http.MethodGet, "/api/v1/workspaces/current/companies/"+created.ID, "ADMIN", "99999999-9999-4999-8999-999999999999", nil)
	if crossRec.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant get status = %d, want 404", crossRec.Code)
	}

	delRec := do(http.MethodDelete, "/api/v1/workspaces/current/companies/"+created.ID, "ADMIN", "", nil)
	if delRec.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want 204", delRec.Code)
	}
}

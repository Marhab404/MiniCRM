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
	dealmod "github.com/Marhab404/MiniCRM/backend/internal/modules/deals"
	"github.com/Marhab404/MiniCRM/backend/internal/plugs/deals"
	"github.com/jackc/pgx/v5"
)

type stubDealStore struct {
	companies  map[string]string
	contacts   map[string]string
	members    map[string]string
	items      map[string]dealmod.Deal
	history    map[string][]dealmod.DealStatusHistory
	standalone []core.ActivityEvent
	seq        int
}

func newStubDealStore() *stubDealStore {
	tenantID := "22222222-2222-4222-8222-222222222222"
	return &stubDealStore{
		companies: map[string]string{
			tenantID + ":11111111-1111-4111-8111-111111111111": "Acme Corp",
		},
		contacts: map[string]string{
			tenantID + ":33333333-3333-4333-8333-333333333333": "Ada Lovelace",
		},
		members: map[string]string{
			tenantID + ":99999999-9999-4999-8999-999999999999": "Jordan Owner",
		},
		items:   make(map[string]dealmod.Deal),
		history: make(map[string][]dealmod.DealStatusHistory),
	}
}

func (s *stubDealStore) RecordInTx(_ context.Context, _ pgx.Tx, _ core.ActivityEvent) error {
	return nil
}

func (s *stubDealStore) RecordStandalone(_ context.Context, ev core.ActivityEvent) error {
	s.standalone = append(s.standalone, ev)
	return nil
}

func (s *stubDealStore) ListDeals(_ context.Context, tenantID string, _ dealmod.ListFilter) (dealmod.ListResult, error) {
	out := make([]dealmod.Deal, 0)
	for _, d := range s.items {
		if d.TenantID == tenantID {
			out = append(out, d)
		}
	}
	return dealmod.ListResult{Deals: out, Total: int64(len(out))}, nil
}

func (s *stubDealStore) GetDeal(_ context.Context, tenantID, dealID string) (dealmod.DealDetail, error) {
	d, ok := s.items[tenantID+":"+dealID]
	if !ok {
		return dealmod.DealDetail{}, dealmod.ErrNotFound
	}
	return dealmod.DealDetail{
		Deal:    d,
		History: s.history[tenantID+":"+dealID],
	}, nil
}

func (s *stubDealStore) GetPipelineKPIs(_ context.Context, tenantID string) (dealmod.PipelineKPIs, error) {
	var subset []dealmod.Deal
	for _, d := range s.items {
		if d.TenantID == tenantID {
			subset = append(subset, d)
		}
	}
	return dealmod.CalculatePipelineKPIs(subset), nil
}

func (s *stubDealStore) CreateDeal(_ context.Context, tenantID string, fields dealmod.DealFields) (dealmod.Deal, error) {
	companyName := ""
	if fields.CompanyID != "" {
		name, ok := s.companies[tenantID+":"+fields.CompanyID]
		if !ok {
			return dealmod.Deal{}, dealmod.ErrInvalidCompany
		}
		companyName = name
	}
	contactName := ""
	if fields.ContactID != "" {
		name, ok := s.contacts[tenantID+":"+fields.ContactID]
		if !ok {
			return dealmod.Deal{}, dealmod.ErrInvalidContact
		}
		contactName = name
	}
	assigneeName := ""
	if fields.AssignedToUserID != "" {
		name, ok := s.members[tenantID+":"+fields.AssignedToUserID]
		if !ok {
			return dealmod.Deal{}, dealmod.ErrInvalidAssignee
		}
		assigneeName = name
	}

	s.seq++
	id := fmt.Sprintf("44444444-4444-4444-8444-4444444444%02d", s.seq)
	now := time.Now().UTC()
	var closedAt *time.Time
	if dealmod.IsClosedStage(fields.Stage) {
		closedAt = &now
	}
	d := dealmod.Deal{
		ID:                id,
		TenantID:          tenantID,
		Title:             fields.Title,
		Stage:             fields.Stage,
		AmountCents:       fields.AmountCents,
		ExpectedCloseDate: fields.ExpectedCloseDate,
		ClosedAt:          closedAt,
		AssignedToUserID:  fields.AssignedToUserID,
		AssignedToName:    assigneeName,
		CompanyID:         fields.CompanyID,
		CompanyName:       companyName,
		ContactID:         fields.ContactID,
		ContactName:       contactName,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	s.items[tenantID+":"+id] = d
	s.history[tenantID+":"+id] = []dealmod.DealStatusHistory{{
		ID:        "55555555-5555-4555-8555-555555555501",
		DealID:    id,
		ToStage:   d.Stage,
		ChangedAt: now,
	}}
	return d, nil
}

func (s *stubDealStore) UpdateDeal(_ context.Context, tenantID, dealID string, fields dealmod.DealFields) (dealmod.Deal, error) {
	key := tenantID + ":" + dealID
	d, ok := s.items[key]
	if !ok {
		return dealmod.Deal{}, dealmod.ErrNotFound
	}
	if d.Stage != fields.Stage && dealmod.IsClosedStage(d.Stage) {
		return dealmod.Deal{}, dealmod.ErrDealClosed
	}
	d.Title = fields.Title
	d.Stage = fields.Stage
	d.AmountCents = fields.AmountCents
	d.UpdatedAt = time.Now().UTC()
	s.items[key] = d
	return d, nil
}

func (s *stubDealStore) TransitionDealStage(_ context.Context, tenantID, dealID, targetStage string) (dealmod.Deal, error) {
	key := tenantID + ":" + dealID
	d, ok := s.items[key]
	if !ok {
		return dealmod.Deal{}, dealmod.ErrNotFound
	}
	if err := dealmod.ValidateStageTransition(d.Stage, targetStage, d.AmountCents); err != nil {
		return dealmod.Deal{}, err
	}
	prev := d.Stage
	d.Stage = targetStage
	now := time.Now().UTC()
	if dealmod.IsClosedStage(targetStage) {
		d.ClosedAt = &now
	}
	d.UpdatedAt = now
	s.items[key] = d
	s.history[key] = append(s.history[key], dealmod.DealStatusHistory{
		ID:        fmt.Sprintf("55555555-5555-4555-8555-5555555555%02d", len(s.history[key])+1),
		DealID:    dealID,
		FromStage: prev,
		ToStage:   targetStage,
		ChangedAt: now,
	})
	return d, nil
}

func (s *stubDealStore) DeleteDeal(_ context.Context, tenantID, dealID string) error {
	if _, ok := s.items[tenantID+":"+dealID]; !ok {
		return dealmod.ErrNotFound
	}
	delete(s.items, tenantID+":"+dealID)
	delete(s.history, tenantID+":"+dealID)
	return nil
}

func TestDealsHandlerWorkflowAndSecurity(t *testing.T) {
	store := newStubDealStore()
	cfg := core.Config{
		Environment:    "development",
		AllowedOrigins: []string{"http://localhost:3000"},
	}

	mux := http.NewServeMux()
	roleHolder := "MANAGER"
	tenantID := "22222222-2222-4222-8222-222222222222"
	userID := "99999999-9999-4999-8999-999999999999"

	requireAuth := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			ctx := core.WithPrincipal(r.Context(), core.Principal{UserID: userID})
			next(w, r.WithContext(ctx))
		}
	}
	requireTenant := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			ctx := core.WithTenantContext(r.Context(), core.TenantContext{
				TenantID: tenantID,
				Role:     roleHolder,
			})
			next(w, r.WithContext(ctx))
		}
	}

	deals.RegisterWithPorts(mux, slog.New(slog.NewTextHandler(io.Discard, nil)), store, store, requireAuth, requireTenant, store)
	handler := app.Chain(mux, cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))

	doReq := func(method, path string, payload any) *httptest.ResponseRecorder {
		var body []byte
		if payload != nil {
			body, _ = json.Marshal(payload)
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://localhost:3000")
		req.Header.Set("X-CSRF-Protection", "1")
		req.Header.Set("X-Tenant-ID", tenantID)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		return rr
	}

	// Cross-tenant company fails with 422.
	rrBadCompany := doReq(http.MethodPost, "/api/v1/workspaces/current/deals", map[string]any{
		"title":       "Cross Tenant Deal",
		"amountCents": 10000,
		"companyId":   "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
	})
	if rrBadCompany.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for foreign companyId, got %d", rrBadCompany.Code)
	}

	// MANAGER creates valid deal.
	rrCreate := doReq(http.MethodPost, "/api/v1/workspaces/current/deals", map[string]any{
		"title":            "Cloud Migration",
		"stage":            "NEW",
		"amountCents":      750000,
		"assignedToUserId": userID,
		"companyId":        "11111111-1111-4111-8111-111111111111",
		"contactId":        "33333333-3333-4333-8333-333333333333",
	})
	if rrCreate.Code != http.StatusCreated {
		t.Fatalf("expected 201 create deal, got %d: %s", rrCreate.Code, rrCreate.Body.String())
	}
	var created dealmod.Deal
	_ = json.Unmarshal(rrCreate.Body.Bytes(), &created)

	// Transition NEW -> WON succeeds and locks stage.
	rrStage := doReq(http.MethodPatch, "/api/v1/workspaces/current/deals/"+created.ID+"/stage", map[string]string{
		"stage": "WON",
	})
	if rrStage.Code != http.StatusOK {
		t.Fatalf("expected 200 stage transition, got %d", rrStage.Code)
	}

	// Trying to reopen a closed WON deal returns 409 Conflict.
	rrReopen := doReq(http.MethodPatch, "/api/v1/workspaces/current/deals/"+created.ID+"/stage", map[string]string{
		"stage": "CONTACTED",
	})
	if rrReopen.Code != http.StatusConflict {
		t.Fatalf("expected 409 conflict reopening closed deal, got %d", rrReopen.Code)
	}

	// Summary endpoint returns accurate KPIs.
	rrSummary := doReq(http.MethodGet, "/api/v1/workspaces/current/deals/summary", nil)
	if rrSummary.Code != http.StatusOK {
		t.Fatalf("expected 200 summary, got %d", rrSummary.Code)
	}
	var kpis dealmod.PipelineKPIs
	_ = json.Unmarshal(rrSummary.Body.Bytes(), &kpis)
	if kpis.TotalDeals != 1 || kpis.WonDeals != 1 || kpis.WonValueCents != 750000 || kpis.ConversionRate != 100 {
		t.Fatalf("unexpected KPIs: %+v", kpis)
	}

	// MEMBER can read deal detail & summary, cannot transition stage or delete.
	roleHolder = "MEMBER"
	rrDetail := doReq(http.MethodGet, "/api/v1/workspaces/current/deals/"+created.ID, nil)
	if rrDetail.Code != http.StatusOK {
		t.Fatalf("expected 200 for MEMBER detail read, got %d", rrDetail.Code)
	}
	rrDeny := doReq(http.MethodDelete, "/api/v1/workspaces/current/deals/"+created.ID, nil)
	if rrDeny.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for MEMBER delete, got %d", rrDeny.Code)
	}
}

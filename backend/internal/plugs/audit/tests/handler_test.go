package tests

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Marhab404/MiniCRM/backend/internal/app"
	"github.com/Marhab404/MiniCRM/backend/internal/core"
	auditmod "github.com/Marhab404/MiniCRM/backend/internal/modules/audit"
	"github.com/Marhab404/MiniCRM/backend/internal/plugs/audit"
	"github.com/jackc/pgx/v5"
)

type stubAuditStore struct {
	events   []auditmod.Event
	recorded []core.ActivityEvent
}

func (s *stubAuditStore) RecordInTx(_ context.Context, _ pgx.Tx, event core.ActivityEvent) error {
	s.recorded = append(s.recorded, event)
	return nil
}

func (s *stubAuditStore) RecordStandalone(_ context.Context, event core.ActivityEvent) error {
	s.recorded = append(s.recorded, event)
	return nil
}

func (s *stubAuditStore) ListTenantEvents(_ context.Context, tenantID string, filter auditmod.ListFilter) (auditmod.ListResult, error) {
	filtered := make([]auditmod.Event, 0)
	for _, ev := range s.events {
		if ev.TenantID == nil || *ev.TenantID != tenantID {
			continue
		}
		if filter.Status != "" && ev.Status != filter.Status {
			continue
		}
		if filter.ResourceType != "" && ev.ResourceType != filter.ResourceType {
			continue
		}
		filtered = append(filtered, ev)
	}
	return auditmod.ListResult{
		Events: filtered,
		Total:  int64(len(filtered)),
	}, nil
}

func TestAuditHTTPFilteringAndRBAC(t *testing.T) {
	t1 := "11111111-1111-4111-8111-111111111111"
	t2 := "22222222-2222-4222-8222-222222222222"
	uAdmin := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	uMember := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"

	store := &stubAuditStore{
		events: []auditmod.Event{
			{EventID: "e-1", TenantID: &t1, ResourceType: "workspace", Action: "workspace.create", Status: auditmod.StatusSuccess, DurationMS: 3, EventTime: time.Now().UTC()},
			{EventID: "e-2", TenantID: nil, ResourceType: "auth", Action: "auth.login", Status: auditmod.StatusFailure, DurationMS: 1, EventTime: time.Now().UTC()},
			{EventID: "e-3", TenantID: &t2, ResourceType: "workspace", Action: "workspace.update", Status: auditmod.StatusSuccess, DurationMS: 2, EventTime: time.Now().UTC()},
		},
	}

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
			next(w, r.WithContext(core.WithTenantContext(r.Context(), core.TenantContext{TenantID: t1, Role: role})))
		}
	}

	audit.RegisterWithPort(mux, logger, store, store, requireAuth, requireTenant)
	handler := app.Chain(mux, cfg, logger)

	// ADMIN lists strictly t1 events (e-2 global auth and e-3 other tenant excluded).
	req := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/current/audit?status=SUCCESS", nil)
	req.Header.Set("X-Test-User", uAdmin)
	req.Header.Set("X-Test-Role", "ADMIN")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin audit status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var res auditmod.ListResult
	_ = json.NewDecoder(rec.Body).Decode(&res)
	if res.Total != 1 || len(res.Events) != 1 || res.Events[0].EventID != "e-1" {
		t.Fatalf("unexpected admin result: %+v", res)
	}

	// MEMBER is denied (403) and denial is recorded.
	memReq := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/current/audit", nil)
	memReq.Header.Set("X-Test-User", uMember)
	memReq.Header.Set("X-Test-Role", "MEMBER")
	memRec := httptest.NewRecorder()
	handler.ServeHTTP(memRec, memReq)
	if memRec.Code != http.StatusForbidden {
		t.Fatalf("member audit status = %d, want 403", memRec.Code)
	}
	if len(store.recorded) != 1 || store.recorded[0].Status != core.AuditStatusDenied {
		t.Fatalf("expected 1 DENIED audit event, got %+v", store.recorded)
	}

	// Invalid page query parameter returns 422.
	badReq := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/current/audit?page=abc", nil)
	badReq.Header.Set("X-Test-User", uAdmin)
	badReq.Header.Set("X-Test-Role", "ADMIN")
	badRec := httptest.NewRecorder()
	handler.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid page status = %d, want 422", badRec.Code)
	}
}

package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
	"github.com/jackc/pgx/v5"
)

type spyAuditRecorder struct {
	standalone []core.ActivityEvent
}

func (s *spyAuditRecorder) RecordInTx(_ context.Context, _ pgx.Tx, _ core.ActivityEvent) error {
	return nil
}

func (s *spyAuditRecorder) RecordStandalone(_ context.Context, event core.ActivityEvent) error {
	s.standalone = append(s.standalone, event)
	return nil
}

func TestNormalizeAndMarshalActivityEvent(t *testing.T) {
	badTenant := "not-a-uuid"
	userUUID := "11111111-1111-4111-8111-111111111111"
	normalized := core.NormalizeActivityEvent(core.ActivityEvent{
		TenantID:     &badTenant,
		UserID:       &userUUID,
		RoleID:       core.OptString(" ADMIN "),
		ResourceType: " membership ",
		Action:       " membership.add ",
		Status:       core.AuditStatusSuccess,
		DurationMS:   -5,
	})

	if len(normalized.EventID) != 36 {
		t.Fatalf("expected generated UUID EventID, got %q", normalized.EventID)
	}
	if normalized.TenantID != nil {
		t.Fatalf("expected invalid UUID TenantID sanitized to nil, got %v", *normalized.TenantID)
	}
	if normalized.UserID == nil || *normalized.UserID != userUUID {
		t.Fatalf("expected preserved UserID, got %v", normalized.UserID)
	}
	if normalized.DurationMS != 0 {
		t.Fatalf("expected negative DurationMS floored to 0, got %d", normalized.DurationMS)
	}
	if got := core.PartitionKey(normalized); got != userUUID {
		t.Fatalf("PartitionKey = %q, want %q", got, userUUID)
	}

	raw, err := core.MarshalOutboxPayload(normalized)
	if err != nil {
		t.Fatalf("MarshalOutboxPayload error: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("json unmarshal error: %v", err)
	}
	for _, key := range []string{"event_id", "tenant_id", "user_id", "role_id", "resource_id", "resource_type", "action", "status", "error_code", "duration_ms", "event_time"} {
		if _, ok := decoded[key]; !ok {
			t.Fatalf("missing required contract field %q in payload: %s", key, string(raw))
		}
	}
	if strings.Contains(string(raw), "password") {
		t.Fatal("unexpected sensitive key in serialized payload")
	}
}

func TestRequirePermissionWithAuditRecordsDeniedEvent(t *testing.T) {
	spy := &spyAuditRecorder{}
	protected := core.RequirePermissionWithAudit(core.PermAuditRead, spy, "audit", "audit.list")(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/current/audit", nil)
	ctx := core.WithRequestStart(req.Context(), time.Now().Add(-5*time.Millisecond))
	ctx = core.WithPrincipal(ctx, core.Principal{UserID: "22222222-2222-4222-8222-222222222222", SessionID: "s-1"})
	ctx = core.WithTenantContext(ctx, core.TenantContext{TenantID: "33333333-3333-4333-8333-333333333333", Role: string(core.RoleMember)})
	req = req.WithContext(ctx)

	rec := httptest.NewRecorder()
	protected(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
	if len(spy.standalone) != 1 {
		t.Fatalf("recorded %d denied events, want 1", len(spy.standalone))
	}
	ev := spy.standalone[0]
	if ev.Status != core.AuditStatusDenied || ev.ErrorCode == nil || *ev.ErrorCode != "FORBIDDEN" {
		t.Fatalf("unexpected denied event: %+v", ev)
	}
	if ev.Action != "audit.list" || ev.ResourceType != "audit" {
		t.Fatalf("unexpected action/resourceType: %+v", ev)
	}
}

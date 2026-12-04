package tests

import (
	"context"
	"errors"
	"testing"
	"time"

	auditmod "github.com/Marhab404/MiniCRM/backend/internal/modules/audit"
)

type stubAuditReadPort struct {
	lastTenant string
	lastFilter auditmod.ListFilter
	result     auditmod.ListResult
}

func (s *stubAuditReadPort) ListTenantEvents(_ context.Context, tenantID string, filter auditmod.ListFilter) (auditmod.ListResult, error) {
	s.lastTenant = tenantID
	s.lastFilter = filter
	return s.result, nil
}

func TestAuditQueriesAuthorizationAndFiltering(t *testing.T) {
	ctx := context.Background()
	tenantID := "t-1"
	stub := &stubAuditReadPort{
		result: auditmod.ListResult{
			Events: []auditmod.Event{
				{
					EventID:      "e-1",
					TenantID:     &tenantID,
					ResourceType: "membership",
					Action:       "membership.add",
					Status:       auditmod.StatusSuccess,
					DurationMS:   4,
					EventTime:    time.Now().UTC(),
				},
			},
			Total: 1,
		},
	}
	queries := auditmod.NewQueries(stub)

	t.Run("member role is rejected", func(t *testing.T) {
		_, err := queries.ListEvents(ctx, tenantID, "MEMBER", auditmod.ListFilter{})
		if !errors.Is(err, auditmod.ErrForbidden) {
			t.Fatalf("err = %v, want ErrForbidden", err)
		}
	})

	t.Run("invalid filter values fail validation", func(t *testing.T) {
		_, err := queries.ListEvents(ctx, tenantID, "ADMIN", auditmod.ListFilter{
			Status:   "UNKNOWN",
			Page:     -1,
			PageSize: 200,
		})
		if !errors.Is(err, auditmod.ErrValidation) {
			t.Fatalf("err = %v, want ErrValidation", err)
		}
	})

	t.Run("manager retrieves normalized defaults and filters", func(t *testing.T) {
		res, err := queries.ListEvents(ctx, tenantID, "MANAGER", auditmod.ListFilter{
			Status:       " success ",
			ResourceType: " Membership ",
			Action:       " Membership.Add ",
		})
		if err != nil {
			t.Fatalf("ListEvents error: %v", err)
		}
		if res.Page != auditmod.DefaultPage || res.PageSize != auditmod.DefaultPageSize || len(res.Events) != 1 {
			t.Fatalf("unexpected result: %+v", res)
		}
		if stub.lastFilter.Status != auditmod.StatusSuccess || stub.lastFilter.ResourceType != "membership" || stub.lastFilter.Action != "membership.add" {
			t.Fatalf("unexpected normalized filter: %+v", stub.lastFilter)
		}
	})
}

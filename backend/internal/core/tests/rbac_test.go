package tests

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
)

func TestRBACPermissionsMatrix(t *testing.T) {
	allPerms := []core.Permission{
		core.PermWorkspaceRead,
		core.PermWorkspaceUpdate,
		core.PermMembersRead,
		core.PermMembersAdd,
		core.PermMembersUpdateRole,
		core.PermMembersRemove,
		core.PermAuditRead,
		core.PermAnalyticsRead,
		core.PermCompaniesRead,
		core.PermCompaniesCreate,
		core.PermCompaniesUpdate,
		core.PermCompaniesDelete,
		core.PermContactsRead,
		core.PermContactsCreate,
		core.PermContactsUpdate,
		core.PermContactsDelete,
		core.PermDealsRead,
		core.PermDealsCreate,
		core.PermDealsUpdate,
		core.PermDealsDelete,
	}

	cases := []struct {
		role core.Role
		want map[core.Permission]bool
	}{
		{
			role: core.RoleAdmin,
			want: map[core.Permission]bool{
				core.PermWorkspaceRead:     true,
				core.PermWorkspaceUpdate:   true,
				core.PermMembersRead:       true,
				core.PermMembersAdd:        true,
				core.PermMembersUpdateRole: true,
				core.PermMembersRemove:     true,
				core.PermAuditRead:         true,
				core.PermAnalyticsRead:     true,
				core.PermCompaniesRead:     true,
				core.PermCompaniesCreate:   true,
				core.PermCompaniesUpdate:   true,
				core.PermCompaniesDelete:   true,
				core.PermContactsRead:      true,
				core.PermContactsCreate:    true,
				core.PermContactsUpdate:    true,
				core.PermContactsDelete:    true,
				core.PermDealsRead:         true,
				core.PermDealsCreate:       true,
				core.PermDealsUpdate:       true,
				core.PermDealsDelete:       true,
			},
		},
		{
			role: core.RoleManager,
			want: map[core.Permission]bool{
				core.PermWorkspaceRead:     true,
				core.PermWorkspaceUpdate:   false,
				core.PermMembersRead:       true,
				core.PermMembersAdd:        false,
				core.PermMembersUpdateRole: false,
				core.PermMembersRemove:     false,
				core.PermAuditRead:         true,
				core.PermAnalyticsRead:     true,
				core.PermCompaniesRead:     true,
				core.PermCompaniesCreate:   true,
				core.PermCompaniesUpdate:   true,
				core.PermCompaniesDelete:   true,
				core.PermContactsRead:      true,
				core.PermContactsCreate:    true,
				core.PermContactsUpdate:    true,
				core.PermContactsDelete:    true,
				core.PermDealsRead:         true,
				core.PermDealsCreate:       true,
				core.PermDealsUpdate:       true,
				core.PermDealsDelete:       true,
			},
		},
		{
			role: core.RoleMember,
			want: map[core.Permission]bool{
				core.PermWorkspaceRead:     true,
				core.PermWorkspaceUpdate:   false,
				core.PermMembersRead:       false,
				core.PermMembersAdd:        false,
				core.PermMembersUpdateRole: false,
				core.PermMembersRemove:     false,
				core.PermAuditRead:         false,
				core.PermAnalyticsRead:     false,
				core.PermCompaniesRead:     true,
				core.PermCompaniesCreate:   false,
				core.PermCompaniesUpdate:   false,
				core.PermCompaniesDelete:   false,
				core.PermContactsRead:      true,
				core.PermContactsCreate:    false,
				core.PermContactsUpdate:    false,
				core.PermContactsDelete:    false,
				core.PermDealsRead:         true,
				core.PermDealsCreate:       false,
				core.PermDealsUpdate:       false,
				core.PermDealsDelete:       false,
			},
		},
		{
			role: core.Role("OWNER"),
			want: map[core.Permission]bool{},
		},
	}

	for _, tc := range cases {
		for _, perm := range allPerms {
			got := core.HasPermission(tc.role, perm)
			if got != tc.want[perm] {
				t.Fatalf("HasPermission(%q, %q) = %v, want %v", tc.role, perm, got, tc.want[perm])
			}
		}
	}

	if !core.IsValidRole("ADMIN") || !core.IsValidRole("MANAGER") || !core.IsValidRole("MEMBER") {
		t.Fatal("expected ADMIN, MANAGER, and MEMBER to be valid roles")
	}
	if core.IsValidRole("SUPERUSER") {
		t.Fatal("expected SUPERUSER to be invalid role")
	}
}

func TestRequirePermissionMiddleware(t *testing.T) {
	called := false
	protected := core.RequirePermission(core.PermMembersAdd)(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	})

	t.Run("missing tenant context returns 400", func(t *testing.T) {
		called = false
		req := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/current/members", nil)
		rec := httptest.NewRecorder()
		protected(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rec.Code)
		}
		if called {
			t.Fatal("expected handler not to run without tenant context")
		}
	})

	t.Run("manager cannot add members", func(t *testing.T) {
		called = false
		req := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/current/members", nil)
		req = req.WithContext(core.WithTenantContext(req.Context(), core.TenantContext{
			TenantID: "t-1",
			Role:     string(core.RoleManager),
		}))
		rec := httptest.NewRecorder()
		protected(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", rec.Code)
		}
		if called {
			t.Fatal("expected handler not to run for MANAGER on members:add")
		}
	})

	t.Run("admin can add members", func(t *testing.T) {
		called = false
		req := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/current/members", nil)
		req = req.WithContext(core.WithTenantContext(req.Context(), core.TenantContext{
			TenantID: "t-1",
			Role:     string(core.RoleAdmin),
		}))
		rec := httptest.NewRecorder()
		protected(rec, req)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("status = %d, want 204", rec.Code)
		}
		if !called {
			t.Fatal("expected handler to run for ADMIN on members:add")
		}
	})
}

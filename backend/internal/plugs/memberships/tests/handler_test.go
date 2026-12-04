package tests

import (
	"bytes"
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
	memmod "github.com/Marhab404/MiniCRM/backend/internal/modules/memberships"
	"github.com/Marhab404/MiniCRM/backend/internal/plugs/memberships"
)

type stubStore struct {
	users   map[string]memmod.Member
	members map[string]map[string]memmod.Member
}

func newStubStore() *stubStore {
	return &stubStore{
		users: map[string]memmod.Member{
			"alice@example.com": {UserID: "u-1", Name: "Alice", Email: "alice@example.com"},
			"bob@example.com":   {UserID: "u-2", Name: "Bob", Email: "bob@example.com"},
			"carol@example.com": {UserID: "u-3", Name: "Carol", Email: "carol@example.com"},
		},
		members: map[string]map[string]memmod.Member{
			"t-1": {
				"u-1": {UserID: "u-1", Name: "Alice", Email: "alice@example.com", Role: memmod.RoleAdmin, JoinedAt: time.Now().UTC()},
			},
			"t-2": {
				"u-3": {UserID: "u-3", Name: "Carol", Email: "carol@example.com", Role: memmod.RoleAdmin, JoinedAt: time.Now().UTC()},
			},
		},
	}
}

func (s *stubStore) ListMembers(_ context.Context, tenantID string) ([]memmod.Member, error) {
	items := make([]memmod.Member, 0, len(s.members[tenantID]))
	for _, m := range s.members[tenantID] {
		items = append(items, m)
	}
	return items, nil
}

func (s *stubStore) AddMemberByEmail(_ context.Context, tenantID, email string, role memmod.Role) (memmod.Member, error) {
	u, ok := s.users[email]
	if !ok {
		return memmod.Member{}, memmod.ErrUserNotFound
	}
	if s.members[tenantID] == nil {
		s.members[tenantID] = make(map[string]memmod.Member)
	}
	if _, exists := s.members[tenantID][u.UserID]; exists {
		return memmod.Member{}, memmod.ErrAlreadyMember
	}
	m := memmod.Member{UserID: u.UserID, Name: u.Name, Email: u.Email, Role: role, JoinedAt: time.Now().UTC()}
	s.members[tenantID][u.UserID] = m
	return m, nil
}

func (s *stubStore) UpdateMemberRole(_ context.Context, tenantID, targetUserID string, newRole memmod.Role) (memmod.Member, error) {
	m, ok := s.members[tenantID][targetUserID]
	if !ok {
		return memmod.Member{}, memmod.ErrNotFound
	}
	if m.Role == memmod.RoleAdmin && newRole != memmod.RoleAdmin && s.adminCount(tenantID) <= 1 {
		return memmod.Member{}, memmod.ErrLastAdmin
	}
	m.Role = newRole
	s.members[tenantID][targetUserID] = m
	return m, nil
}

func (s *stubStore) RemoveMember(_ context.Context, tenantID, targetUserID string) error {
	m, ok := s.members[tenantID][targetUserID]
	if !ok {
		return memmod.ErrNotFound
	}
	if m.Role == memmod.RoleAdmin && s.adminCount(tenantID) <= 1 {
		return memmod.ErrLastAdmin
	}
	delete(s.members[tenantID], targetUserID)
	return nil
}

func (s *stubStore) adminCount(tenantID string) int {
	count := 0
	for _, m := range s.members[tenantID] {
		if m.Role == memmod.RoleAdmin {
			count++
		}
	}
	return count
}

func testMembershipServer(store *stubStore) http.Handler {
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
			userID := r.Header.Get("X-Test-User")
			if userID == "" {
				_ = core.WriteProblem(w, core.ProblemDetail{Status: http.StatusUnauthorized, Detail: "Unauthorized"})
				return
			}
			ctx := core.WithPrincipal(r.Context(), core.Principal{UserID: userID, SessionID: "s-1"})
			next(w, r.WithContext(ctx))
		}
	}

	requireTenant := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			principal, _ := core.PrincipalFromContext(r.Context())
			tenantID := r.Header.Get("X-Tenant-ID")
			m, ok := store.members[tenantID][principal.UserID]
			if !ok {
				_ = core.WriteProblem(w, core.ProblemDetail{Status: http.StatusForbidden, Detail: "Forbidden"})
				return
			}
			ctx := core.WithTenantContext(r.Context(), core.TenantContext{
				TenantID: tenantID,
				Role:     string(m.Role),
			})
			next(w, r.WithContext(ctx))
		}
	}

	memberships.RegisterWithPorts(mux, logger, store, store, requireAuth, requireTenant, nil)
	return app.Chain(mux, cfg, logger)
}

func doJSONRequest(handler http.Handler, method, path, userID, tenantID string, payload any) *httptest.ResponseRecorder {
	var body io.Reader
	if payload != nil {
		b, _ := json.Marshal(payload)
		body = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, body)
	if userID != "" {
		req.Header.Set("X-Test-User", userID)
	}
	if tenantID != "" {
		req.Header.Set("X-Tenant-ID", tenantID)
	}
	req.Header.Set("Origin", "http://localhost:3000")
	req.Header.Set("X-CSRF-Protection", "1")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestMembershipsHTTPRBACAndSafety(t *testing.T) {
	store := newStubStore()
	handler := testMembershipServer(store)

	// ADMIN adds Bob as MANAGER -> 201
	rec := doJSONRequest(handler, http.MethodPost, "/api/v1/workspaces/current/members", "u-1", "t-1", map[string]string{
		"email": "bob@example.com",
		"role":  "MANAGER",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("add Bob status = %d, body = %s", rec.Code, rec.Body.String())
	}

	// Duplicate add -> 409
	rec = doJSONRequest(handler, http.MethodPost, "/api/v1/workspaces/current/members", "u-1", "t-1", map[string]string{
		"email": "bob@example.com",
		"role":  "MEMBER",
	})
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate add status = %d, want 409", rec.Code)
	}

	// Unknown user -> 404
	rec = doJSONRequest(handler, http.MethodPost, "/api/v1/workspaces/current/members", "u-1", "t-1", map[string]string{
		"email": "missing@example.com",
		"role":  "MEMBER",
	})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing user status = %d, want 404", rec.Code)
	}

	// MANAGER can list members -> 200
	rec = doJSONRequest(handler, http.MethodGet, "/api/v1/workspaces/current/members", "u-2", "t-1", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("manager list status = %d, want 200", rec.Code)
	}

	// MANAGER cannot add or update or remove -> 403 Forbidden
	rec = doJSONRequest(handler, http.MethodPost, "/api/v1/workspaces/current/members", "u-2", "t-1", map[string]string{
		"email": "carol@example.com",
		"role":  "MEMBER",
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("manager add status = %d, want 403", rec.Code)
	}
	rec = doJSONRequest(handler, http.MethodPatch, "/api/v1/workspaces/current/members/u-1", "u-2", "t-1", map[string]string{
		"role": "MEMBER",
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("manager patch status = %d, want 403", rec.Code)
	}
	rec = doJSONRequest(handler, http.MethodDelete, "/api/v1/workspaces/current/members/u-1", "u-2", "t-1", nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("manager delete status = %d, want 403", rec.Code)
	}

	// Last admin cannot demote or remove self -> 409 Conflict
	rec = doJSONRequest(handler, http.MethodPatch, "/api/v1/workspaces/current/members/u-1", "u-1", "t-1", map[string]string{
		"role": "MANAGER",
	})
	if rec.Code != http.StatusConflict {
		t.Fatalf("demote last admin status = %d, want 409", rec.Code)
	}
	rec = doJSONRequest(handler, http.MethodDelete, "/api/v1/workspaces/current/members/u-1", "u-1", "t-1", nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("remove last admin status = %d, want 409", rec.Code)
	}

	// Cross-tenant removal attempt on t-2's user u-3 from t-1 -> 404 Not Found
	rec = doJSONRequest(handler, http.MethodDelete, "/api/v1/workspaces/current/members/u-3", "u-1", "t-1", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant delete status = %d, want 404", rec.Code)
	}

	// ADMIN demotes Bob to MEMBER and Bob cannot even list members -> 403 Forbidden
	rec = doJSONRequest(handler, http.MethodPatch, "/api/v1/workspaces/current/members/u-2", "u-1", "t-1", map[string]string{
		"role": "MEMBER",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("demote Bob status = %d, want 200", rec.Code)
	}
	rec = doJSONRequest(handler, http.MethodGet, "/api/v1/workspaces/current/members", "u-2", "t-1", nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("member list status = %d, want 403", rec.Code)
	}

	// ADMIN removes Bob -> 204 No Content
	rec = doJSONRequest(handler, http.MethodDelete, "/api/v1/workspaces/current/members/u-2", "u-1", "t-1", nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("remove Bob status = %d, want 204", rec.Code)
	}
}

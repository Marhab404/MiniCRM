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
	wsmod "github.com/Marhab404/MiniCRM/backend/internal/modules/workspaces"
	"github.com/Marhab404/MiniCRM/backend/internal/plugs/workspaces"
)

type stubStore struct {
	tenants     map[string]wsmod.Workspace
	slugs       map[string]string
	memberships map[string]wsmod.Membership
	seq         int
}

func newStubStore() *stubStore {
	return &stubStore{
		tenants:     make(map[string]wsmod.Workspace),
		slugs:       make(map[string]string),
		memberships: make(map[string]wsmod.Membership),
	}
}

func (s *stubStore) ListUserWorkspaces(_ context.Context, userID string) ([]wsmod.Workspace, error) {
	var items []wsmod.Workspace
	for _, m := range s.memberships {
		if m.UserID == userID {
			ws := s.tenants[m.TenantID]
			ws.Role = m.Role
			items = append(items, ws)
		}
	}
	return items, nil
}

func (s *stubStore) GetUserWorkspace(_ context.Context, userID, tenantID string) (wsmod.Workspace, error) {
	m, ok := s.memberships[userID+":"+tenantID]
	if !ok {
		return wsmod.Workspace{}, wsmod.ErrNotFound
	}
	ws := s.tenants[tenantID]
	ws.Role = m.Role
	return ws, nil
}

func (s *stubStore) GetMembership(_ context.Context, userID, tenantID string) (wsmod.Membership, error) {
	m, ok := s.memberships[userID+":"+tenantID]
	if !ok {
		return wsmod.Membership{}, wsmod.ErrNotFound
	}
	return m, nil
}

func (s *stubStore) CreateWorkspaceWithAdmin(_ context.Context, userID, name, slug string) (wsmod.Workspace, error) {
	if _, exists := s.slugs[slug]; exists {
		return wsmod.Workspace{}, wsmod.ErrSlugTaken
	}
	s.seq++
	id := fmt.Sprintf("t-%d", s.seq)
	ws := wsmod.Workspace{ID: id, Name: name, Slug: slug, Role: wsmod.RoleAdmin, CreatedAt: time.Now().UTC()}
	s.tenants[id] = ws
	s.slugs[slug] = id
	s.memberships[userID+":"+id] = wsmod.Membership{TenantID: id, UserID: userID, Role: wsmod.RoleAdmin}
	return ws, nil
}

func (s *stubStore) UpdateWorkspace(_ context.Context, tenantID, userID, name, slug string) (wsmod.Workspace, error) {
	m, ok := s.memberships[userID+":"+tenantID]
	if !ok {
		return wsmod.Workspace{}, wsmod.ErrNotFound
	}
	ws := s.tenants[tenantID]
	ws.Name = name
	ws.Slug = slug
	ws.Role = m.Role
	s.tenants[tenantID] = ws
	return ws, nil
}

func testWorkspaceServer(store *stubStore) http.Handler {
	cfg := core.Config{
		Port:             "8080",
		Environment:      "test",
		AllowedOrigins:   []string{"http://localhost:3000"},
		LogLevel:         slog.LevelError,
		RequestTimeout:   5 * time.Second,
		TenantCookieName: "minicrm_tenant",
		SessionTTL:       24 * time.Hour,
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
	workspaces.RegisterWithPorts(mux, cfg, logger, store, store, requireAuth, nil)
	return app.Chain(mux, cfg, logger)
}

func TestWorkspacesHTTPAndIsolation(t *testing.T) {
	store := newStubStore()
	handler := testWorkspaceServer(store)

	// Unauthenticated request returns 401.
	unauthReq := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces", nil)
	unauthRec := httptest.NewRecorder()
	handler.ServeHTTP(unauthRec, unauthReq)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", unauthRec.Code)
	}

	// Create workspace as user-1 sets HttpOnly tenant cookie and ADMIN role.
	body, _ := json.Marshal(map[string]string{"name": "Acme", "slug": "acme"})
	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces", bytes.NewReader(body))
	createReq.Header.Set("X-Test-User", "user-1")
	createReq.Header.Set("Origin", "http://localhost:3000")
	createReq.Header.Set("X-CSRF-Protection", "1")
	createRec := httptest.NewRecorder()
	handler.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d (%s)", createRec.Code, createRec.Body.String())
	}

	var created wsmod.Workspace
	_ = json.NewDecoder(createRec.Body).Decode(&created)
	if created.Role != wsmod.RoleAdmin {
		t.Fatalf("expected ADMIN role, got %q", created.Role)
	}
	cookies := createRec.Result().Cookies()
	if len(cookies) == 0 || !cookies[0].HttpOnly || cookies[0].Value != created.ID {
		t.Fatalf("expected HttpOnly tenant cookie for %q, got %+v", created.ID, cookies)
	}

	// User-2 attempting to access user-1's workspace via X-Tenant-ID is rejected with 403.
	crossReq := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/current", nil)
	crossReq.Header.Set("X-Test-User", "user-2")
	crossReq.Header.Set("X-Tenant-ID", created.ID)
	crossRec := httptest.NewRecorder()
	handler.ServeHTTP(crossRec, crossReq)
	if crossRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for cross-tenant access, got %d", crossRec.Code)
	}
}

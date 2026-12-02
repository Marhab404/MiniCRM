package tests

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/Marhab404/MiniCRM/backend/internal/modules/workspaces"
)

type memoryWorkspaceStore struct {
	tenants     map[string]workspaces.Workspace
	slugs       map[string]string
	memberships map[string]workspaces.Membership
	seq         int
}

func newMemoryWorkspaceStore() *memoryWorkspaceStore {
	return &memoryWorkspaceStore{
		tenants:     make(map[string]workspaces.Workspace),
		slugs:       make(map[string]string),
		memberships: make(map[string]workspaces.Membership),
	}
}

func membershipKey(userID, tenantID string) string {
	return userID + ":" + tenantID
}

func (m *memoryWorkspaceStore) ListUserWorkspaces(_ context.Context, userID string) ([]workspaces.Workspace, error) {
	var out []workspaces.Workspace
	for _, mem := range m.memberships {
		if mem.UserID == userID {
			ws := m.tenants[mem.TenantID]
			ws.Role = mem.Role
			out = append(out, ws)
		}
	}
	return out, nil
}

func (m *memoryWorkspaceStore) GetUserWorkspace(_ context.Context, userID, tenantID string) (workspaces.Workspace, error) {
	mem, ok := m.memberships[membershipKey(userID, tenantID)]
	if !ok {
		return workspaces.Workspace{}, workspaces.ErrNotFound
	}
	ws := m.tenants[tenantID]
	ws.Role = mem.Role
	return ws, nil
}

func (m *memoryWorkspaceStore) GetMembership(_ context.Context, userID, tenantID string) (workspaces.Membership, error) {
	mem, ok := m.memberships[membershipKey(userID, tenantID)]
	if !ok {
		return workspaces.Membership{}, workspaces.ErrNotFound
	}
	return mem, nil
}

func (m *memoryWorkspaceStore) CreateWorkspaceWithAdmin(_ context.Context, userID, name, slug string) (workspaces.Workspace, error) {
	if _, exists := m.slugs[slug]; exists {
		return workspaces.Workspace{}, workspaces.ErrSlugTaken
	}
	m.seq++
	id := fmt.Sprintf("tenant-%d", m.seq)
	ws := workspaces.Workspace{
		ID:        id,
		Name:      name,
		Slug:      slug,
		Role:      workspaces.RoleAdmin,
		CreatedAt: time.Now().UTC(),
	}
	m.tenants[id] = ws
	m.slugs[slug] = id
	m.memberships[membershipKey(userID, id)] = workspaces.Membership{
		TenantID: id,
		UserID:   userID,
		Role:     workspaces.RoleAdmin,
	}
	return ws, nil
}

func (m *memoryWorkspaceStore) UpdateWorkspace(_ context.Context, tenantID, userID, name, slug string) (workspaces.Workspace, error) {
	mem, ok := m.memberships[membershipKey(userID, tenantID)]
	if !ok {
		return workspaces.Workspace{}, workspaces.ErrNotFound
	}
	if existingID, exists := m.slugs[slug]; exists && existingID != tenantID {
		return workspaces.Workspace{}, workspaces.ErrSlugTaken
	}
	ws := m.tenants[tenantID]
	delete(m.slugs, ws.Slug)
	ws.Name = name
	ws.Slug = slug
	m.tenants[tenantID] = ws
	m.slugs[slug] = tenantID
	ws.Role = mem.Role
	return ws, nil
}

func TestWorkspacesLifecycleAndIsolation(t *testing.T) {
	store := newMemoryWorkspaceStore()
	cmds := workspaces.NewCommands(store, store)
	queries := workspaces.NewQueries(store)

	ws, err := cmds.CreateWorkspace(context.Background(), "user-1", workspaces.CreateWorkspaceInput{
		Name: "Acme Corp",
		Slug: "ACME-Corp",
	})
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	if ws.Role != workspaces.RoleAdmin || ws.Slug != "acme-corp" {
		t.Fatalf("unexpected workspace: %+v", ws)
	}

	// Duplicate slug fails.
	if _, err := cmds.CreateWorkspace(context.Background(), "user-2", workspaces.CreateWorkspaceInput{
		Name: "Other",
		Slug: "acme-corp",
	}); !errors.Is(err, workspaces.ErrSlugTaken) {
		t.Fatalf("expected ErrSlugTaken, got %v", err)
	}

	// Non-member switch and validation fail with ErrForbidden.
	if _, err := cmds.SwitchWorkspace(context.Background(), "user-2", workspaces.SwitchWorkspaceInput{
		TenantID: ws.ID,
	}); !errors.Is(err, workspaces.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for non-member switch, got %v", err)
	}
	if _, err := queries.ValidateMembership(context.Background(), "user-2", ws.ID); !errors.Is(err, workspaces.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for non-member membership, got %v", err)
	}

	// Non-ADMIN role cannot update workspace settings.
	if _, err := cmds.UpdateWorkspace(context.Background(), "user-1", ws.ID, workspaces.RoleMember, workspaces.UpdateWorkspaceInput{
		Name: "Hacked",
		Slug: "hacked",
	}); !errors.Is(err, workspaces.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for non-ADMIN update, got %v", err)
	}
}

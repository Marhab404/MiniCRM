package tests

import (
	"context"
	"errors"
	"testing"
	"time"

	mod "github.com/Marhab404/MiniCRM/backend/internal/modules/memberships"
)

type stubPort struct {
	users   map[string]mod.Member
	members map[string]map[string]mod.Member
}

func newStubPort() *stubPort {
	return &stubPort{
		users: map[string]mod.Member{
			"alice@example.com": {UserID: "u-1", Name: "Alice", Email: "alice@example.com"},
			"bob@example.com":   {UserID: "u-2", Name: "Bob", Email: "bob@example.com"},
			"carol@example.com": {UserID: "u-3", Name: "Carol", Email: "carol@example.com"},
		},
		members: map[string]map[string]mod.Member{
			"t-1": {
				"u-1": {UserID: "u-1", Name: "Alice", Email: "alice@example.com", Role: mod.RoleAdmin, JoinedAt: time.Now().UTC()},
			},
		},
	}
}

func (s *stubPort) ListMembers(_ context.Context, tenantID string) ([]mod.Member, error) {
	var out []mod.Member
	for _, m := range s.members[tenantID] {
		out = append(out, m)
	}
	return out, nil
}

func (s *stubPort) AddMemberByEmail(_ context.Context, tenantID, email string, role mod.Role) (mod.Member, error) {
	u, ok := s.users[email]
	if !ok {
		return mod.Member{}, mod.ErrUserNotFound
	}
	if _, exists := s.members[tenantID][u.UserID]; exists {
		return mod.Member{}, mod.ErrAlreadyMember
	}
	if s.members[tenantID] == nil {
		s.members[tenantID] = make(map[string]mod.Member)
	}
	m := mod.Member{UserID: u.UserID, Name: u.Name, Email: u.Email, Role: role, JoinedAt: time.Now().UTC()}
	s.members[tenantID][u.UserID] = m
	return m, nil
}

func (s *stubPort) UpdateMemberRole(_ context.Context, tenantID, targetUserID string, newRole mod.Role) (mod.Member, error) {
	m, ok := s.members[tenantID][targetUserID]
	if !ok {
		return mod.Member{}, mod.ErrNotFound
	}
	if m.Role == mod.RoleAdmin && newRole != mod.RoleAdmin && s.adminCount(tenantID) <= 1 {
		return mod.Member{}, mod.ErrLastAdmin
	}
	m.Role = newRole
	s.members[tenantID][targetUserID] = m
	return m, nil
}

func (s *stubPort) RemoveMember(_ context.Context, tenantID, targetUserID string) error {
	m, ok := s.members[tenantID][targetUserID]
	if !ok {
		return mod.ErrNotFound
	}
	if m.Role == mod.RoleAdmin && s.adminCount(tenantID) <= 1 {
		return mod.ErrLastAdmin
	}
	delete(s.members[tenantID], targetUserID)
	return nil
}

func (s *stubPort) adminCount(tenantID string) int {
	count := 0
	for _, m := range s.members[tenantID] {
		if m.Role == mod.RoleAdmin {
			count++
		}
	}
	return count
}

func TestMembershipQueriesAndCommands(t *testing.T) {
	ctx := context.Background()
	port := newStubPort()
	commands := mod.NewCommands(port)
	queries := mod.NewQueries(port)

	t.Run("member cannot list members", func(t *testing.T) {
		_, err := queries.ListMembers(ctx, "t-1", mod.RoleMember)
		if !errors.Is(err, mod.ErrForbidden) {
			t.Fatalf("err = %v, want ErrForbidden", err)
		}
	})

	t.Run("manager can list members but cannot mutate", func(t *testing.T) {
		items, err := queries.ListMembers(ctx, "t-1", mod.RoleManager)
		if err != nil || len(items) != 1 {
			t.Fatalf("got (%v, %v), want 1 member", len(items), err)
		}
		if _, err := commands.AddMember(ctx, "t-1", mod.RoleManager, mod.AddMemberInput{Email: "bob@example.com", Role: mod.RoleMember}); !errors.Is(err, mod.ErrForbidden) {
			t.Fatalf("AddMember err = %v, want ErrForbidden", err)
		}
		if _, err := commands.UpdateMemberRole(ctx, "t-1", "u-1", mod.RoleManager, mod.UpdateMemberRoleInput{Role: mod.RoleMember}); !errors.Is(err, mod.ErrForbidden) {
			t.Fatalf("UpdateMemberRole err = %v, want ErrForbidden", err)
		}
		if err := commands.RemoveMember(ctx, "t-1", "u-1", mod.RoleManager); !errors.Is(err, mod.ErrForbidden) {
			t.Fatalf("RemoveMember err = %v, want ErrForbidden", err)
		}
	})

	t.Run("admin adds validates and modifies members with last-admin protection", func(t *testing.T) {
		if _, err := commands.AddMember(ctx, "t-1", mod.RoleAdmin, mod.AddMemberInput{Email: "invalid", Role: mod.Role("OWNER")}); !errors.Is(err, mod.ErrValidation) {
			t.Fatalf("err = %v, want ErrValidation", err)
		}

		added, err := commands.AddMember(ctx, "t-1", mod.RoleAdmin, mod.AddMemberInput{Email: "  BOB@example.com ", Role: mod.RoleManager})
		if err != nil || added.Role != mod.RoleManager || added.Email != "bob@example.com" {
			t.Fatalf("got (%+v, %v), want Bob as MANAGER", added, err)
		}

		if _, err := commands.UpdateMemberRole(ctx, "t-1", "u-1", mod.RoleAdmin, mod.UpdateMemberRoleInput{Role: mod.RoleMember}); !errors.Is(err, mod.ErrLastAdmin) {
			t.Fatalf("demoting last admin err = %v, want ErrLastAdmin", err)
		}
		if err := commands.RemoveMember(ctx, "t-1", "u-1", mod.RoleAdmin); !errors.Is(err, mod.ErrLastAdmin) {
			t.Fatalf("removing last admin err = %v, want ErrLastAdmin", err)
		}

		if _, err := commands.UpdateMemberRole(ctx, "t-1", "u-2", mod.RoleAdmin, mod.UpdateMemberRoleInput{Role: mod.RoleAdmin}); err != nil {
			t.Fatalf("promoting Bob err = %v", err)
		}
		if err := commands.RemoveMember(ctx, "t-1", "u-1", mod.RoleAdmin); err != nil {
			t.Fatalf("removing former last admin err = %v", err)
		}
	})
}

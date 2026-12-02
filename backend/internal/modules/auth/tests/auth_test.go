package tests

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/Marhab404/MiniCRM/backend/internal/modules/auth"
)

type memoryStore struct {
	usersByID    map[string]auth.UserRecord
	usersByEmail map[string]string
	sessions     map[string]auth.Session
	nextID       int
}

func newMemoryStore() *memoryStore {
	return &memoryStore{
		usersByID:    make(map[string]auth.UserRecord),
		usersByEmail: make(map[string]string),
		sessions:     make(map[string]auth.Session),
	}
}

func (m *memoryStore) GetUserByEmail(_ context.Context, email string) (auth.UserRecord, error) {
	id, ok := m.usersByEmail[email]
	if !ok {
		return auth.UserRecord{}, auth.ErrNotFound
	}
	return m.usersByID[id], nil
}

func (m *memoryStore) GetUserByID(_ context.Context, userID string) (auth.UserRecord, error) {
	rec, ok := m.usersByID[userID]
	if !ok {
		return auth.UserRecord{}, auth.ErrNotFound
	}
	return rec, nil
}

func (m *memoryStore) GetSessionByID(_ context.Context, sessionID string) (auth.Session, error) {
	s, ok := m.sessions[sessionID]
	if !ok {
		return auth.Session{}, auth.ErrNotFound
	}
	return s, nil
}

func (m *memoryStore) CreateUserWithSession(
	_ context.Context,
	name, email, passwordHash, sessionID string,
	expiresAt time.Time,
) (auth.User, error) {
	if _, exists := m.usersByEmail[email]; exists {
		return auth.User{}, auth.ErrEmailTaken
	}
	m.nextID++
	id := fmt.Sprintf("user-%d", m.nextID)
	now := time.Now().UTC()
	user := auth.User{ID: id, Name: name, Email: email, CreatedAt: now, UpdatedAt: now}
	m.usersByID[id] = auth.UserRecord{User: user, PasswordHash: passwordHash}
	m.usersByEmail[email] = id
	m.sessions[sessionID] = auth.Session{ID: sessionID, UserID: id, ExpiresAt: expiresAt}
	return user, nil
}

func (m *memoryStore) CreateSession(_ context.Context, userID, sessionID string, expiresAt time.Time) error {
	m.sessions[sessionID] = auth.Session{ID: sessionID, UserID: userID, ExpiresAt: expiresAt}
	return nil
}

func (m *memoryStore) DeleteSession(_ context.Context, sessionID string) error {
	delete(m.sessions, sessionID)
	return nil
}

func (m *memoryStore) DeleteOtherSessions(_ context.Context, userID, keepSessionID string) error {
	for id, s := range m.sessions {
		if s.UserID == userID && id != keepSessionID {
			delete(m.sessions, id)
		}
	}
	return nil
}

func (m *memoryStore) UpdateUserName(_ context.Context, userID, name string) (auth.User, error) {
	rec, ok := m.usersByID[userID]
	if !ok {
		return auth.User{}, auth.ErrNotFound
	}
	rec.Name = name
	m.usersByID[userID] = rec
	return rec.User, nil
}

func (m *memoryStore) UpdateUserPassword(
	_ context.Context,
	userID, passwordHash, currentSessionID, newSessionID string,
	expiresAt time.Time,
) error {
	rec, ok := m.usersByID[userID]
	if !ok {
		return auth.ErrNotFound
	}
	rec.PasswordHash = passwordHash
	m.usersByID[userID] = rec
	delete(m.sessions, currentSessionID)
	m.sessions[newSessionID] = auth.Session{ID: newSessionID, UserID: userID, ExpiresAt: expiresAt}
	return nil
}

type fakeHasher struct{}

func (fakeHasher) Hash(password string) (string, error) {
	return "hashed:" + password, nil
}

func (fakeHasher) Verify(password, encodedHash string) bool {
	return encodedHash == "hashed:"+password
}

type fakeTokens struct{ seq int }

func (f *fakeTokens) Issue() (string, string, error) {
	f.seq++
	raw := fmt.Sprintf("raw-%d", f.seq)
	return raw, fmt.Sprintf("hash-%d", f.seq), nil
}

func TestAuthLifecycleIsolated(t *testing.T) {
	store := newMemoryStore()
	cmds := auth.NewCommands(store, store, fakeHasher{}, &fakeTokens{}, 24*time.Hour)
	queries := auth.NewQueries(store)
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)

	reg, err := cmds.Register(context.Background(), auth.RegisterInput{
		Name:     "Alice",
		Email:    "ALICE@Example.com",
		Password: "password123",
	}, now)
	if err != nil {
		t.Fatalf("register failed: %v", err)
	}
	if reg.User.Email != "alice@example.com" {
		t.Errorf("expected normalized email, got %q", reg.User.Email)
	}

	// Duplicate email returns ErrEmailTaken.
	if _, err := cmds.Register(context.Background(), auth.RegisterInput{
		Name:     "Alice 2",
		Email:    "alice@example.com",
		Password: "password123",
	}, now); !errors.Is(err, auth.ErrEmailTaken) {
		t.Fatalf("expected ErrEmailTaken, got %v", err)
	}

	// Session rotates on login (session fixation protection).
	loginRes, err := cmds.Login(context.Background(), auth.LoginInput{
		Email:    "alice@example.com",
		Password: "password123",
	}, "hash-1", now)
	if err != nil {
		t.Fatalf("login failed: %v", err)
	}
	if loginRes.SessionToken == reg.SessionToken {
		t.Error("expected rotated session token on login")
	}
	if _, err := queries.AuthenticateSession(context.Background(), "hash-1", now); !errors.Is(err, auth.ErrUnauthorized) {
		t.Error("expected old session to be invalidated on login")
	}

	// Expired session is rejected.
	if _, err := queries.AuthenticateSession(context.Background(), "hash-2", now.Add(25*time.Hour)); !errors.Is(err, auth.ErrUnauthorized) {
		t.Error("expected expired session to fail")
	}

	// Password change rotates session and verifies new password.
	cpRes, err := cmds.ChangePassword(context.Background(), reg.User.ID, "hash-2", auth.ChangePasswordInput{
		CurrentPassword: "password123",
		NewPassword:     "newpassword456",
	}, now)
	if err != nil {
		t.Fatalf("change password failed: %v", err)
	}
	if cpRes.SessionToken == loginRes.SessionToken {
		t.Error("expected rotated session after password change")
	}
	if _, err := cmds.Login(context.Background(), auth.LoginInput{
		Email:    "alice@example.com",
		Password: "password123",
	}, "", now); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Error("expected old password to be rejected")
	}
}

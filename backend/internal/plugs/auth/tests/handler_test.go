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
	authmod "github.com/Marhab404/MiniCRM/backend/internal/modules/auth"
	"github.com/Marhab404/MiniCRM/backend/internal/plugs/auth"
)

type stubRepo struct {
	usersByID    map[string]authmod.UserRecord
	usersByEmail map[string]string
	sessions     map[string]authmod.Session
	seq          int
}

func newStubRepo() *stubRepo {
	return &stubRepo{
		usersByID:    make(map[string]authmod.UserRecord),
		usersByEmail: make(map[string]string),
		sessions:     make(map[string]authmod.Session),
	}
}

func (s *stubRepo) GetUserByEmail(_ context.Context, email string) (authmod.UserRecord, error) {
	id, ok := s.usersByEmail[email]
	if !ok {
		return authmod.UserRecord{}, authmod.ErrNotFound
	}
	return s.usersByID[id], nil
}

func (s *stubRepo) GetUserByID(_ context.Context, userID string) (authmod.UserRecord, error) {
	rec, ok := s.usersByID[userID]
	if !ok {
		return authmod.UserRecord{}, authmod.ErrNotFound
	}
	return rec, nil
}

func (s *stubRepo) GetSessionByID(_ context.Context, sessionID string) (authmod.Session, error) {
	sess, ok := s.sessions[sessionID]
	if !ok {
		return authmod.Session{}, authmod.ErrNotFound
	}
	return sess, nil
}

func (s *stubRepo) CreateUserWithSession(
	_ context.Context,
	name, email, passwordHash, sessionID string,
	expiresAt time.Time,
) (authmod.User, error) {
	if _, exists := s.usersByEmail[email]; exists {
		return authmod.User{}, authmod.ErrEmailTaken
	}
	s.seq++
	id := fmt.Sprintf("u-%d", s.seq)
	now := time.Now().UTC()
	u := authmod.User{ID: id, Name: name, Email: email, CreatedAt: now, UpdatedAt: now}
	s.usersByID[id] = authmod.UserRecord{User: u, PasswordHash: passwordHash}
	s.usersByEmail[email] = id
	s.sessions[sessionID] = authmod.Session{ID: sessionID, UserID: id, ExpiresAt: expiresAt}
	return u, nil
}

func (s *stubRepo) CreateSession(_ context.Context, userID, sessionID string, expiresAt time.Time) error {
	s.sessions[sessionID] = authmod.Session{ID: sessionID, UserID: userID, ExpiresAt: expiresAt}
	return nil
}

func (s *stubRepo) DeleteSession(_ context.Context, sessionID string) error {
	delete(s.sessions, sessionID)
	return nil
}

func (s *stubRepo) DeleteOtherSessions(_ context.Context, userID, keepSessionID string) error {
	for id, sess := range s.sessions {
		if sess.UserID == userID && id != keepSessionID {
			delete(s.sessions, id)
		}
	}
	return nil
}

func (s *stubRepo) UpdateUserName(_ context.Context, userID, name string) (authmod.User, error) {
	rec := s.usersByID[userID]
	rec.Name = name
	s.usersByID[userID] = rec
	return rec.User, nil
}

func (s *stubRepo) UpdateUserPassword(
	_ context.Context,
	userID, passwordHash, currentSessionID, newSessionID string,
	expiresAt time.Time,
) error {
	rec := s.usersByID[userID]
	rec.PasswordHash = passwordHash
	s.usersByID[userID] = rec
	delete(s.sessions, currentSessionID)
	s.sessions[newSessionID] = authmod.Session{ID: newSessionID, UserID: userID, ExpiresAt: expiresAt}
	return nil
}

func testAuthServer(rateLimit int) http.Handler {
	cfg := core.Config{
		Port:              "8080",
		Environment:       "test",
		AllowedOrigins:    []string{"http://localhost:3000"},
		LogLevel:          slog.LevelError,
		RequestTimeout:    5 * time.Second,
		SessionCookieName: "minicrm_session",
		SessionTTL:        24 * time.Hour,
		AuthRateLimit:     rateLimit,
		AuthRateWindow:    time.Minute,
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	mux := http.NewServeMux()
	repo := newStubRepo()
	auth.RegisterWithPorts(mux, cfg, logger, repo, repo, nil)
	return app.Chain(mux, cfg, logger)
}

func TestAuthHTTPFlowAndRateLimit(t *testing.T) {
	handler := testAuthServer(3)

	// Unauthenticated /me returns 401.
	meReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	meRec := httptest.NewRecorder()
	handler.ServeHTTP(meRec, meReq)
	if meRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", meRec.Code)
	}

	// Register sets HttpOnly session cookie.
	body, _ := json.Marshal(map[string]string{
		"name":     "Alice",
		"email":    "alice@example.com",
		"password": "password123",
	})
	regReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewReader(body))
	regReq.Header.Set("Origin", "http://localhost:3000")
	regReq.Header.Set("X-CSRF-Protection", "1")
	regRec := httptest.NewRecorder()
	handler.ServeHTTP(regRec, regReq)

	if regRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d (%s)", regRec.Code, regRec.Body.String())
	}
	cookies := regRec.Result().Cookies()
	if len(cookies) == 0 || !cookies[0].HttpOnly {
		t.Fatalf("expected HttpOnly session cookie, got %+v", cookies)
	}

	// Authenticated /me returns 200 OK.
	authMeReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	authMeReq.AddCookie(cookies[0])
	authMeRec := httptest.NewRecorder()
	handler.ServeHTTP(authMeRec, authMeReq)
	if authMeRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on /me, got %d", authMeRec.Code)
	}

	// Brute-force login rate limit returns 429 on 4th attempt.
	for i := 0; i < 4; i++ {
		badLogin, _ := json.Marshal(map[string]string{
			"email":    "alice@example.com",
			"password": "wrongpassword",
		})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(badLogin))
		req.RemoteAddr = "192.0.2.10:12345"
		req.Header.Set("Origin", "http://localhost:3000")
		req.Header.Set("X-CSRF-Protection", "1")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if i < 3 && rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: expected 401, got %d", i+1, rec.Code)
		}
		if i == 3 && rec.Code != http.StatusTooManyRequests {
			t.Fatalf("attempt 4: expected 429 Too Many Requests, got %d", rec.Code)
		}
	}
}

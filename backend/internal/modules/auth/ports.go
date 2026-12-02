package auth

import (
	"context"
	"time"
)

// ReadPort defines side-effect-free persistence reads for authentication.
type ReadPort interface {
	GetUserByEmail(ctx context.Context, email string) (UserRecord, error)
	GetUserByID(ctx context.Context, userID string) (UserRecord, error)
	GetSessionByID(ctx context.Context, sessionID string) (Session, error)
}

// WritePort defines transactional persistence mutations for authentication.
type WritePort interface {
	CreateUserWithSession(ctx context.Context, name, email, passwordHash, sessionID string, expiresAt time.Time) (User, error)
	CreateSession(ctx context.Context, userID, sessionID string, expiresAt time.Time) error
	DeleteSession(ctx context.Context, sessionID string) error
	DeleteOtherSessions(ctx context.Context, userID, keepSessionID string) error
	UpdateUserName(ctx context.Context, userID, name string) (User, error)
	UpdateUserPassword(ctx context.Context, userID, passwordHash, currentSessionID, newSessionID string, expiresAt time.Time) error
}

// PasswordHasher abstracts password hashing and constant-time verification.
type PasswordHasher interface {
	Hash(password string) (string, error)
	Verify(password, encodedHash string) bool
}

// TokenGenerator abstracts high-entropy session token issuance and hashing.
type TokenGenerator interface {
	Issue() (rawToken string, hashedID string, err error)
}

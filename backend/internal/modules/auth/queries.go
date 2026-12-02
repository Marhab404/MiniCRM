package auth

import (
	"context"
	"errors"
	"time"
)

// Queries encapsulates side-effect-free authentication read operations.
type Queries struct {
	reads ReadPort
}

// NewQueries constructs a Queries handler.
func NewQueries(reads ReadPort) *Queries {
	return &Queries{reads: reads}
}

// AuthenticateSession validates sessionID and returns the associated active Session.
func (q *Queries) AuthenticateSession(ctx context.Context, sessionID string, now time.Time) (Session, error) {
	if sessionID == "" {
		return Session{}, ErrUnauthorized
	}

	session, err := q.reads.GetSessionByID(ctx, sessionID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Session{}, ErrUnauthorized
		}
		return Session{}, err
	}

	if !session.ExpiresAt.After(now.UTC()) {
		return Session{}, ErrUnauthorized
	}

	return session, nil
}

// GetCurrentUser returns the public User read model for userID.
func (q *Queries) GetCurrentUser(ctx context.Context, userID string) (User, error) {
	if userID == "" {
		return User{}, ErrUnauthorized
	}
	record, err := q.reads.GetUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return User{}, ErrUnauthorized
		}
		return User{}, err
	}
	return record.User, nil
}

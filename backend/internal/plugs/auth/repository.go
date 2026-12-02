package auth

import (
	"context"
	"errors"
	"time"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
	authmod "github.com/Marhab404/MiniCRM/backend/internal/modules/auth"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository implements auth ReadPort and WritePort over PostgreSQL.
type Repository struct {
	pool *pgxpool.Pool
}

// NewRepository constructs a PostgreSQL auth repository.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) GetUserByEmail(ctx context.Context, email string) (authmod.UserRecord, error) {
	var rec authmod.UserRecord
	err := r.pool.QueryRow(ctx, `
		SELECT id::text, name, email, password_hash, created_at, updated_at
		FROM users
		WHERE email = $1
	`, email).Scan(&rec.ID, &rec.Name, &rec.Email, &rec.PasswordHash, &rec.CreatedAt, &rec.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return authmod.UserRecord{}, authmod.ErrNotFound
	}
	if err != nil {
		return authmod.UserRecord{}, err
	}
	return rec, nil
}

func (r *Repository) GetUserByID(ctx context.Context, userID string) (authmod.UserRecord, error) {
	var rec authmod.UserRecord
	err := r.pool.QueryRow(ctx, `
		SELECT id::text, name, email, password_hash, created_at, updated_at
		FROM users
		WHERE id = $1
	`, userID).Scan(&rec.ID, &rec.Name, &rec.Email, &rec.PasswordHash, &rec.CreatedAt, &rec.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return authmod.UserRecord{}, authmod.ErrNotFound
	}
	if err != nil {
		return authmod.UserRecord{}, err
	}
	return rec, nil
}

func (r *Repository) GetSessionByID(ctx context.Context, sessionID string) (authmod.Session, error) {
	var s authmod.Session
	err := r.pool.QueryRow(ctx, `
		SELECT id, user_id::text, expires_at
		FROM sessions
		WHERE id = $1
	`, sessionID).Scan(&s.ID, &s.UserID, &s.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return authmod.Session{}, authmod.ErrNotFound
	}
	if err != nil {
		return authmod.Session{}, err
	}
	return s, nil
}

func (r *Repository) CreateUserWithSession(
	ctx context.Context,
	name, email, passwordHash, sessionID string,
	expiresAt time.Time,
) (authmod.User, error) {
	var user authmod.User
	err := core.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			INSERT INTO users (name, email, password_hash)
			VALUES ($1, $2, $3)
			RETURNING id::text, name, email, created_at, updated_at
		`, name, email, passwordHash).Scan(&user.ID, &user.Name, &user.Email, &user.CreatedAt, &user.UpdatedAt)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return authmod.ErrEmailTaken
			}
			return err
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO sessions (id, user_id, expires_at)
			VALUES ($1, $2, $3)
		`, sessionID, user.ID, expiresAt)
		return err
	})
	if err != nil {
		return authmod.User{}, err
	}
	return user, nil
}

func (r *Repository) CreateSession(ctx context.Context, userID, sessionID string, expiresAt time.Time) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO sessions (id, user_id, expires_at)
		VALUES ($1, $2, $3)
	`, sessionID, userID, expiresAt)
	return err
}

func (r *Repository) DeleteSession(ctx context.Context, sessionID string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM sessions WHERE id = $1`, sessionID)
	return err
}

func (r *Repository) DeleteOtherSessions(ctx context.Context, userID, keepSessionID string) error {
	_, err := r.pool.Exec(ctx, `
		DELETE FROM sessions
		WHERE user_id = $1 AND id <> $2
	`, userID, keepSessionID)
	return err
}

func (r *Repository) UpdateUserName(ctx context.Context, userID, name string) (authmod.User, error) {
	var user authmod.User
	err := r.pool.QueryRow(ctx, `
		UPDATE users
		SET name = $2, updated_at = CURRENT_TIMESTAMP
		WHERE id = $1
		RETURNING id::text, name, email, created_at, updated_at
	`, userID, name).Scan(&user.ID, &user.Name, &user.Email, &user.CreatedAt, &user.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return authmod.User{}, authmod.ErrNotFound
	}
	if err != nil {
		return authmod.User{}, err
	}
	return user, nil
}

func (r *Repository) UpdateUserPassword(
	ctx context.Context,
	userID, passwordHash, currentSessionID, newSessionID string,
	expiresAt time.Time,
) error {
	return core.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE users
			SET password_hash = $2, updated_at = CURRENT_TIMESTAMP
			WHERE id = $1
		`, userID, passwordHash)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return authmod.ErrNotFound
		}

		if currentSessionID != "" {
			if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE id = $1`, currentSessionID); err != nil {
				return err
			}
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO sessions (id, user_id, expires_at)
			VALUES ($1, $2, $3)
		`, newSessionID, userID, expiresAt)
		return err
	})
}

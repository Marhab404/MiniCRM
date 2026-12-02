package tests

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
	"github.com/Marhab404/MiniCRM/backend/migrations"
	"github.com/jackc/pgx/v5"
)

func TestDatabaseMigrationsConstraintsAndTransactions(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("DATABASE_URL not set; skipping PostgreSQL integration test")
	}

	cfg, err := core.LoadConfig()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := core.NewPool(ctx, cfg)
	if err != nil {
		t.Fatalf("connect pool: %v", err)
	}
	defer pool.Close()

	// Ensure clean state by reverting any applied migrations, then re-applying all.
	for {
		reverted, err := core.MigrateDown(ctx, pool, migrations.FS)
		if err != nil {
			t.Fatalf("initial migrate down: %v", err)
		}
		if reverted == "" {
			break
		}
	}

	applied, err := core.MigrateUp(ctx, pool, migrations.FS)
	if err != nil {
		t.Fatalf("migrate up: %v", err)
	}
	if len(applied) < 2 || applied[0] != "000001_initial_schema" || applied[1] != "000002_auth_schema" {
		t.Fatalf("expected [000001_initial_schema 000002_auth_schema], got %v", applied)
	}

	// Second run must be idempotent.
	appliedAgain, err := core.MigrateUp(ctx, pool, migrations.FS)
	if err != nil {
		t.Fatalf("idempotent migrate up: %v", err)
	}
	if len(appliedAgain) != 0 {
		t.Fatalf("expected 0 migrations on second run, got %v", appliedAgain)
	}

	// Verify transaction commit and constraints (UNIQUE, CHECK, FK, composite PK).
	var userID, tenantID string
	err = core.WithTx(ctx, pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx,
			`INSERT INTO users (name, email, password_hash) VALUES ($1, $2, $3) RETURNING id::text`,
			"Alice", "alice@example.com", "test-hash",
		).Scan(&userID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx,
			`INSERT INTO tenants (name, slug) VALUES ($1, $2) RETURNING id::text`,
			"Acme", "acme",
		).Scan(&tenantID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx,
			`INSERT INTO memberships (tenant_id, user_id, role) VALUES ($1, $2, $3)`,
			tenantID, userID, "ADMIN",
		)
		return err
	})
	if err != nil {
		t.Fatalf("valid transaction failed: %v", err)
	}
	defer func() {
		_, _ = pool.Exec(ctx, `DELETE FROM memberships WHERE tenant_id = $1 AND user_id = $2`, tenantID, userID)
		_, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE id = $1`, tenantID)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID)
	}()

	// Duplicate email must fail UNIQUE constraint.
	if _, err := pool.Exec(ctx, `INSERT INTO users (name, email, password_hash) VALUES ('Bob', 'alice@example.com', 'test-hash')`); err == nil {
		t.Error("expected UNIQUE violation for duplicate user email")
	}

	// Duplicate slug must fail UNIQUE constraint.
	if _, err := pool.Exec(ctx, `INSERT INTO tenants (name, slug) VALUES ('Acme 2', 'acme')`); err == nil {
		t.Error("expected UNIQUE violation for duplicate tenant slug")
	}

	// Invalid role must fail CHECK constraint.
	if _, err := pool.Exec(ctx, `INSERT INTO memberships (tenant_id, user_id, role) VALUES ($1, $2, 'OWNER')`, tenantID, userID); err == nil {
		t.Error("expected CHECK violation for invalid membership role")
	}

	// Non-existent user_id must fail FOREIGN KEY constraint.
	if _, err := pool.Exec(ctx, `INSERT INTO memberships (tenant_id, user_id, role) VALUES ($1, '00000000-0000-0000-0000-000000000000', 'MEMBER')`, tenantID); err == nil {
		t.Error("expected FK violation for non-existent user_id")
	}

	// Verify WithTx rollback on error.
	sentinel := errors.New("force rollback")
	err = core.WithTx(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO users (name, email, password_hash) VALUES ('RolledBack', 'rollback@example.com', 'test-hash')`); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("expected sentinel error, got %v", err)
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE email = 'rollback@example.com'`).Scan(&count); err != nil {
		t.Fatalf("query rolled back user: %v", err)
	}
	if count != 0 {
		t.Errorf("expected rolled back user count 0, got %d", count)
	}
}

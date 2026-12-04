package workspaces

import (
	"context"
	"errors"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
	wsmod "github.com/Marhab404/MiniCRM/backend/internal/modules/workspaces"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository implements workspaces ReadPort and WritePort over PostgreSQL.
type Repository struct {
	pool  *pgxpool.Pool
	audit core.AuditRecorder
}

// NewRepository constructs a PostgreSQL workspaces repository.
func NewRepository(pool *pgxpool.Pool, audit core.AuditRecorder) *Repository {
	return &Repository{pool: pool, audit: audit}
}

func (r *Repository) ListUserWorkspaces(ctx context.Context, userID string) ([]wsmod.Workspace, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT t.id::text, t.name, t.slug, m.role, t.created_at
		FROM tenants t
		INNER JOIN memberships m ON m.tenant_id = t.id
		WHERE m.user_id = $1
		ORDER BY t.created_at ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []wsmod.Workspace
	for rows.Next() {
		var ws wsmod.Workspace
		if err := rows.Scan(&ws.ID, &ws.Name, &ws.Slug, &ws.Role, &ws.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, ws)
	}
	return result, rows.Err()
}

func (r *Repository) GetUserWorkspace(ctx context.Context, userID, tenantID string) (wsmod.Workspace, error) {
	var ws wsmod.Workspace
	err := r.pool.QueryRow(ctx, `
		SELECT t.id::text, t.name, t.slug, m.role, t.created_at
		FROM tenants t
		INNER JOIN memberships m ON m.tenant_id = t.id
		WHERE m.user_id = $1 AND t.id = $2
	`, userID, tenantID).Scan(&ws.ID, &ws.Name, &ws.Slug, &ws.Role, &ws.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) || isInvalidUUIDError(err) {
		return wsmod.Workspace{}, wsmod.ErrNotFound
	}
	if err != nil {
		return wsmod.Workspace{}, err
	}
	return ws, nil
}

func (r *Repository) GetMembership(ctx context.Context, userID, tenantID string) (wsmod.Membership, error) {
	var m wsmod.Membership
	err := r.pool.QueryRow(ctx, `
		SELECT tenant_id::text, user_id::text, role
		FROM memberships
		WHERE user_id = $1 AND tenant_id = $2
	`, userID, tenantID).Scan(&m.TenantID, &m.UserID, &m.Role)
	if errors.Is(err, pgx.ErrNoRows) || isInvalidUUIDError(err) {
		return wsmod.Membership{}, wsmod.ErrNotFound
	}
	if err != nil {
		return wsmod.Membership{}, err
	}
	return m, nil
}

func (r *Repository) CreateWorkspaceWithAdmin(ctx context.Context, userID, name, slug string) (wsmod.Workspace, error) {
	var ws wsmod.Workspace
	err := core.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			INSERT INTO tenants (name, slug)
			VALUES ($1, $2)
			RETURNING id::text, name, slug, created_at
		`, name, slug).Scan(&ws.ID, &ws.Name, &ws.Slug, &ws.CreatedAt)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return wsmod.ErrSlugTaken
			}
			return err
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO memberships (tenant_id, user_id, role)
			VALUES ($1, $2, $3)
		`, ws.ID, userID, string(wsmod.RoleAdmin))
		if err != nil {
			return err
		}
		ws.Role = wsmod.RoleAdmin
		return core.RecordAuditInTx(ctx, r.audit, tx, core.ActivityEvent{
			TenantID:     core.OptUUID(ws.ID),
			UserID:       core.OptUUID(userID),
			RoleID:       core.OptString(string(wsmod.RoleAdmin)),
			ResourceID:   core.OptString(ws.ID),
			ResourceType: "workspace",
			Action:       "workspace.create",
			Status:       core.AuditStatusSuccess,
			DurationMS:   core.DurationSinceStart(ctx),
		})
	})
	if err != nil {
		return wsmod.Workspace{}, err
	}
	return ws, nil
}

func (r *Repository) UpdateWorkspace(ctx context.Context, tenantID, userID, name, slug string) (wsmod.Workspace, error) {
	var ws wsmod.Workspace
	err := core.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			UPDATE tenants t
			SET name = $3, slug = $4
			FROM memberships m
			WHERE t.id = $1 AND m.tenant_id = t.id AND m.user_id = $2
			RETURNING t.id::text, t.name, t.slug, m.role, t.created_at
		`, tenantID, userID, name, slug).Scan(&ws.ID, &ws.Name, &ws.Slug, &ws.Role, &ws.CreatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return wsmod.ErrNotFound
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return wsmod.ErrSlugTaken
		}
		if err != nil {
			return err
		}
		return core.RecordAuditInTx(ctx, r.audit, tx, core.ActivityEvent{
			TenantID:     core.OptUUID(ws.ID),
			UserID:       core.OptUUID(userID),
			RoleID:       core.OptString(string(ws.Role)),
			ResourceID:   core.OptString(ws.ID),
			ResourceType: "workspace",
			Action:       "workspace.update",
			Status:       core.AuditStatusSuccess,
			DurationMS:   core.DurationSinceStart(ctx),
		})
	})
	if err != nil {
		return wsmod.Workspace{}, err
	}
	return ws, nil
}

func isInvalidUUIDError(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "22P02"
}

package memberships

import (
	"context"
	"errors"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
	memmod "github.com/Marhab404/MiniCRM/backend/internal/modules/memberships"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository implements memberships ReadPort and WritePort over PostgreSQL.
type Repository struct {
	pool  *pgxpool.Pool
	audit core.AuditRecorder
}

// NewRepository constructs a PostgreSQL memberships repository.
func NewRepository(pool *pgxpool.Pool, audit core.AuditRecorder) *Repository {
	return &Repository{pool: pool, audit: audit}
}

func (r *Repository) ListMembers(ctx context.Context, tenantID string) ([]memmod.Member, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT u.id::text, u.name, u.email, m.role, m.created_at
		FROM memberships m
		INNER JOIN users u ON u.id = m.user_id
		WHERE m.tenant_id = $1
		ORDER BY
			CASE m.role WHEN 'ADMIN' THEN 0 WHEN 'MANAGER' THEN 1 ELSE 2 END,
			m.created_at ASC
	`, tenantID)
	if err != nil {
		if isInvalidUUIDError(err) {
			return []memmod.Member{}, nil
		}
		return nil, err
	}
	defer rows.Close()

	members := make([]memmod.Member, 0)
	for rows.Next() {
		var m memmod.Member
		if err := rows.Scan(&m.UserID, &m.Name, &m.Email, &m.Role, &m.JoinedAt); err != nil {
			return nil, err
		}
		members = append(members, m)
	}
	return members, rows.Err()
}

func (r *Repository) AddMemberByEmail(ctx context.Context, tenantID, email string, role memmod.Role) (memmod.Member, error) {
	var member memmod.Member
	err := core.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			SELECT id::text, name, email
			FROM users
			WHERE LOWER(email) = $1
		`, email).Scan(&member.UserID, &member.Name, &member.Email)
		if errors.Is(err, pgx.ErrNoRows) {
			return memmod.ErrUserNotFound
		}
		if err != nil {
			return err
		}

		err = tx.QueryRow(ctx, `
			INSERT INTO memberships (tenant_id, user_id, role)
			VALUES ($1, $2, $3)
			RETURNING created_at
		`, tenantID, member.UserID, string(role)).Scan(&member.JoinedAt)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return memmod.ErrAlreadyMember
			}
			if isInvalidUUIDError(err) {
				return memmod.ErrNotFound
			}
			return err
		}

		member.Role = role
		actorID, actorRole := actorFromContext(ctx)
		return core.RecordAuditInTx(ctx, r.audit, tx, core.ActivityEvent{
			TenantID:     core.OptUUID(tenantID),
			UserID:       core.OptUUID(actorID),
			RoleID:       core.OptString(actorRole),
			ResourceID:   core.OptString(member.UserID),
			ResourceType: "membership",
			Action:       "membership.add",
			Status:       core.AuditStatusSuccess,
			DurationMS:   core.DurationSinceStart(ctx),
		})
	})
	if err != nil {
		return memmod.Member{}, err
	}
	return member, nil
}

func (r *Repository) UpdateMemberRole(ctx context.Context, tenantID, targetUserID string, newRole memmod.Role) (memmod.Member, error) {
	var updated memmod.Member
	err := core.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		roles, adminCount, err := lockTenantMembers(ctx, tx, tenantID)
		if err != nil {
			return err
		}

		currentRole, exists := roles[targetUserID]
		if !exists {
			return memmod.ErrNotFound
		}
		if currentRole == memmod.RoleAdmin && newRole != memmod.RoleAdmin && adminCount <= 1 {
			return memmod.ErrLastAdmin
		}

		if _, err := tx.Exec(ctx, `
			UPDATE memberships
			SET role = $3
			WHERE tenant_id = $1 AND user_id = $2
		`, tenantID, targetUserID, string(newRole)); err != nil {
			if isInvalidUUIDError(err) {
				return memmod.ErrNotFound
			}
			return err
		}

		if err := tx.QueryRow(ctx, `
			SELECT u.id::text, u.name, u.email, m.role, m.created_at
			FROM memberships m
			INNER JOIN users u ON u.id = m.user_id
			WHERE m.tenant_id = $1 AND m.user_id = $2
		`, tenantID, targetUserID).Scan(&updated.UserID, &updated.Name, &updated.Email, &updated.Role, &updated.JoinedAt); err != nil {
			return err
		}

		actorID, actorRole := actorFromContext(ctx)
		return core.RecordAuditInTx(ctx, r.audit, tx, core.ActivityEvent{
			TenantID:     core.OptUUID(tenantID),
			UserID:       core.OptUUID(actorID),
			RoleID:       core.OptString(actorRole),
			ResourceID:   core.OptString(targetUserID),
			ResourceType: "membership",
			Action:       "membership.role.update",
			Status:       core.AuditStatusSuccess,
			DurationMS:   core.DurationSinceStart(ctx),
		})
	})
	if err != nil {
		return memmod.Member{}, err
	}
	return updated, nil
}

func (r *Repository) RemoveMember(ctx context.Context, tenantID, targetUserID string) error {
	return core.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		roles, adminCount, err := lockTenantMembers(ctx, tx, tenantID)
		if err != nil {
			return err
		}

		currentRole, exists := roles[targetUserID]
		if !exists {
			return memmod.ErrNotFound
		}
		if currentRole == memmod.RoleAdmin && adminCount <= 1 {
			return memmod.ErrLastAdmin
		}

		if _, err := tx.Exec(ctx, `
			DELETE FROM memberships
			WHERE tenant_id = $1 AND user_id = $2
		`, tenantID, targetUserID); err != nil {
			if isInvalidUUIDError(err) {
				return memmod.ErrNotFound
			}
			return err
		}

		actorID, actorRole := actorFromContext(ctx)
		return core.RecordAuditInTx(ctx, r.audit, tx, core.ActivityEvent{
			TenantID:     core.OptUUID(tenantID),
			UserID:       core.OptUUID(actorID),
			RoleID:       core.OptString(actorRole),
			ResourceID:   core.OptString(targetUserID),
			ResourceType: "membership",
			Action:       "membership.remove",
			Status:       core.AuditStatusSuccess,
			DurationMS:   core.DurationSinceStart(ctx),
		})
	})
}

func actorFromContext(ctx context.Context) (string, string) {
	principal, _ := core.PrincipalFromContext(ctx)
	tenantCtx, _ := core.TenantFromContext(ctx)
	return principal.UserID, tenantCtx.Role
}

func lockTenantMembers(ctx context.Context, tx pgx.Tx, tenantID string) (map[string]memmod.Role, int, error) {
	rows, err := tx.Query(ctx, `
		SELECT user_id::text, role
		FROM memberships
		WHERE tenant_id = $1
		ORDER BY user_id ASC
		FOR UPDATE
	`, tenantID)
	if err != nil {
		if isInvalidUUIDError(err) {
			return nil, 0, memmod.ErrNotFound
		}
		return nil, 0, err
	}
	defer rows.Close()

	roles := make(map[string]memmod.Role)
	adminCount := 0
	for rows.Next() {
		var userID string
		var role memmod.Role
		if err := rows.Scan(&userID, &role); err != nil {
			return nil, 0, err
		}
		roles[userID] = role
		if role == memmod.RoleAdmin {
			adminCount++
		}
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return roles, adminCount, nil
}

func isInvalidUUIDError(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "22P02"
}

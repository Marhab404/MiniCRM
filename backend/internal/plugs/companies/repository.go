package companies

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
	compmod "github.com/Marhab404/MiniCRM/backend/internal/modules/companies"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository implements companies ReadPort and WritePort over PostgreSQL with atomic audit/outbox writes.
type Repository struct {
	pool  *pgxpool.Pool
	audit core.AuditRecorder
}

// NewRepository constructs a PostgreSQL companies repository.
func NewRepository(pool *pgxpool.Pool, audit core.AuditRecorder) *Repository {
	return &Repository{pool: pool, audit: audit}
}

func (r *Repository) ListCompanies(ctx context.Context, tenantID string, filter compmod.ListFilter) (compmod.ListResult, error) {
	where, args := buildFilterClause(tenantID, filter)

	var total int64
	countSQL := "SELECT COUNT(*) FROM companies WHERE " + where
	if err := r.pool.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		if isInvalidUUIDError(err) {
			return compmod.ListResult{Companies: []compmod.Company{}, Total: 0}, nil
		}
		return compmod.ListResult{}, err
	}

	orderExpr := sortOrderExpression(filter.SortBy, filter.SortDir)
	offset := (filter.Page - 1) * filter.PageSize
	listArgs := append(append([]any{}, args...), filter.PageSize, offset)
	limitParam := len(args) + 1
	offsetParam := len(args) + 2

	listSQL := fmt.Sprintf(`
		SELECT id::text, tenant_id::text, name, industry, website, email, phone, address, created_at, updated_at
		FROM companies
		WHERE %s
		ORDER BY %s, id DESC
		LIMIT $%d OFFSET $%d
	`, where, orderExpr, limitParam, offsetParam)

	rows, err := r.pool.Query(ctx, listSQL, listArgs...)
	if err != nil {
		if isInvalidUUIDError(err) {
			return compmod.ListResult{Companies: []compmod.Company{}, Total: 0}, nil
		}
		return compmod.ListResult{}, err
	}
	defer rows.Close()

	companies := make([]compmod.Company, 0)
	for rows.Next() {
		var c compmod.Company
		if err := rows.Scan(
			&c.ID, &c.TenantID, &c.Name, &c.Industry, &c.Website, &c.Email, &c.Phone, &c.Address, &c.CreatedAt, &c.UpdatedAt,
		); err != nil {
			return compmod.ListResult{}, err
		}
		companies = append(companies, c)
	}
	if err := rows.Err(); err != nil {
		return compmod.ListResult{}, err
	}

	return compmod.ListResult{
		Companies: companies,
		Total:     total,
	}, nil
}

func (r *Repository) GetCompany(ctx context.Context, tenantID, companyID string) (compmod.Company, error) {
	var c compmod.Company
	err := r.pool.QueryRow(ctx, `
		SELECT id::text, tenant_id::text, name, industry, website, email, phone, address, created_at, updated_at
		FROM companies
		WHERE id = $1 AND tenant_id = $2
	`, companyID, tenantID).Scan(
		&c.ID, &c.TenantID, &c.Name, &c.Industry, &c.Website, &c.Email, &c.Phone, &c.Address, &c.CreatedAt, &c.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) || isInvalidUUIDError(err) {
		return compmod.Company{}, compmod.ErrNotFound
	}
	if err != nil {
		return compmod.Company{}, err
	}
	return c, nil
}

func (r *Repository) CreateCompany(ctx context.Context, tenantID string, fields compmod.CompanyFields) (compmod.Company, error) {
	var c compmod.Company
	err := core.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			INSERT INTO companies (tenant_id, name, industry, website, email, phone, address)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			RETURNING id::text, tenant_id::text, name, industry, website, email, phone, address, created_at, updated_at
		`, tenantID, fields.Name, fields.Industry, fields.Website, fields.Email, fields.Phone, fields.Address).Scan(
			&c.ID, &c.TenantID, &c.Name, &c.Industry, &c.Website, &c.Email, &c.Phone, &c.Address, &c.CreatedAt, &c.UpdatedAt,
		)
		if err != nil {
			if isInvalidUUIDError(err) {
				return compmod.ErrNotFound
			}
			return err
		}

		actorID, actorRole := actorFromContext(ctx)
		return core.RecordAuditInTx(ctx, r.audit, tx, core.ActivityEvent{
			TenantID:     core.OptUUID(tenantID),
			UserID:       core.OptUUID(actorID),
			RoleID:       core.OptString(actorRole),
			ResourceID:   core.OptString(c.ID),
			ResourceType: "company",
			Action:       "company.create",
			Status:       core.AuditStatusSuccess,
			DurationMS:   core.DurationSinceStart(ctx),
		})
	})
	if err != nil {
		return compmod.Company{}, err
	}
	return c, nil
}

func (r *Repository) UpdateCompany(ctx context.Context, tenantID, companyID string, fields compmod.CompanyFields) (compmod.Company, error) {
	var c compmod.Company
	err := core.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			UPDATE companies
			SET name = $3, industry = $4, website = $5, email = $6, phone = $7, address = $8, updated_at = CURRENT_TIMESTAMP
			WHERE id = $1 AND tenant_id = $2
			RETURNING id::text, tenant_id::text, name, industry, website, email, phone, address, created_at, updated_at
		`, companyID, tenantID, fields.Name, fields.Industry, fields.Website, fields.Email, fields.Phone, fields.Address).Scan(
			&c.ID, &c.TenantID, &c.Name, &c.Industry, &c.Website, &c.Email, &c.Phone, &c.Address, &c.CreatedAt, &c.UpdatedAt,
		)
		if errors.Is(err, pgx.ErrNoRows) || isInvalidUUIDError(err) {
			return compmod.ErrNotFound
		}
		if err != nil {
			return err
		}

		actorID, actorRole := actorFromContext(ctx)
		return core.RecordAuditInTx(ctx, r.audit, tx, core.ActivityEvent{
			TenantID:     core.OptUUID(tenantID),
			UserID:       core.OptUUID(actorID),
			RoleID:       core.OptString(actorRole),
			ResourceID:   core.OptString(c.ID),
			ResourceType: "company",
			Action:       "company.update",
			Status:       core.AuditStatusSuccess,
			DurationMS:   core.DurationSinceStart(ctx),
		})
	})
	if err != nil {
		return compmod.Company{}, err
	}
	return c, nil
}

func (r *Repository) DeleteCompany(ctx context.Context, tenantID, companyID string) error {
	return core.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			DELETE FROM companies
			WHERE id = $1 AND tenant_id = $2
		`, companyID, tenantID)
		if isInvalidUUIDError(err) {
			return compmod.ErrNotFound
		}
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return compmod.ErrNotFound
		}

		actorID, actorRole := actorFromContext(ctx)
		return core.RecordAuditInTx(ctx, r.audit, tx, core.ActivityEvent{
			TenantID:     core.OptUUID(tenantID),
			UserID:       core.OptUUID(actorID),
			RoleID:       core.OptString(actorRole),
			ResourceID:   core.OptString(companyID),
			ResourceType: "company",
			Action:       "company.delete",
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

func buildFilterClause(tenantID string, filter compmod.ListFilter) (string, []any) {
	clauses := []string{"tenant_id = $1"}
	args := []any{tenantID}

	if filter.Query != "" {
		args = append(args, "%"+escapeLike(filter.Query)+"%")
		p := len(args)
		clauses = append(clauses, fmt.Sprintf(`(LOWER(name) LIKE $%d ESCAPE '\' OR LOWER(email) LIKE $%d ESCAPE '\' OR LOWER(website) LIKE $%d ESCAPE '\')`, p, p, p))
	}
	if filter.Industry != "" {
		args = append(args, filter.Industry)
		clauses = append(clauses, fmt.Sprintf("LOWER(industry) = $%d", len(args)))
	}

	return strings.Join(clauses, " AND "), args
}

func sortOrderExpression(sortBy, sortDir string) string {
	dir := "DESC"
	if sortDir == "asc" {
		dir = "ASC"
	}
	switch sortBy {
	case "name":
		return "LOWER(name) " + dir
	case "industry":
		return "LOWER(industry) " + dir
	case "updatedAt":
		return "updated_at " + dir
	default:
		return "created_at " + dir
	}
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func isInvalidUUIDError(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "22P02"
}

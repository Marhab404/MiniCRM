package contacts

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
	contmod "github.com/Marhab404/MiniCRM/backend/internal/modules/contacts"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository implements contacts ReadPort and WritePort over PostgreSQL with atomic audit/outbox writes.
type Repository struct {
	pool  *pgxpool.Pool
	audit core.AuditRecorder
}

// NewRepository constructs a PostgreSQL contacts repository.
func NewRepository(pool *pgxpool.Pool, audit core.AuditRecorder) *Repository {
	return &Repository{pool: pool, audit: audit}
}

func (r *Repository) ListContacts(ctx context.Context, tenantID string, filter contmod.ListFilter) (contmod.ListResult, error) {
	where, args := buildFilterClause(tenantID, filter)

	var total int64
	countSQL := `
		SELECT COUNT(*)
		FROM contacts ct
		LEFT JOIN companies c ON c.id = ct.company_id AND c.tenant_id = ct.tenant_id
		WHERE ` + where
	if err := r.pool.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		if isInvalidUUIDError(err) {
			return contmod.ListResult{Contacts: []contmod.Contact{}, Total: 0}, nil
		}
		return contmod.ListResult{}, err
	}

	orderExpr := sortOrderExpression(filter.SortBy, filter.SortDir)
	offset := (filter.Page - 1) * filter.PageSize
	listArgs := append(append([]any{}, args...), filter.PageSize, offset)
	limitParam := len(args) + 1
	offsetParam := len(args) + 2

	listSQL := fmt.Sprintf(`
		SELECT
			ct.id::text,
			ct.tenant_id::text,
			COALESCE(ct.company_id::text, ''),
			COALESCE(c.name, ''),
			ct.first_name,
			ct.last_name,
			ct.email,
			ct.phone,
			ct.job_title,
			ct.created_at,
			ct.updated_at
		FROM contacts ct
		LEFT JOIN companies c ON c.id = ct.company_id AND c.tenant_id = ct.tenant_id
		WHERE %s
		ORDER BY %s, ct.id DESC
		LIMIT $%d OFFSET $%d
	`, where, orderExpr, limitParam, offsetParam)

	rows, err := r.pool.Query(ctx, listSQL, listArgs...)
	if err != nil {
		if isInvalidUUIDError(err) {
			return contmod.ListResult{Contacts: []contmod.Contact{}, Total: 0}, nil
		}
		return contmod.ListResult{}, err
	}
	defer rows.Close()

	contacts := make([]contmod.Contact, 0)
	for rows.Next() {
		var c contmod.Contact
		if err := rows.Scan(
			&c.ID, &c.TenantID, &c.CompanyID, &c.CompanyName,
			&c.FirstName, &c.LastName, &c.Email, &c.Phone, &c.JobTitle,
			&c.CreatedAt, &c.UpdatedAt,
		); err != nil {
			return contmod.ListResult{}, err
		}
		contacts = append(contacts, c)
	}
	if err := rows.Err(); err != nil {
		return contmod.ListResult{}, err
	}

	return contmod.ListResult{
		Contacts: contacts,
		Total:    total,
	}, nil
}

func (r *Repository) GetContact(ctx context.Context, tenantID, contactID string) (contmod.Contact, error) {
	return scanContactByID(ctx, r.pool, tenantID, contactID)
}

func (r *Repository) CreateContact(ctx context.Context, tenantID string, fields contmod.ContactFields) (contmod.Contact, error) {
	var contact contmod.Contact
	err := core.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		companyName, companyArg, err := resolveTenantCompany(ctx, tx, tenantID, fields.CompanyID)
		if err != nil {
			return err
		}

		err = tx.QueryRow(ctx, `
			INSERT INTO contacts (tenant_id, company_id, first_name, last_name, email, phone, job_title)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			RETURNING id::text, tenant_id::text, COALESCE(company_id::text, ''), first_name, last_name, email, phone, job_title, created_at, updated_at
		`, tenantID, companyArg, fields.FirstName, fields.LastName, fields.Email, fields.Phone, fields.JobTitle).Scan(
			&contact.ID, &contact.TenantID, &contact.CompanyID,
			&contact.FirstName, &contact.LastName, &contact.Email, &contact.Phone, &contact.JobTitle,
			&contact.CreatedAt, &contact.UpdatedAt,
		)
		if err != nil {
			if isForeignKeyViolation(err) {
				return contmod.ErrInvalidCompany
			}
			if isInvalidUUIDError(err) {
				return contmod.ErrNotFound
			}
			return err
		}
		contact.CompanyName = companyName

		actorID, actorRole := actorFromContext(ctx)
		return core.RecordAuditInTx(ctx, r.audit, tx, core.ActivityEvent{
			TenantID:     core.OptUUID(tenantID),
			UserID:       core.OptUUID(actorID),
			RoleID:       core.OptString(actorRole),
			ResourceID:   core.OptString(contact.ID),
			ResourceType: "contact",
			Action:       "contact.create",
			Status:       core.AuditStatusSuccess,
			DurationMS:   core.DurationSinceStart(ctx),
		})
	})
	if err != nil {
		return contmod.Contact{}, err
	}
	return contact, nil
}

func (r *Repository) UpdateContact(ctx context.Context, tenantID, contactID string, fields contmod.ContactFields) (contmod.Contact, error) {
	var contact contmod.Contact
	err := core.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		companyName, companyArg, err := resolveTenantCompany(ctx, tx, tenantID, fields.CompanyID)
		if err != nil {
			return err
		}

		err = tx.QueryRow(ctx, `
			UPDATE contacts
			SET company_id = $3, first_name = $4, last_name = $5, email = $6, phone = $7, job_title = $8, updated_at = CURRENT_TIMESTAMP
			WHERE id = $1 AND tenant_id = $2
			RETURNING id::text, tenant_id::text, COALESCE(company_id::text, ''), first_name, last_name, email, phone, job_title, created_at, updated_at
		`, contactID, tenantID, companyArg, fields.FirstName, fields.LastName, fields.Email, fields.Phone, fields.JobTitle).Scan(
			&contact.ID, &contact.TenantID, &contact.CompanyID,
			&contact.FirstName, &contact.LastName, &contact.Email, &contact.Phone, &contact.JobTitle,
			&contact.CreatedAt, &contact.UpdatedAt,
		)
		if errors.Is(err, pgx.ErrNoRows) || isInvalidUUIDError(err) {
			return contmod.ErrNotFound
		}
		if err != nil {
			if isForeignKeyViolation(err) {
				return contmod.ErrInvalidCompany
			}
			return err
		}
		contact.CompanyName = companyName

		actorID, actorRole := actorFromContext(ctx)
		return core.RecordAuditInTx(ctx, r.audit, tx, core.ActivityEvent{
			TenantID:     core.OptUUID(tenantID),
			UserID:       core.OptUUID(actorID),
			RoleID:       core.OptString(actorRole),
			ResourceID:   core.OptString(contact.ID),
			ResourceType: "contact",
			Action:       "contact.update",
			Status:       core.AuditStatusSuccess,
			DurationMS:   core.DurationSinceStart(ctx),
		})
	})
	if err != nil {
		return contmod.Contact{}, err
	}
	return contact, nil
}

func (r *Repository) DeleteContact(ctx context.Context, tenantID, contactID string) error {
	return core.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			DELETE FROM contacts
			WHERE id = $1 AND tenant_id = $2
		`, contactID, tenantID)
		if isInvalidUUIDError(err) {
			return contmod.ErrNotFound
		}
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return contmod.ErrNotFound
		}

		actorID, actorRole := actorFromContext(ctx)
		return core.RecordAuditInTx(ctx, r.audit, tx, core.ActivityEvent{
			TenantID:     core.OptUUID(tenantID),
			UserID:       core.OptUUID(actorID),
			RoleID:       core.OptString(actorRole),
			ResourceID:   core.OptString(contactID),
			ResourceType: "contact",
			Action:       "contact.delete",
			Status:       core.AuditStatusSuccess,
			DurationMS:   core.DurationSinceStart(ctx),
		})
	})
}

func scanContactByID(ctx context.Context, pool *pgxpool.Pool, tenantID, contactID string) (contmod.Contact, error) {
	var c contmod.Contact
	err := pool.QueryRow(ctx, `
		SELECT
			ct.id::text,
			ct.tenant_id::text,
			COALESCE(ct.company_id::text, ''),
			COALESCE(c.name, ''),
			ct.first_name,
			ct.last_name,
			ct.email,
			ct.phone,
			ct.job_title,
			ct.created_at,
			ct.updated_at
		FROM contacts ct
		LEFT JOIN companies c ON c.id = ct.company_id AND c.tenant_id = ct.tenant_id
		WHERE ct.id = $1 AND ct.tenant_id = $2
	`, contactID, tenantID).Scan(
		&c.ID, &c.TenantID, &c.CompanyID, &c.CompanyName,
		&c.FirstName, &c.LastName, &c.Email, &c.Phone, &c.JobTitle,
		&c.CreatedAt, &c.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) || isInvalidUUIDError(err) {
		return contmod.Contact{}, contmod.ErrNotFound
	}
	if err != nil {
		return contmod.Contact{}, err
	}
	return c, nil
}

func resolveTenantCompany(ctx context.Context, tx pgx.Tx, tenantID, companyID string) (string, any, error) {
	if companyID == "" {
		return "", nil, nil
	}
	var companyName string
	err := tx.QueryRow(ctx, `
		SELECT name
		FROM companies
		WHERE id = $1 AND tenant_id = $2
	`, companyID, tenantID).Scan(&companyName)
	if errors.Is(err, pgx.ErrNoRows) || isInvalidUUIDError(err) {
		return "", nil, contmod.ErrInvalidCompany
	}
	if err != nil {
		return "", nil, err
	}
	return companyName, companyID, nil
}

func actorFromContext(ctx context.Context) (string, string) {
	principal, _ := core.PrincipalFromContext(ctx)
	tenantCtx, _ := core.TenantFromContext(ctx)
	return principal.UserID, tenantCtx.Role
}

func buildFilterClause(tenantID string, filter contmod.ListFilter) (string, []any) {
	clauses := []string{"ct.tenant_id = $1"}
	args := []any{tenantID}

	if filter.Query != "" {
		args = append(args, "%"+escapeLike(filter.Query)+"%")
		p := len(args)
		clauses = append(clauses, fmt.Sprintf(
			`(LOWER(ct.first_name) LIKE $%d ESCAPE '\' OR LOWER(ct.last_name) LIKE $%d ESCAPE '\' OR LOWER(ct.email) LIKE $%d ESCAPE '\' OR LOWER(ct.phone) LIKE $%d ESCAPE '\' OR LOWER(ct.job_title) LIKE $%d ESCAPE '\' OR LOWER(COALESCE(c.name, '')) LIKE $%d ESCAPE '\')`,
			p, p, p, p, p, p,
		))
	}
	if filter.CompanyID != "" {
		args = append(args, filter.CompanyID)
		clauses = append(clauses, fmt.Sprintf("ct.company_id = $%d", len(args)))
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
		return fmt.Sprintf("LOWER(ct.last_name) %s, LOWER(ct.first_name) %s", dir, dir)
	case "firstName":
		return "LOWER(ct.first_name) " + dir
	case "lastName":
		return "LOWER(ct.last_name) " + dir
	case "email":
		return "LOWER(ct.email) " + dir
	case "jobTitle":
		return "LOWER(ct.job_title) " + dir
	case "updatedAt":
		return "ct.updated_at " + dir
	default:
		return "ct.created_at " + dir
	}
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func isInvalidUUIDError(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "22P02"
}

func isForeignKeyViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}

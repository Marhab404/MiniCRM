package deals

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
	dealmod "github.com/Marhab404/MiniCRM/backend/internal/modules/deals"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository implements deals ReadPort and WritePort over PostgreSQL with atomic audit/outbox writes.
type Repository struct {
	pool  *pgxpool.Pool
	audit core.AuditRecorder
}

// NewRepository constructs a PostgreSQL deals repository.
func NewRepository(pool *pgxpool.Pool, audit core.AuditRecorder) *Repository {
	return &Repository{pool: pool, audit: audit}
}

type queryRower interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type resolvedDealRefs struct {
	assigneeArg  any
	assigneeName string
	companyArg   any
	companyName  string
	contactArg   any
	contactName  string
}

func (r *Repository) ListDeals(ctx context.Context, tenantID string, filter dealmod.ListFilter) (dealmod.ListResult, error) {
	where, args := buildFilterClause(tenantID, filter)

	var total int64
	countSQL := `
		SELECT COUNT(*)
		FROM deals d
		LEFT JOIN users u ON u.id = d.assigned_to_user_id
		LEFT JOIN companies c ON c.id = d.company_id AND c.tenant_id = d.tenant_id
		LEFT JOIN contacts ct ON ct.id = d.contact_id AND ct.tenant_id = d.tenant_id
		WHERE ` + where
	if err := r.pool.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		if isInvalidUUIDError(err) {
			return dealmod.ListResult{Deals: []dealmod.Deal{}, Total: 0}, nil
		}
		return dealmod.ListResult{}, err
	}

	orderExpr := sortOrderExpression(filter.SortBy, filter.SortDir)
	offset := (filter.Page - 1) * filter.PageSize
	listArgs := append(append([]any{}, args...), filter.PageSize, offset)
	limitParam := len(args) + 1
	offsetParam := len(args) + 2

	listSQL := fmt.Sprintf(`
		SELECT
			d.id::text,
			d.tenant_id::text,
			d.title,
			d.stage,
			d.amount_cents,
			COALESCE(to_char(d.expected_close_date, 'YYYY-MM-DD'), ''),
			d.closed_at,
			COALESCE(d.assigned_to_user_id::text, ''),
			COALESCE(u.name, ''),
			COALESCE(d.company_id::text, ''),
			COALESCE(c.name, ''),
			COALESCE(d.contact_id::text, ''),
			TRIM(CONCAT(COALESCE(ct.first_name, ''), ' ', COALESCE(ct.last_name, ''))),
			d.created_at,
			d.updated_at
		FROM deals d
		LEFT JOIN users u ON u.id = d.assigned_to_user_id
		LEFT JOIN companies c ON c.id = d.company_id AND c.tenant_id = d.tenant_id
		LEFT JOIN contacts ct ON ct.id = d.contact_id AND ct.tenant_id = d.tenant_id
		WHERE %s
		ORDER BY %s, d.id DESC
		LIMIT $%d OFFSET $%d
	`, where, orderExpr, limitParam, offsetParam)

	rows, err := r.pool.Query(ctx, listSQL, listArgs...)
	if err != nil {
		if isInvalidUUIDError(err) {
			return dealmod.ListResult{Deals: []dealmod.Deal{}, Total: 0}, nil
		}
		return dealmod.ListResult{}, err
	}
	defer rows.Close()

	dealsList := make([]dealmod.Deal, 0)
	for rows.Next() {
		d, scanErr := scanDealRow(rows)
		if scanErr != nil {
			return dealmod.ListResult{}, scanErr
		}
		dealsList = append(dealsList, d)
	}
	if err := rows.Err(); err != nil {
		return dealmod.ListResult{}, err
	}

	return dealmod.ListResult{
		Deals: dealsList,
		Total: total,
	}, nil
}

func (r *Repository) GetDeal(ctx context.Context, tenantID, dealID string) (dealmod.DealDetail, error) {
	deal, err := scanDealByID(ctx, r.pool, tenantID, dealID)
	if err != nil {
		return dealmod.DealDetail{}, err
	}

	rows, err := r.pool.Query(ctx, `
		SELECT
			h.id::text,
			h.deal_id::text,
			COALESCE(h.from_stage, ''),
			h.to_stage,
			COALESCE(h.changed_by_user_id::text, ''),
			COALESCE(u.name, ''),
			h.changed_at
		FROM deal_status_history h
		LEFT JOIN users u ON u.id = h.changed_by_user_id
		WHERE h.tenant_id = $1 AND h.deal_id = $2
		ORDER BY h.changed_at ASC, h.id ASC
	`, tenantID, dealID)
	if err != nil {
		return dealmod.DealDetail{}, err
	}
	defer rows.Close()

	history := make([]dealmod.DealStatusHistory, 0)
	for rows.Next() {
		var h dealmod.DealStatusHistory
		if err := rows.Scan(
			&h.ID, &h.DealID, &h.FromStage, &h.ToStage,
			&h.ChangedByUserID, &h.ChangedByName, &h.ChangedAt,
		); err != nil {
			return dealmod.DealDetail{}, err
		}
		history = append(history, h)
	}
	if err := rows.Err(); err != nil {
		return dealmod.DealDetail{}, err
	}

	return dealmod.DealDetail{
		Deal:    deal,
		History: history,
	}, nil
}

func (r *Repository) GetPipelineKPIs(ctx context.Context, tenantID string) (dealmod.PipelineKPIs, error) {
	var out dealmod.PipelineKPIs
	err := r.pool.QueryRow(ctx, `
		SELECT
			COUNT(*),
			COUNT(*) FILTER (WHERE stage IN ('NEW', 'CONTACTED', 'NEGOTIATION')),
			COUNT(*) FILTER (WHERE stage = 'WON'),
			COUNT(*) FILTER (WHERE stage = 'LOST'),
			COALESCE(SUM(amount_cents), 0)::bigint,
			COALESCE(SUM(amount_cents) FILTER (WHERE stage IN ('NEW', 'CONTACTED', 'NEGOTIATION')), 0)::bigint,
			COALESCE(SUM(amount_cents) FILTER (WHERE stage = 'WON'), 0)::bigint
		FROM deals
		WHERE tenant_id = $1
	`, tenantID).Scan(
		&out.TotalDeals,
		&out.OpenDeals,
		&out.WonDeals,
		&out.LostDeals,
		&out.TotalValueCents,
		&out.OpenValueCents,
		&out.WonValueCents,
	)
	if err != nil {
		if isInvalidUUIDError(err) {
			return dealmod.PipelineKPIs{}, nil
		}
		return dealmod.PipelineKPIs{}, err
	}
	out.ConversionRate = dealmod.CalculateConversionRate(out.WonDeals, out.LostDeals)
	return out, nil
}

func (r *Repository) CreateDeal(ctx context.Context, tenantID string, fields dealmod.DealFields) (dealmod.Deal, error) {
	var deal dealmod.Deal
	err := core.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		refs, err := resolveSameTenantReferences(ctx, tx, tenantID, fields)
		if err != nil {
			return err
		}

		closedAtArg := closedTimestampForStage(fields.Stage)
		expectedDateArg := optionalStringArg(fields.ExpectedCloseDate)

		err = tx.QueryRow(ctx, `
			INSERT INTO deals (
				tenant_id, title, stage, amount_cents, expected_close_date, closed_at,
				assigned_to_user_id, company_id, contact_id
			)
			VALUES ($1, $2, $3, $4, $5::date, $6, $7, $8, $9)
			RETURNING
				id::text, tenant_id::text, title, stage, amount_cents,
				COALESCE(to_char(expected_close_date, 'YYYY-MM-DD'), ''),
				closed_at,
				COALESCE(assigned_to_user_id::text, ''),
				COALESCE(company_id::text, ''),
				COALESCE(contact_id::text, ''),
				created_at, updated_at
		`,
			tenantID, fields.Title, fields.Stage, fields.AmountCents, expectedDateArg, closedAtArg,
			refs.assigneeArg, refs.companyArg, refs.contactArg,
		).Scan(
			&deal.ID, &deal.TenantID, &deal.Title, &deal.Stage, &deal.AmountCents,
			&deal.ExpectedCloseDate, &deal.ClosedAt,
			&deal.AssignedToUserID, &deal.CompanyID, &deal.ContactID,
			&deal.CreatedAt, &deal.UpdatedAt,
		)
		if err != nil {
			return mapWriteFKError(err)
		}

		deal.AssignedToName = refs.assigneeName
		deal.CompanyName = refs.companyName
		deal.ContactName = refs.contactName

		actorID, actorRole := actorFromContext(ctx)
		if err := insertStatusHistory(ctx, tx, tenantID, deal.ID, "", deal.Stage, actorID); err != nil {
			return err
		}

		return core.RecordAuditInTx(ctx, r.audit, tx, core.ActivityEvent{
			TenantID:     core.OptUUID(tenantID),
			UserID:       core.OptUUID(actorID),
			RoleID:       core.OptString(actorRole),
			ResourceID:   core.OptString(deal.ID),
			ResourceType: "deal",
			Action:       "deal.create",
			Status:       core.AuditStatusSuccess,
			DurationMS:   core.DurationSinceStart(ctx),
		})
	})
	if err != nil {
		return dealmod.Deal{}, err
	}
	return deal, nil
}

func (r *Repository) UpdateDeal(ctx context.Context, tenantID, dealID string, fields dealmod.DealFields) (dealmod.Deal, error) {
	var deal dealmod.Deal
	err := core.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		var currentStage string
		var existingClosedAt *time.Time
		err := tx.QueryRow(ctx, `
			SELECT stage, closed_at
			FROM deals
			WHERE id = $1 AND tenant_id = $2
			FOR UPDATE
		`, dealID, tenantID).Scan(&currentStage, &existingClosedAt)
		if errors.Is(err, pgx.ErrNoRows) || isInvalidUUIDError(err) {
			return dealmod.ErrNotFound
		}
		if err != nil {
			return err
		}

		if fields.Stage != currentStage && dealmod.IsClosedStage(currentStage) {
			return dealmod.ErrDealClosed
		}

		refs, err := resolveSameTenantReferences(ctx, tx, tenantID, fields)
		if err != nil {
			return err
		}

		closedAtArg := existingClosedAt
		if fields.Stage != currentStage && dealmod.IsClosedStage(fields.Stage) {
			closedAtArg = closedTimestampForStage(fields.Stage)
		}
		expectedDateArg := optionalStringArg(fields.ExpectedCloseDate)

		err = tx.QueryRow(ctx, `
			UPDATE deals
			SET
				title = $3,
				stage = $4,
				amount_cents = $5,
				expected_close_date = $6::date,
				closed_at = $7,
				assigned_to_user_id = $8,
				company_id = $9,
				contact_id = $10,
				updated_at = CURRENT_TIMESTAMP
			WHERE id = $1 AND tenant_id = $2
			RETURNING
				id::text, tenant_id::text, title, stage, amount_cents,
				COALESCE(to_char(expected_close_date, 'YYYY-MM-DD'), ''),
				closed_at,
				COALESCE(assigned_to_user_id::text, ''),
				COALESCE(company_id::text, ''),
				COALESCE(contact_id::text, ''),
				created_at, updated_at
		`,
			dealID, tenantID,
			fields.Title, fields.Stage, fields.AmountCents, expectedDateArg, closedAtArg,
			refs.assigneeArg, refs.companyArg, refs.contactArg,
		).Scan(
			&deal.ID, &deal.TenantID, &deal.Title, &deal.Stage, &deal.AmountCents,
			&deal.ExpectedCloseDate, &deal.ClosedAt,
			&deal.AssignedToUserID, &deal.CompanyID, &deal.ContactID,
			&deal.CreatedAt, &deal.UpdatedAt,
		)
		if err != nil {
			return mapWriteFKError(err)
		}

		deal.AssignedToName = refs.assigneeName
		deal.CompanyName = refs.companyName
		deal.ContactName = refs.contactName

		actorID, actorRole := actorFromContext(ctx)
		if fields.Stage != currentStage {
			if err := insertStatusHistory(ctx, tx, tenantID, deal.ID, currentStage, fields.Stage, actorID); err != nil {
				return err
			}
		}

		return core.RecordAuditInTx(ctx, r.audit, tx, core.ActivityEvent{
			TenantID:     core.OptUUID(tenantID),
			UserID:       core.OptUUID(actorID),
			RoleID:       core.OptString(actorRole),
			ResourceID:   core.OptString(deal.ID),
			ResourceType: "deal",
			Action:       "deal.update",
			Status:       core.AuditStatusSuccess,
			DurationMS:   core.DurationSinceStart(ctx),
		})
	})
	if err != nil {
		return dealmod.Deal{}, err
	}
	return deal, nil
}

func (r *Repository) TransitionDealStage(ctx context.Context, tenantID, dealID, targetStage string) (dealmod.Deal, error) {
	var deal dealmod.Deal
	err := core.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		var currentStage string
		var amountCents int64
		err := tx.QueryRow(ctx, `
			SELECT stage, amount_cents
			FROM deals
			WHERE id = $1 AND tenant_id = $2
			FOR UPDATE
		`, dealID, tenantID).Scan(&currentStage, &amountCents)
		if errors.Is(err, pgx.ErrNoRows) || isInvalidUUIDError(err) {
			return dealmod.ErrNotFound
		}
		if err != nil {
			return err
		}

		if err := dealmod.ValidateStageTransition(currentStage, targetStage, amountCents); err != nil {
			return err
		}

		closedAtArg := closedTimestampForStage(targetStage)
		if _, err := tx.Exec(ctx, `
			UPDATE deals
			SET stage = $3, closed_at = COALESCE(closed_at, $4), updated_at = CURRENT_TIMESTAMP
			WHERE id = $1 AND tenant_id = $2
		`, dealID, tenantID, targetStage, closedAtArg); err != nil {
			return err
		}

		actorID, actorRole := actorFromContext(ctx)
		if err := insertStatusHistory(ctx, tx, tenantID, dealID, currentStage, targetStage, actorID); err != nil {
			return err
		}

		deal, err = scanDealByID(ctx, tx, tenantID, dealID)
		if err != nil {
			return err
		}

		return core.RecordAuditInTx(ctx, r.audit, tx, core.ActivityEvent{
			TenantID:     core.OptUUID(tenantID),
			UserID:       core.OptUUID(actorID),
			RoleID:       core.OptString(actorRole),
			ResourceID:   core.OptString(deal.ID),
			ResourceType: "deal",
			Action:       "deal.stage_change",
			Status:       core.AuditStatusSuccess,
			DurationMS:   core.DurationSinceStart(ctx),
		})
	})
	if err != nil {
		return dealmod.Deal{}, err
	}
	return deal, nil
}

func (r *Repository) DeleteDeal(ctx context.Context, tenantID, dealID string) error {
	return core.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			DELETE FROM deals
			WHERE id = $1 AND tenant_id = $2
		`, dealID, tenantID)
		if isInvalidUUIDError(err) {
			return dealmod.ErrNotFound
		}
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return dealmod.ErrNotFound
		}

		actorID, actorRole := actorFromContext(ctx)
		return core.RecordAuditInTx(ctx, r.audit, tx, core.ActivityEvent{
			TenantID:     core.OptUUID(tenantID),
			UserID:       core.OptUUID(actorID),
			RoleID:       core.OptString(actorRole),
			ResourceID:   core.OptString(dealID),
			ResourceType: "deal",
			Action:       "deal.delete",
			Status:       core.AuditStatusSuccess,
			DurationMS:   core.DurationSinceStart(ctx),
		})
	})
}

func scanDealByID(ctx context.Context, db queryRower, tenantID, dealID string) (dealmod.Deal, error) {
	row := db.QueryRow(ctx, `
		SELECT
			d.id::text,
			d.tenant_id::text,
			d.title,
			d.stage,
			d.amount_cents,
			COALESCE(to_char(d.expected_close_date, 'YYYY-MM-DD'), ''),
			d.closed_at,
			COALESCE(d.assigned_to_user_id::text, ''),
			COALESCE(u.name, ''),
			COALESCE(d.company_id::text, ''),
			COALESCE(c.name, ''),
			COALESCE(d.contact_id::text, ''),
			TRIM(CONCAT(COALESCE(ct.first_name, ''), ' ', COALESCE(ct.last_name, ''))),
			d.created_at,
			d.updated_at
		FROM deals d
		LEFT JOIN users u ON u.id = d.assigned_to_user_id
		LEFT JOIN companies c ON c.id = d.company_id AND c.tenant_id = d.tenant_id
		LEFT JOIN contacts ct ON ct.id = d.contact_id AND ct.tenant_id = d.tenant_id
		WHERE d.id = $1 AND d.tenant_id = $2
	`, dealID, tenantID)
	d, err := scanDealRow(row)
	if errors.Is(err, pgx.ErrNoRows) || isInvalidUUIDError(err) {
		return dealmod.Deal{}, dealmod.ErrNotFound
	}
	if err != nil {
		return dealmod.Deal{}, err
	}
	return d, nil
}

func scanDealRow(row pgx.Row) (dealmod.Deal, error) {
	var d dealmod.Deal
	err := row.Scan(
		&d.ID, &d.TenantID, &d.Title, &d.Stage, &d.AmountCents,
		&d.ExpectedCloseDate, &d.ClosedAt,
		&d.AssignedToUserID, &d.AssignedToName,
		&d.CompanyID, &d.CompanyName,
		&d.ContactID, &d.ContactName,
		&d.CreatedAt, &d.UpdatedAt,
	)
	return d, err
}

func resolveSameTenantReferences(ctx context.Context, tx pgx.Tx, tenantID string, fields dealmod.DealFields) (resolvedDealRefs, error) {
	var refs resolvedDealRefs

	if fields.AssignedToUserID != "" {
		var name string
		err := tx.QueryRow(ctx, `
			SELECT u.name
			FROM memberships m
			JOIN users u ON u.id = m.user_id
			WHERE m.tenant_id = $1 AND m.user_id = $2
		`, tenantID, fields.AssignedToUserID).Scan(&name)
		if errors.Is(err, pgx.ErrNoRows) || isInvalidUUIDError(err) {
			return resolvedDealRefs{}, dealmod.ErrInvalidAssignee
		}
		if err != nil {
			return resolvedDealRefs{}, err
		}
		refs.assigneeArg = fields.AssignedToUserID
		refs.assigneeName = name
	}

	if fields.CompanyID != "" {
		var name string
		err := tx.QueryRow(ctx, `
			SELECT name
			FROM companies
			WHERE id = $1 AND tenant_id = $2
		`, fields.CompanyID, tenantID).Scan(&name)
		if errors.Is(err, pgx.ErrNoRows) || isInvalidUUIDError(err) {
			return resolvedDealRefs{}, dealmod.ErrInvalidCompany
		}
		if err != nil {
			return resolvedDealRefs{}, err
		}
		refs.companyArg = fields.CompanyID
		refs.companyName = name
	}

	if fields.ContactID != "" {
		var name string
		err := tx.QueryRow(ctx, `
			SELECT TRIM(CONCAT(first_name, ' ', last_name))
			FROM contacts
			WHERE id = $1 AND tenant_id = $2
		`, fields.ContactID, tenantID).Scan(&name)
		if errors.Is(err, pgx.ErrNoRows) || isInvalidUUIDError(err) {
			return resolvedDealRefs{}, dealmod.ErrInvalidContact
		}
		if err != nil {
			return resolvedDealRefs{}, err
		}
		refs.contactArg = fields.ContactID
		refs.contactName = name
	}

	return refs, nil
}

func insertStatusHistory(ctx context.Context, tx pgx.Tx, tenantID, dealID, fromStage, toStage, actorID string) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO deal_status_history (tenant_id, deal_id, from_stage, to_stage, changed_by_user_id)
		VALUES ($1, $2, $3, $4, $5)
	`, tenantID, dealID, optionalStringArg(fromStage), toStage, optionalStringArg(actorID))
	return err
}

func closedTimestampForStage(stage string) *time.Time {
	if !dealmod.IsClosedStage(stage) {
		return nil
	}
	now := time.Now().UTC()
	return &now
}

func optionalStringArg(val string) any {
	if val == "" {
		return nil
	}
	return val
}

func actorFromContext(ctx context.Context) (string, string) {
	principal, _ := core.PrincipalFromContext(ctx)
	tenantCtx, _ := core.TenantFromContext(ctx)
	return principal.UserID, tenantCtx.Role
}

func buildFilterClause(tenantID string, filter dealmod.ListFilter) (string, []any) {
	clauses := []string{"d.tenant_id = $1"}
	args := []any{tenantID}

	if filter.Query != "" {
		args = append(args, "%"+escapeLike(filter.Query)+"%")
		p := len(args)
		clauses = append(clauses, fmt.Sprintf(
			`(LOWER(d.title) LIKE $%d ESCAPE '\' OR LOWER(COALESCE(c.name, '')) LIKE $%d ESCAPE '\' OR LOWER(COALESCE(ct.first_name, '') || ' ' || COALESCE(ct.last_name, '')) LIKE $%d ESCAPE '\' OR LOWER(COALESCE(u.name, '')) LIKE $%d ESCAPE '\')`,
			p, p, p, p,
		))
	}
	if filter.Stage != "" {
		args = append(args, filter.Stage)
		clauses = append(clauses, fmt.Sprintf("d.stage = $%d", len(args)))
	}
	if filter.CompanyID != "" {
		args = append(args, filter.CompanyID)
		clauses = append(clauses, fmt.Sprintf("d.company_id = $%d", len(args)))
	}
	if filter.ContactID != "" {
		args = append(args, filter.ContactID)
		clauses = append(clauses, fmt.Sprintf("d.contact_id = $%d", len(args)))
	}
	if filter.AssignedToUserID != "" {
		args = append(args, filter.AssignedToUserID)
		clauses = append(clauses, fmt.Sprintf("d.assigned_to_user_id = $%d", len(args)))
	}

	return strings.Join(clauses, " AND "), args
}

func sortOrderExpression(sortBy, sortDir string) string {
	dir := "DESC"
	if sortDir == "asc" {
		dir = "ASC"
	}
	switch sortBy {
	case "title":
		return "LOWER(d.title) " + dir
	case "stage":
		return "d.stage " + dir
	case "amountCents":
		return "d.amount_cents " + dir
	case "expectedCloseDate":
		return fmt.Sprintf("d.expected_close_date %s NULLS LAST", dir)
	case "updatedAt":
		return "d.updated_at " + dir
	default:
		return "d.created_at " + dir
	}
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func isInvalidUUIDError(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "22P02"
}

func mapWriteFKError(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23503" {
		return err
	}
	switch {
	case strings.Contains(pgErr.ConstraintName, "company"):
		return dealmod.ErrInvalidCompany
	case strings.Contains(pgErr.ConstraintName, "contact"):
		return dealmod.ErrInvalidContact
	default:
		return dealmod.ErrInvalidAssignee
	}
}

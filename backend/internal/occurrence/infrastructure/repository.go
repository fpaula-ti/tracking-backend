package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/occurrence/domain"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Create(ctx context.Context, o *domain.Occurrence) error {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	_, err = tx.Exec(ctx, `
		INSERT INTO occurrences (
			id, tenant_id, code, title, description, severity, category, status, vehicle_id, driver_id,
			reported_at, created_by, updated_by, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
	`, o.ID, o.TenantID, o.Code, o.Title, o.Description, string(o.Severity), o.Category, string(o.Status), o.VehicleID, o.DriverID,
		o.ReportedAt, o.CreatedBy, o.UpdatedBy, o.CreatedAt, o.UpdatedAt)
	if err != nil {
		return err
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO occurrence_status_changes
			(id, tenant_id, occurrence_id, from_status, to_status, reason, changed_by, changed_at)
		VALUES ($1,$2,$3,NULL,$4,NULL,$5,$6)
	`, uuid.New(), o.TenantID, o.ID, string(domain.StatusOpen), o.CreatedBy, o.CreatedAt)
	if err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func (r *Repository) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.Occurrence, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT id, tenant_id, code, title, description, severity, category, status, vehicle_id, driver_id,
		       reported_at, final_report, closed_at, created_by, updated_by, created_at, updated_at
		FROM occurrences
		WHERE tenant_id = $1 AND id = $2
	`, tenantID, id)
	return scanOccurrence(row)
}

func (r *Repository) CountByTenantYear(ctx context.Context, tenantID uuid.UUID, year int) (int64, error) {
	var count int64
	err := r.pool.QueryRow(ctx, `
		SELECT COUNT(*)::bigint
		FROM occurrences
		WHERE tenant_id = $1 AND EXTRACT(YEAR FROM reported_at) = $2
	`, tenantID, year).Scan(&count)
	return count, err
}

func (r *Repository) List(ctx context.Context, tenantID uuid.UUID, filter domain.ListFilter) ([]domain.Occurrence, int64, error) {
	page := filter.Page
	if page < 1 {
		page = 1
	}
	perPage := filter.PerPage
	if perPage < 1 {
		perPage = 25
	}
	if perPage > 100 {
		perPage = 100
	}
	offset := (page - 1) * perPage

	clauses := []string{"tenant_id = $1"}
	args := []any{tenantID}
	pos := 2

	if filter.Status != nil {
		clauses = append(clauses, fmt.Sprintf("status = $%d", pos))
		args = append(args, string(*filter.Status))
		pos++
	}
	if filter.Severity != nil {
		clauses = append(clauses, fmt.Sprintf("severity = $%d", pos))
		args = append(args, string(*filter.Severity))
		pos++
	}
	if q := strings.TrimSpace(filter.Query); q != "" {
		clauses = append(clauses, fmt.Sprintf("(title ILIKE $%d OR description ILIKE $%d OR code ILIKE $%d)", pos, pos, pos))
		args = append(args, "%"+q+"%")
		pos++
	}
	where := strings.Join(clauses, " AND ")

	var total int64
	if err := r.pool.QueryRow(ctx, "SELECT COUNT(*)::bigint FROM occurrences WHERE "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	listSQL := fmt.Sprintf(`
		SELECT id, tenant_id, code, title, description, severity, category, status, vehicle_id, driver_id,
		       reported_at, final_report, closed_at, created_by, updated_by, created_at, updated_at
		FROM occurrences
		WHERE %s
		ORDER BY reported_at DESC, created_at DESC
		LIMIT $%d OFFSET $%d
	`, where, pos, pos+1)
	args = append(args, perPage, offset)
	rows, err := r.pool.Query(ctx, listSQL, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]domain.Occurrence, 0)
	for rows.Next() {
		item, err := scanOccurrence(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *item)
	}
	return out, total, rows.Err()
}

func (r *Repository) UpdateOpen(ctx context.Context, o *domain.Occurrence) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE occurrences
		SET title = $3,
		    description = $4,
		    severity = $5,
		    category = $6,
		    vehicle_id = $7,
		    driver_id = $8,
		    updated_by = $9,
		    updated_at = $10
		WHERE tenant_id = $1 AND id = $2 AND status = 'open'
	`, o.TenantID, o.ID, o.Title, o.Description, string(o.Severity), o.Category, o.VehicleID, o.DriverID, o.UpdatedBy, o.UpdatedAt)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrOccurrenceNotOpen
	}
	return nil
}

func (r *Repository) ChangeStatus(ctx context.Context, tenantID, id uuid.UUID, to domain.Status, reason *string, changedBy uuid.UUID, changedAt time.Time) (*domain.Occurrence, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	curr, err := scanOccurrence(tx.QueryRow(ctx, `
		SELECT id, tenant_id, code, title, description, severity, category, status, vehicle_id, driver_id,
		       reported_at, final_report, closed_at, created_by, updated_by, created_at, updated_at
		FROM occurrences
		WHERE tenant_id = $1 AND id = $2
		FOR UPDATE
	`, tenantID, id))
	if err != nil {
		return nil, err
	}
	if !domain.CanTransition(curr.Status, to) {
		return nil, domain.ErrInvalidTransition
	}
	var closedAt *time.Time
	if to == domain.StatusClosed {
		ct := changedAt
		closedAt = &ct
	}

	_, err = tx.Exec(ctx, `
		UPDATE occurrences
		SET status = $3,
		    closed_at = COALESCE($4, closed_at),
		    updated_by = $5,
		    updated_at = $6
		WHERE tenant_id = $1 AND id = $2
	`, tenantID, id, string(to), closedAt, changedBy, changedAt)
	if err != nil {
		return nil, err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO occurrence_status_changes
			(id, tenant_id, occurrence_id, from_status, to_status, reason, changed_by, changed_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
	`, uuid.New(), tenantID, id, string(curr.Status), string(to), reason, changedBy, changedAt)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.GetByID(ctx, tenantID, id)
}

func (r *Repository) Close(ctx context.Context, tenantID, id uuid.UUID, finalReport string, changedBy uuid.UUID, closedAt time.Time) (*domain.Occurrence, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	curr, err := scanOccurrence(tx.QueryRow(ctx, `
		SELECT id, tenant_id, code, title, description, severity, category, status, vehicle_id, driver_id,
		       reported_at, final_report, closed_at, created_by, updated_by, created_at, updated_at
		FROM occurrences
		WHERE tenant_id = $1 AND id = $2
		FOR UPDATE
	`, tenantID, id))
	if err != nil {
		return nil, err
	}
	if curr.Status == domain.StatusClosed {
		return nil, domain.ErrOccurrenceClosed
	}

	_, err = tx.Exec(ctx, `
		UPDATE occurrences
		SET status = 'closed',
		    final_report = $3,
		    closed_at = $4,
		    updated_by = $5,
		    updated_at = $4
		WHERE tenant_id = $1 AND id = $2
	`, tenantID, id, finalReport, closedAt, changedBy)
	if err != nil {
		return nil, err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO occurrence_status_changes
			(id, tenant_id, occurrence_id, from_status, to_status, reason, changed_by, changed_at)
		VALUES ($1,$2,$3,$4,'closed',$5,$6,$7)
	`, uuid.New(), tenantID, id, string(curr.Status), "closed by final report", changedBy, closedAt)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.GetByID(ctx, tenantID, id)
}

func (r *Repository) AddEvidence(ctx context.Context, e *domain.OccurrenceEvidence) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO occurrence_evidences
			(id, tenant_id, occurrence_id, kind, title, description, s3_key, url, uploaded_by, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
	`, e.ID, e.TenantID, e.OccurrenceID, e.Kind, e.Title, e.Description, e.S3Key, e.URL, e.UploadedBy, e.CreatedAt)
	return err
}

func (r *Repository) ListEvidences(ctx context.Context, tenantID, occurrenceID uuid.UUID) ([]domain.OccurrenceEvidence, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, tenant_id, occurrence_id, kind, title, description, s3_key, url, uploaded_by, created_at
		FROM occurrence_evidences
		WHERE tenant_id = $1 AND occurrence_id = $2
		ORDER BY created_at DESC
	`, tenantID, occurrenceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.OccurrenceEvidence, 0)
	for rows.Next() {
		var e domain.OccurrenceEvidence
		if err := rows.Scan(&e.ID, &e.TenantID, &e.OccurrenceID, &e.Kind, &e.Title, &e.Description, &e.S3Key, &e.URL, &e.UploadedBy, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (r *Repository) GetFinancialSummary(ctx context.Context, tenantID, occurrenceID uuid.UUID) (domain.FinancialSummary, error) {
	var s domain.FinancialSummary
	rows, err := r.pool.Query(ctx, `
		SELECT event_type, COALESCE(SUM(amount), 0)::double precision
		FROM operational_cost_events
		WHERE tenant_id = $1
		  AND payload->>'occurrence_id' = $2
		GROUP BY event_type
	`, tenantID, occurrenceID.String())
	if err != nil {
		return s, err
	}
	defer rows.Close()
	for rows.Next() {
		var eventType string
		var amount float64
		if err := rows.Scan(&eventType, &amount); err != nil {
			return s, err
		}
		s.TotalCost += amount
		switch eventType {
		case "fuel_supply":
			s.FuelCost += amount
		case "maintenance":
			s.MaintenanceCost += amount
		case "fixed_charge":
			s.FixedCost += amount
		case "reversal":
			s.ReversalCost += amount
		case "adjustment":
			s.AdjustmentCost += amount
		}
	}
	return s, rows.Err()
}

func scanOccurrence(row interface{ Scan(dest ...any) error }) (*domain.Occurrence, error) {
	var o domain.Occurrence
	var severity, status string
	err := row.Scan(
		&o.ID, &o.TenantID, &o.Code, &o.Title, &o.Description, &severity, &o.Category, &status, &o.VehicleID, &o.DriverID,
		&o.ReportedAt, &o.FinalReport, &o.ClosedAt, &o.CreatedBy, &o.UpdatedBy, &o.CreatedAt, &o.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrOccurrenceNotFound
		}
		return nil, err
	}
	o.Severity = domain.Severity(severity)
	o.Status = domain.Status(status)
	return &o, nil
}

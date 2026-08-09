// Package infrastructure provides PostgreSQL persistence for the carrier bounded context.
package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/carrier/domain"
)

const pgUniqueViolation = "23505"

const carrierSelectColumns = `
	id, tenant_id, name, legal_name, document, contact_name, phone, email,
	contracted_vehicles, seats_per_vehicle, contract_routes_count, contract_closed_value,
	currency, notes, base_address, base_lat, base_lng, status, created_at, updated_at`

// RepositoryPostgres implements domain.Repository.
type RepositoryPostgres struct {
	db *pgxpool.Pool
}

// NewRepository creates a carrier RepositoryPostgres.
func NewRepository(db *pgxpool.Pool) *RepositoryPostgres {
	return &RepositoryPostgres{db: db}
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation
}

// Create inserts a new carrier.
func (r *RepositoryPostgres) Create(ctx context.Context, c *domain.Carrier) error {
	const q = `
		INSERT INTO carriers (
			id, tenant_id, name, legal_name, document, contact_name, phone, email,
			contracted_vehicles, seats_per_vehicle, contract_routes_count,
			contract_closed_value, currency, notes, base_address, base_lat, base_lng, status
		) VALUES (
			$1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18
		)
		RETURNING created_at, updated_at`
	err := r.db.QueryRow(ctx, q,
		c.ID, c.TenantID, c.Name, c.LegalName, c.Document, c.ContactName, c.Phone, c.Email,
		c.ContractedVehicles, c.SeatsPerVehicle, c.ContractRoutesCount,
		c.ContractClosedValue, c.Currency, c.Notes, c.BaseAddress, c.BaseLat, c.BaseLng, string(c.Status),
	).Scan(&c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return &domain.DuplicateCarrierDocumentError{Document: c.Document}
		}
		return err
	}
	return nil
}

// GetByID returns a carrier by tenant and id.
func (r *RepositoryPostgres) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.Carrier, error) {
	const q = `SELECT` + carrierSelectColumns + ` FROM carriers WHERE tenant_id = $1 AND id = $2`
	return scanCarrierRow(r.db.QueryRow(ctx, q, tenantID, id))
}

// List returns paginated carriers.
func (r *RepositoryPostgres) List(ctx context.Context, filter domain.CarrierFilter) ([]domain.Carrier, int, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	page := filter.Page
	if page < 1 {
		page = 1
	}
	offset := (page - 1) * limit

	args := []any{filter.TenantID}
	wheres := "tenant_id = $1"
	argPos := 2

	if filter.Status != nil {
		wheres += fmt.Sprintf(" AND status = $%d", argPos)
		args = append(args, string(*filter.Status))
		argPos++
	}
	q := strings.TrimSpace(filter.Search)
	if q != "" {
		pat := "%" + q + "%"
		wheres += fmt.Sprintf(` AND (
			name ILIKE $%d OR legal_name ILIKE $%d OR document ILIKE $%d OR contact_name ILIKE $%d
		)`, argPos, argPos, argPos, argPos)
		args = append(args, pat)
		argPos++
	}

	countQ := "SELECT COUNT(*)::int FROM carriers WHERE " + wheres
	var total int
	if err := r.db.QueryRow(ctx, countQ, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	listQ := `SELECT` + carrierSelectColumns + `
		FROM carriers WHERE ` + wheres + `
		ORDER BY created_at DESC, id DESC
		LIMIT $` + fmt.Sprint(argPos) + ` OFFSET $` + fmt.Sprint(argPos+1)
	args = append(args, limit, offset)

	rows, err := r.db.Query(ctx, listQ, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []domain.Carrier
	for rows.Next() {
		c, err := scanCarrierRow(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *c)
	}
	return out, total, rows.Err()
}

// Update persists mutable carrier fields (not status).
func (r *RepositoryPostgres) Update(ctx context.Context, c *domain.Carrier) error {
	const q = `
		UPDATE carriers SET
			name = $3,
			legal_name = $4,
			document = $5,
			contact_name = $6,
			phone = $7,
			email = $8,
			contracted_vehicles = $9,
			seats_per_vehicle = $10,
			contract_routes_count = $11,
			contract_closed_value = $12,
			currency = $13,
			notes = $14,
			base_address = $15,
			base_lat = $16,
			base_lng = $17,
			updated_at = now()
		WHERE tenant_id = $1 AND id = $2
		RETURNING updated_at`
	err := r.db.QueryRow(ctx, q,
		c.TenantID, c.ID, c.Name, c.LegalName, c.Document, c.ContactName, c.Phone, c.Email,
		c.ContractedVehicles, c.SeatsPerVehicle, c.ContractRoutesCount,
		c.ContractClosedValue, c.Currency, c.Notes, c.BaseAddress, c.BaseLat, c.BaseLng,
	).Scan(&c.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return &domain.CarrierNotFoundError{}
		}
		if isUniqueViolation(err) {
			return &domain.DuplicateCarrierDocumentError{Document: c.Document}
		}
		return err
	}
	return nil
}

// UpdateStatus sets carriers.status (soft delete via inactive).
func (r *RepositoryPostgres) UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status domain.CarrierStatus) error {
	const q = `UPDATE carriers SET status = $3, updated_at = now() WHERE tenant_id = $1 AND id = $2`
	cmd, err := r.db.Exec(ctx, q, tenantID, id, string(status))
	if err != nil {
		return err
	}
	if cmd.RowsAffected() == 0 {
		return &domain.CarrierNotFoundError{}
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanCarrierRow(row rowScanner) (*domain.Carrier, error) {
	var c domain.Carrier
	var status string
	if err := row.Scan(
		&c.ID, &c.TenantID, &c.Name, &c.LegalName, &c.Document, &c.ContactName, &c.Phone, &c.Email,
		&c.ContractedVehicles, &c.SeatsPerVehicle, &c.ContractRoutesCount, &c.ContractClosedValue,
		&c.Currency, &c.Notes, &c.BaseAddress, &c.BaseLat, &c.BaseLng, &status, &c.CreatedAt, &c.UpdatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, &domain.CarrierNotFoundError{}
		}
		return nil, err
	}
	c.Status = domain.CarrierStatus(status)
	return &c, nil
}

var _ domain.Repository = (*RepositoryPostgres)(nil)

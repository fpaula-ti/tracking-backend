// Package infrastructure provides the PostgreSQL implementation of domain.TenantRepository.
// Queries mirror db/queries/tenant.sql exactly, so migration to sqlc-generated code
// is a drop-in replacement when sqlc is available.
package infrastructure

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/tenant/domain"
)

// pgUniqueViolation is the PostgreSQL error code for unique constraint violation.
const pgUniqueViolation = "23505"

const tenantSelectColumns = `t.id, t.name, t.legal_name, t.document, t.email, t.phone,
	t.slug, t.address_street, t.address_number, t.address_complement, t.address_neighborhood,
	t.address_city, t.address_state, t.address_zip, t.lat::float8, t.lng::float8, t.notes,
	t.status, t.timezone, t.ibge_municipio_id, m.nome, m.uf, t.created_at, t.updated_at`

const tenantFromJoin = `FROM tenants t
	INNER JOIN ibge_municipios m ON m.codigo_ibge = t.ibge_municipio_id`

// TenantRepositoryPostgres implements domain.TenantRepository using pgx.
type TenantRepositoryPostgres struct {
	db *pgxpool.Pool
}

// NewTenantRepository creates a new TenantRepositoryPostgres.
func NewTenantRepository(db *pgxpool.Pool) *TenantRepositoryPostgres {
	return &TenantRepositoryPostgres{db: db}
}

// Create inserts a Tenant and its TenantConfig in a single transaction (RN-01.6).
func (r *TenantRepositoryPostgres) Create(ctx context.Context, t *domain.Tenant, cfg *domain.TenantConfig) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	const insertTenant = `
		INSERT INTO tenants (
			id, name, legal_name, document, email, phone, slug,
			address_street, address_number, address_complement, address_neighborhood,
			address_city, address_state, address_zip, lat, lng, notes,
			status, timezone, ibge_municipio_id
		)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20)
		RETURNING created_at, updated_at`

	err = tx.QueryRow(ctx, insertTenant,
		t.ID, t.Name, t.LegalName, t.Document, t.Email, t.Phone, t.Slug,
		t.AddressStreet, t.AddressNumber, t.AddressComplement, t.AddressNeighborhood,
		t.AddressCity, t.AddressState, t.AddressZip, t.Lat, t.Lng, t.Notes,
		string(t.Status), t.Timezone, t.IbgeMunicipioID,
	).Scan(&t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.ConstraintName == "uq_tenants_slug" {
				return &domain.DuplicateSlugError{Slug: t.Slug}
			}
			return &domain.DuplicateDocumentError{Document: t.Document}
		}
		return err
	}

	const insertConfig = `
		INSERT INTO tenant_configs (id, tenant_id, max_route_duration_min, default_arrival_buffer_min,
		                            min_stop_distance_m, gps_interval_route_s, gps_interval_idle_s)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING updated_at`

	err = tx.QueryRow(ctx, insertConfig,
		cfg.ID, cfg.TenantID,
		cfg.MaxRouteDurationMin, cfg.DefaultArrivalBufferMin,
		cfg.MinStopDistanceM, cfg.GPSIntervalRouteS, cfg.GPSIntervalIdleS,
	).Scan(&cfg.UpdatedAt)
	if err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// GetByID returns the tenant with the given id, or *domain.TenantNotFoundError.
func (r *TenantRepositoryPostgres) GetByID(ctx context.Context, id uuid.UUID) (*domain.Tenant, error) {
	q := `SELECT ` + tenantSelectColumns + ` ` + tenantFromJoin + ` WHERE t.id = $1`

	t, err := scanTenant(r.db.QueryRow(ctx, q, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, &domain.TenantNotFoundError{}
		}
		return nil, err
	}
	return t, nil
}

// GetByDocument returns the tenant with the given CNPJ, or *domain.TenantNotFoundError.
func (r *TenantRepositoryPostgres) GetByDocument(ctx context.Context, document string) (*domain.Tenant, error) {
	q := `SELECT ` + tenantSelectColumns + ` ` + tenantFromJoin + ` WHERE t.document = $1`

	t, err := scanTenant(r.db.QueryRow(ctx, q, document))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, &domain.TenantNotFoundError{}
		}
		return nil, err
	}
	return t, nil
}

// IsNormalizedNameTaken implements domain.TenantRepository.
func (r *TenantRepositoryPostgres) IsNormalizedNameTaken(ctx context.Context, name string, excludeID *uuid.UUID) (bool, error) {
	const q = `
		SELECT EXISTS (
			SELECT 1 FROM tenants
			WHERE lower(btrim(name)) = lower(btrim($1))
			  AND ($2::uuid IS NULL OR id <> $2)
		)`
	var taken bool
	if err := r.db.QueryRow(ctx, q, name, excludeID).Scan(&taken); err != nil {
		return false, err
	}
	return taken, nil
}

// IsNormalizedLegalNameTaken implements domain.TenantRepository.
func (r *TenantRepositoryPostgres) IsNormalizedLegalNameTaken(ctx context.Context, legalName string, excludeID *uuid.UUID) (bool, error) {
	const q = `
		SELECT EXISTS (
			SELECT 1 FROM tenants
			WHERE lower(btrim(legal_name)) = lower(btrim($1))
			  AND ($2::uuid IS NULL OR id <> $2)
		)`
	var taken bool
	if err := r.db.QueryRow(ctx, q, legalName, excludeID).Scan(&taken); err != nil {
		return false, err
	}
	return taken, nil
}

// IsSlugTaken implements domain.TenantRepository.
func (r *TenantRepositoryPostgres) IsSlugTaken(ctx context.Context, slug string, excludeID *uuid.UUID) (bool, error) {
	const q = `
		SELECT EXISTS (
			SELECT 1 FROM tenants
			WHERE slug = $1
			  AND ($2::uuid IS NULL OR id <> $2)
		)`
	var taken bool
	if err := r.db.QueryRow(ctx, q, slug, excludeID).Scan(&taken); err != nil {
		return false, err
	}
	return taken, nil
}

// List returns a filtered, paginated slice of tenants plus the total count.
func (r *TenantRepositoryPostgres) List(ctx context.Context, f domain.TenantFilter) ([]domain.Tenant, int, error) {
	var statusVal *string
	if f.Status != nil {
		s := string(*f.Status)
		statusVal = &s
	}

	limit := f.Limit
	if limit <= 0 {
		limit = 25
	}
	offset := (f.Page - 1) * limit
	if offset < 0 {
		offset = 0
	}

	q := `SELECT ` + tenantSelectColumns + ` ` + tenantFromJoin + `
		WHERE ($1::varchar IS NULL OR t.status = $1)
		ORDER BY t.created_at DESC
		LIMIT $2 OFFSET $3`

	rows, err := r.db.Query(ctx, q, statusVal, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var tenants []domain.Tenant
	for rows.Next() {
		t, err := scanTenant(rows)
		if err != nil {
			return nil, 0, err
		}
		tenants = append(tenants, *t)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	const countQ = `SELECT COUNT(*) FROM tenants WHERE ($1::varchar IS NULL OR status = $1)`
	var total int
	if err := r.db.QueryRow(ctx, countQ, statusVal).Scan(&total); err != nil {
		return nil, 0, err
	}

	return tenants, total, nil
}

// Update persists editable fields on a tenant (slug is immutable).
func (r *TenantRepositoryPostgres) Update(ctx context.Context, t *domain.Tenant) error {
	const q = `UPDATE tenants
	           SET name=$2, legal_name=$3, email=$4, phone=$5,
	               address_street=$6, address_number=$7, address_complement=$8,
	               address_neighborhood=$9, address_city=$10, address_state=$11,
	               address_zip=$12, lat=$13, lng=$14, notes=$15,
	               timezone=$16, ibge_municipio_id=$17, updated_at=now()
	           WHERE id=$1
	           RETURNING updated_at`

	return r.db.QueryRow(ctx, q,
		t.ID, t.Name, t.LegalName, t.Email, t.Phone,
		t.AddressStreet, t.AddressNumber, t.AddressComplement, t.AddressNeighborhood,
		t.AddressCity, t.AddressState, t.AddressZip, t.Lat, t.Lng, t.Notes,
		t.Timezone, t.IbgeMunicipioID,
	).Scan(&t.UpdatedAt)
}

// UpdateStatus transitions the tenant status and returns the updated record.
func (r *TenantRepositoryPostgres) UpdateStatus(ctx context.Context, id uuid.UUID, status domain.TenantStatus) (*domain.Tenant, error) {
	const q = `
		UPDATE tenants t SET status = $2, updated_at = now()
		FROM ibge_municipios m
		WHERE t.id = $1 AND m.codigo_ibge = t.ibge_municipio_id
		RETURNING ` + tenantSelectColumns

	t, err := scanTenant(r.db.QueryRow(ctx, q, id, string(status)))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, &domain.TenantNotFoundError{}
		}
		return nil, err
	}
	return t, nil
}

// GetConfig returns the operational config for the given tenant.
func (r *TenantRepositoryPostgres) GetConfig(ctx context.Context, tenantID uuid.UUID) (*domain.TenantConfig, error) {
	const q = `SELECT id, tenant_id, max_route_duration_min, default_arrival_buffer_min,
	                  min_stop_distance_m, gps_interval_route_s, gps_interval_idle_s, updated_at
	           FROM tenant_configs WHERE tenant_id=$1`

	var cfg domain.TenantConfig
	err := r.db.QueryRow(ctx, q, tenantID).Scan(
		&cfg.ID, &cfg.TenantID,
		&cfg.MaxRouteDurationMin, &cfg.DefaultArrivalBufferMin,
		&cfg.MinStopDistanceM, &cfg.GPSIntervalRouteS, &cfg.GPSIntervalIdleS,
		&cfg.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, &domain.TenantNotFoundError{}
		}
		return nil, err
	}
	return &cfg, nil
}

// UpdateConfig persists new config values and returns the updated record.
func (r *TenantRepositoryPostgres) UpdateConfig(ctx context.Context, cfg *domain.TenantConfig) error {
	const q = `UPDATE tenant_configs
	           SET max_route_duration_min=$2, default_arrival_buffer_min=$3,
	               min_stop_distance_m=$4, gps_interval_route_s=$5, gps_interval_idle_s=$6,
	               updated_at=now()
	           WHERE tenant_id=$1
	           RETURNING id, updated_at`

	return r.db.QueryRow(ctx, q,
		cfg.TenantID,
		cfg.MaxRouteDurationMin, cfg.DefaultArrivalBufferMin,
		cfg.MinStopDistanceM, cfg.GPSIntervalRouteS, cfg.GPSIntervalIdleS,
	).Scan(&cfg.ID, &cfg.UpdatedAt)
}

// ── Helpers ───────────────────────────────────────────────────

// scanner abstracts pgx.Row and pgx.Rows so scanTenant works for both.
type scanner interface {
	Scan(dest ...any) error
}

func scanTenant(row scanner) (*domain.Tenant, error) {
	var t domain.Tenant
	var status string
	var phone *string
	var addressNumber, addressComplement, addressNeighborhood, addressZip, notes *string
	var createdAt, updatedAt time.Time

	err := row.Scan(
		&t.ID, &t.Name, &t.LegalName, &t.Document,
		&t.Email, &phone, &t.Slug,
		&t.AddressStreet, &addressNumber, &addressComplement, &addressNeighborhood,
		&t.AddressCity, &t.AddressState, &addressZip, &t.Lat, &t.Lng, &notes,
		&status, &t.Timezone,
		&t.IbgeMunicipioID, &t.IbgeMunicipioName, &t.IbgeUF, &createdAt, &updatedAt,
	)
	if err != nil {
		return nil, err
	}

	t.Status = domain.TenantStatus(status)
	t.CreatedAt = createdAt
	t.UpdatedAt = updatedAt
	if phone != nil {
		t.Phone = *phone
	}
	if addressNumber != nil {
		t.AddressNumber = *addressNumber
	}
	if addressComplement != nil {
		t.AddressComplement = *addressComplement
	}
	if addressNeighborhood != nil {
		t.AddressNeighborhood = *addressNeighborhood
	}
	if addressZip != nil {
		t.AddressZip = *addressZip
	}
	if notes != nil {
		t.Notes = *notes
	}

	return &t, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation
}

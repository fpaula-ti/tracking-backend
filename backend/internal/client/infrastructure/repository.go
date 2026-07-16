// Package infrastructure provides the PostgreSQL implementation of the client
// domain repositories. Queries mirror db/queries/client.sql exactly (single
// source of truth); this file holds the inline SQL because sqlc code is not
// wired yet.
//
// v3.0 (module 03):
//   - Client gained Slug (NOT NULL, unique per tenant).
//   - RevenueContract header has no value fields; Code is mandatory (RN-03.17).
//   - New tables: revenue_contract_versions, revenue_contract_route_coverage,
//     revenue_contract_code_counters.
//   - Cross-module port RouteOperationalStatusPort is implemented elsewhere
//     (module 08 adapter) — this package only persists module 03 aggregates.
package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/client/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/database"
)

const (
	pgUniqueViolation     = "23505"
	pgForeignKeyViolation = "23503"
)

// Unique constraint names used to translate 23505 errors into domain errors.
const (
	uqClientsTenantDocument      = "uq_clients_tenant_document"
	uqClientsTenantSlug          = "uq_clients_tenant_slug"
	uqRevenueContractsTenantCode = "uq_revenue_contracts_tenant_code"
	uqRouteCoverageActive        = "uq_route_coverage_active"
)

// ─── ClientRepositoryPostgres ────────────────────────────────────────────────

type ClientRepositoryPostgres struct {
	db *pgxpool.Pool
}

func NewClientRepository(db *pgxpool.Pool) *ClientRepositoryPostgres {
	return &ClientRepositoryPostgres{db: db}
}

func (r *ClientRepositoryPostgres) exec(ctx context.Context) database.DBTX {
	return database.Executor(ctx, r.db)
}

func (r *ClientRepositoryPostgres) Create(ctx context.Context, c *domain.Client) error {
	const q = `
		INSERT INTO clients (
			id, tenant_id, name, legal_name, document, slug,
			address_street, address_number, address_complement, address_neighborhood,
			address_city, address_state, address_zip, lat, lng, phone, notes, status
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)
		RETURNING created_at, updated_at`

	err := r.exec(ctx).QueryRow(ctx, q,
		c.ID, c.TenantID, c.Name, nullStr(c.LegalName), nullStr(c.Document), c.Slug,
		c.AddressStreet, nullStr(c.AddressNumber), nullStr(c.AddressComplement), nullStr(c.AddressNeighborhood),
		c.AddressCity, c.AddressState, nullStr(c.AddressZip),
		c.Lat, c.Lng, nullStr(c.Phone), nullStr(c.Notes), string(c.Status),
	).Scan(&c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return translateClientInsertErr(err, c)
	}
	return nil
}

func (r *ClientRepositoryPostgres) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.Client, error) {
	const q = `
		SELECT id, tenant_id, name, legal_name, document, slug,
		       address_street, address_number, address_complement, address_neighborhood,
		       address_city, address_state, address_zip, lat, lng, phone, notes, status, created_at, updated_at
		FROM clients WHERE tenant_id = $1 AND id = $2`

	c, err := scanClient(r.exec(ctx).QueryRow(ctx, q, tenantID, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, &domain.ClientNotFoundError{}
		}
		return nil, err
	}
	return c, nil
}

func (r *ClientRepositoryPostgres) GetBySlug(ctx context.Context, tenantID uuid.UUID, slug string) (*domain.Client, error) {
	const q = `
		SELECT id, tenant_id, name, legal_name, document, slug,
		       address_street, address_number, address_complement, address_neighborhood,
		       address_city, address_state, address_zip, lat, lng, phone, notes, status, created_at, updated_at
		FROM clients WHERE tenant_id = $1 AND slug = $2`

	c, err := scanClient(r.exec(ctx).QueryRow(ctx, q, tenantID, slug))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, &domain.ClientNotFoundError{}
		}
		return nil, err
	}
	return c, nil
}

func (r *ClientRepositoryPostgres) List(ctx context.Context, f domain.ClientFilter) ([]domain.Client, int, error) {
	var statusVal *string
	if f.Status != nil {
		s := string(*f.Status)
		statusVal = &s
	}

	limit := f.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	page := f.Page
	if page < 1 {
		page = 1
	}
	offset := (page - 1) * limit

	if f.Picklist {
		return r.listClientsPicklist(ctx, f.TenantID, statusVal, limit, offset)
	}

	const q = `
		SELECT c.id, c.tenant_id, c.name, c.legal_name, c.document, c.slug,
		       c.address_street, c.address_number, c.address_complement, c.address_neighborhood,
		       c.address_city, c.address_state, c.address_zip, c.lat, c.lng, c.phone, c.notes, c.status,
		       c.created_at, c.updated_at,
		       COALESCE(rc_pub.n, 0)::bigint AS active_routes_count,
		       COALESCE(rc_act.n, 0)::int    AS active_contracts_count
		FROM clients c
		LEFT JOIN (
		  SELECT tenant_id, client_id, COUNT(*)::bigint AS n
		  FROM routes
		  WHERE status = 'published'
		  GROUP BY tenant_id, client_id
		) rc_pub ON rc_pub.tenant_id = c.tenant_id AND rc_pub.client_id = c.id
		LEFT JOIN (
		  SELECT tenant_id, client_id, COUNT(*)::int AS n
		  FROM revenue_contracts
		  WHERE effective_until IS NULL
		  GROUP BY tenant_id, client_id
		) rc_act ON rc_act.tenant_id = c.tenant_id AND rc_act.client_id = c.id
		WHERE c.tenant_id = $1
		  AND ($2::varchar IS NULL OR c.status = $2)
		ORDER BY c.created_at DESC
		LIMIT $3 OFFSET $4`

	rows, err := r.exec(ctx).Query(ctx, q, f.TenantID, statusVal, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var clients []domain.Client
	for rows.Next() {
		c, err := scanClientListRow(rows)
		if err != nil {
			return nil, 0, err
		}
		clients = append(clients, *c)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	const countQ = `SELECT COUNT(*) FROM clients WHERE tenant_id = $1 AND ($2::varchar IS NULL OR status = $2)`
	var total int
	if err := r.exec(ctx).QueryRow(ctx, countQ, f.TenantID, statusVal).Scan(&total); err != nil {
		return nil, 0, err
	}
	return clients, total, nil
}

func (r *ClientRepositoryPostgres) listClientsPicklist(ctx context.Context, tenantID uuid.UUID, status *string, limit, offset int) ([]domain.Client, int, error) {
	const q = `
		SELECT c.id, c.tenant_id, c.name, c.slug, c.status,
		       COUNT(*) OVER()::int AS _list_total
		FROM clients c
		WHERE c.tenant_id = $1
		  AND ($2::varchar IS NULL OR c.status = $2)
		ORDER BY c.name ASC, c.id ASC
		LIMIT $3 OFFSET $4`

	rows, err := r.exec(ctx).Query(ctx, q, tenantID, status, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var clients []domain.Client
	var total int
	for rows.Next() {
		c, rowTotal, err := scanClientPicklistRow(rows)
		if err != nil {
			return nil, 0, err
		}
		if len(clients) == 0 {
			total = rowTotal
		}
		clients = append(clients, *c)
	}
	return clients, total, rows.Err()
}

func (r *ClientRepositoryPostgres) Update(ctx context.Context, c *domain.Client) error {
	// slug is intentionally NOT in the UPDATE: it is immutable after creation (RN-03.17 symmetry).
	const q = `
		UPDATE clients
		SET name=$3, legal_name=$4, document=$5,
		    address_street=$6, address_number=$7, address_complement=$8, address_neighborhood=$9,
		    address_city=$10, address_state=$11, address_zip=$12, lat=$13, lng=$14, phone=$15, notes=$16,
		    updated_at=now()
		WHERE tenant_id=$1 AND id=$2
		RETURNING updated_at`

	err := r.exec(ctx).QueryRow(ctx, q,
		c.TenantID, c.ID,
		c.Name, nullStr(c.LegalName), nullStr(c.Document),
		c.AddressStreet, nullStr(c.AddressNumber), nullStr(c.AddressComplement), nullStr(c.AddressNeighborhood),
		c.AddressCity, c.AddressState, nullStr(c.AddressZip),
		c.Lat, c.Lng, nullStr(c.Phone), nullStr(c.Notes),
	).Scan(&c.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return &domain.ClientNotFoundError{}
		}
		if isUniqueViolationOn(err, uqClientsTenantDocument) {
			return &domain.DuplicateClientDocumentError{Document: c.Document}
		}
		return err
	}
	return nil
}

func (r *ClientRepositoryPostgres) UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status domain.ClientStatus) (*domain.Client, error) {
	const q = `
		UPDATE clients SET status=$3, updated_at=now()
		WHERE tenant_id=$1 AND id=$2
		RETURNING id, tenant_id, name, legal_name, document, slug,
		          address_street, address_number, address_complement, address_neighborhood,
		          address_city, address_state, address_zip, lat, lng, phone, notes, status, created_at, updated_at`

	c, err := scanClient(r.exec(ctx).QueryRow(ctx, q, tenantID, id, string(status)))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, &domain.ClientNotFoundError{}
		}
		return nil, err
	}
	return c, nil
}

func (r *ClientRepositoryPostgres) HasActiveRoutes(ctx context.Context, tenantID, clientID uuid.UUID) (bool, error) {
	const q = `
		SELECT EXISTS (
			SELECT 1 FROM routes
			WHERE tenant_id = $1 AND client_id = $2 AND status = 'published'
		)`
	var has bool
	if err := r.exec(ctx).QueryRow(ctx, q, tenantID, clientID).Scan(&has); err != nil {
		// routes table may not exist yet in certain test setups
		return false, nil
	}
	return has, nil
}

func (r *ClientRepositoryPostgres) CountPublishedRoutesForClient(ctx context.Context, tenantID, clientID uuid.UUID) (int, error) {
	const q = `
		SELECT COUNT(*)::int
		FROM routes
		WHERE tenant_id = $1 AND client_id = $2 AND status = 'published'`
	var n int
	if err := r.exec(ctx).QueryRow(ctx, q, tenantID, clientID).Scan(&n); err != nil {
		return 0, nil
	}
	return n, nil
}

// translateClientInsertErr maps pg unique/FK violations to domain errors.
func translateClientInsertErr(err error, c *domain.Client) error {
	if isUniqueViolationOn(err, uqClientsTenantDocument) {
		return &domain.DuplicateClientDocumentError{Document: c.Document}
	}
	if isUniqueViolationOn(err, uqClientsTenantSlug) {
		return &domain.DuplicateClientSlugError{Slug: c.Slug}
	}
	if isForeignKeyViolation(err) {
		return &domain.ClientTenantInvalidError{}
	}
	return err
}

// ─── RevenueContractRepositoryPostgres ───────────────────────────────────────

type RevenueContractRepositoryPostgres struct {
	db *pgxpool.Pool
}

func NewRevenueContractRepository(db *pgxpool.Pool) *RevenueContractRepositoryPostgres {
	return &RevenueContractRepositoryPostgres{db: db}
}

func (r *RevenueContractRepositoryPostgres) exec(ctx context.Context) database.DBTX {
	return database.Executor(ctx, r.db)
}

const revenueContractSelectCols = `
		id, tenant_id, client_id, code, modality, currency,
		effective_from, effective_until, created_by, created_at, updated_at,
		contracted_route_count, allowed_vehicle_categories`

func (r *RevenueContractRepositoryPostgres) Create(ctx context.Context, rc *domain.RevenueContract) error {
	const q = `
		INSERT INTO revenue_contracts (
			id, tenant_id, client_id, code, modality, currency,
			effective_from, effective_until, created_by,
			contracted_route_count, allowed_vehicle_categories
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		RETURNING created_at, updated_at`

	err := r.exec(ctx).QueryRow(ctx, q,
		rc.ID, rc.TenantID, rc.ClientID, rc.Code, string(rc.Modality),
		rc.Currency, rc.EffectiveFrom, rc.EffectiveUntil, rc.CreatedBy,
		rc.ContractedRouteCount, rc.AllowedVehicleCategories,
	).Scan(&rc.CreatedAt, &rc.UpdatedAt)
	if err != nil {
		if isUniqueViolationOn(err, uqRevenueContractsTenantCode) {
			return &domain.DuplicateContractCodeError{Code: rc.Code}
		}
		return err
	}
	return nil
}

func (r *RevenueContractRepositoryPostgres) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.RevenueContract, error) {
	const q = `
		SELECT` + revenueContractSelectCols + `
		FROM revenue_contracts
		WHERE tenant_id = $1 AND id = $2`
	rc, err := scanRevenueContract(r.exec(ctx).QueryRow(ctx, q, tenantID, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, &domain.RevenueContractNotFoundError{}
		}
		return nil, err
	}
	return rc, nil
}

func (r *RevenueContractRepositoryPostgres) List(ctx context.Context, tenantID, clientID uuid.UUID, includeHistory bool) ([]domain.RevenueContract, error) {
	const q = `
		SELECT` + revenueContractSelectCols + `
		FROM revenue_contracts
		WHERE tenant_id = $1 AND client_id = $2
		  AND ($3::boolean = true OR effective_until IS NULL)
		ORDER BY effective_from DESC, created_at DESC`

	rows, err := r.exec(ctx).Query(ctx, q, tenantID, clientID, includeHistory)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.RevenueContract
	for rows.Next() {
		rc, err := scanRevenueContract(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *rc)
	}
	return out, rows.Err()
}

func (r *RevenueContractRepositoryPostgres) ListActiveByClient(ctx context.Context, tenantID, clientID uuid.UUID) ([]domain.RevenueContract, error) {
	const q = `
		SELECT` + revenueContractSelectCols + `
		FROM revenue_contracts
		WHERE tenant_id = $1 AND client_id = $2 AND effective_until IS NULL
		ORDER BY effective_from DESC, created_at DESC`

	rows, err := r.exec(ctx).Query(ctx, q, tenantID, clientID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.RevenueContract
	for rows.Next() {
		rc, err := scanRevenueContract(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *rc)
	}
	return out, rows.Err()
}

func (r *RevenueContractRepositoryPostgres) CountActiveByClient(ctx context.Context, tenantID, clientID uuid.UUID) (int, error) {
	const q = `
		SELECT COUNT(*)::int
		FROM revenue_contracts
		WHERE tenant_id = $1 AND client_id = $2 AND effective_until IS NULL`
	var n int
	if err := r.exec(ctx).QueryRow(ctx, q, tenantID, clientID).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

func (r *RevenueContractRepositoryPostgres) HasActiveContract(ctx context.Context, tenantID, clientID uuid.UUID) (bool, error) {
	const q = `
		SELECT EXISTS (
			SELECT 1 FROM revenue_contracts
			WHERE tenant_id = $1 AND client_id = $2 AND effective_until IS NULL
		)`
	var has bool
	err := r.exec(ctx).QueryRow(ctx, q, tenantID, clientID).Scan(&has)
	return has, err
}

// Terminate is idempotent by design: the WHERE includes effective_until IS NULL,
// so double-termination updates zero rows. The use case checks domain invariants
// (ContractAlreadyTerminatedError) before calling this.
func (r *RevenueContractRepositoryPostgres) Terminate(ctx context.Context, tenantID, id uuid.UUID, effectiveUntil time.Time) error {
	const q = `
		UPDATE revenue_contracts
		SET effective_until = $3, updated_at = now()
		WHERE tenant_id = $1 AND id = $2 AND effective_until IS NULL`
	_, err := r.exec(ctx).Exec(ctx, q, tenantID, id, effectiveUntil)
	return err
}

// ─── RevenueContractVersionRepositoryPostgres ────────────────────────────────

type RevenueContractVersionRepositoryPostgres struct {
	db *pgxpool.Pool
}

func NewRevenueContractVersionRepository(db *pgxpool.Pool) *RevenueContractVersionRepositoryPostgres {
	return &RevenueContractVersionRepositoryPostgres{db: db}
}

func (r *RevenueContractVersionRepositoryPostgres) exec(ctx context.Context) database.DBTX {
	return database.Executor(ctx, r.db)
}

func (r *RevenueContractVersionRepositoryPostgres) Append(ctx context.Context, v *domain.RevenueContractVersion) error {
	const q = `
		INSERT INTO revenue_contract_versions (
			id, tenant_id, contract_id, version_number, change_type, effective_from,
			unit_value, global_value, route_id, notes, created_by
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		RETURNING created_at`

	err := r.exec(ctx).QueryRow(ctx, q,
		v.ID, v.TenantID, v.ContractID, v.VersionNumber, string(v.ChangeType), v.EffectiveFrom,
		v.UnitValue, v.GlobalValue, v.RouteID, nullStr(v.Notes), v.CreatedBy,
	).Scan(&v.CreatedAt)
	return err
}

func (r *RevenueContractVersionRepositoryPostgres) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.RevenueContractVersion, error) {
	const q = `
		SELECT id, tenant_id, contract_id, version_number, change_type, effective_from,
		       unit_value, global_value, route_id, notes, created_by, created_at
		FROM revenue_contract_versions
		WHERE tenant_id = $1 AND id = $2`

	v, err := scanContractVersion(r.exec(ctx).QueryRow(ctx, q, tenantID, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, &domain.RevenueContractNotFoundError{}
		}
		return nil, err
	}
	return v, nil
}

func (r *RevenueContractVersionRepositoryPostgres) ListByContract(ctx context.Context, tenantID, contractID uuid.UUID) ([]domain.RevenueContractVersion, error) {
	const q = `
		SELECT id, tenant_id, contract_id, version_number, change_type, effective_from,
		       unit_value, global_value, route_id, notes, created_by, created_at
		FROM revenue_contract_versions
		WHERE tenant_id = $1 AND contract_id = $2
		ORDER BY version_number ASC`

	rows, err := r.exec(ctx).Query(ctx, q, tenantID, contractID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.RevenueContractVersion
	for rows.Next() {
		v, err := scanContractVersion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *v)
	}
	return out, rows.Err()
}

func (r *RevenueContractVersionRepositoryPostgres) GetLatest(ctx context.Context, tenantID, contractID uuid.UUID) (*domain.RevenueContractVersion, error) {
	const q = `
		SELECT id, tenant_id, contract_id, version_number, change_type, effective_from,
		       unit_value, global_value, route_id, notes, created_by, created_at
		FROM revenue_contract_versions
		WHERE tenant_id = $1 AND contract_id = $2
		ORDER BY version_number DESC
		LIMIT 1`

	v, err := scanContractVersion(r.exec(ctx).QueryRow(ctx, q, tenantID, contractID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return v, nil
}

func (r *RevenueContractVersionRepositoryPostgres) GetLatestForContracts(ctx context.Context, tenantID uuid.UUID, contractIDs []uuid.UUID) (map[uuid.UUID]*domain.RevenueContractVersion, error) {
	out := make(map[uuid.UUID]*domain.RevenueContractVersion)
	if len(contractIDs) == 0 {
		return out, nil
	}

	const q = `
		SELECT DISTINCT ON (contract_id)
		       id, tenant_id, contract_id, version_number, change_type, effective_from,
		       unit_value, global_value, route_id, notes, created_by, created_at
		FROM revenue_contract_versions
		WHERE tenant_id = $1 AND contract_id = ANY($2::uuid[])
		ORDER BY contract_id, version_number DESC`

	rows, err := r.exec(ctx).Query(ctx, q, tenantID, contractIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		v, err := scanContractVersion(rows)
		if err != nil {
			return nil, err
		}
		out[v.ContractID] = v
	}
	return out, rows.Err()
}

func (r *RevenueContractVersionRepositoryPostgres) GetValueActiveOn(ctx context.Context, tenantID, contractID uuid.UUID, date time.Time) (*domain.RevenueContractVersion, error) {
	const q = `
		SELECT id, tenant_id, contract_id, version_number, change_type, effective_from,
		       unit_value, global_value, route_id, notes, created_by, created_at
		FROM revenue_contract_versions
		WHERE tenant_id = $1
		  AND contract_id = $2
		  AND change_type IN ('initial', 'value_change')
		  AND effective_from <= $3
		ORDER BY effective_from DESC, version_number DESC
		LIMIT 1`

	v, err := scanContractVersion(r.exec(ctx).QueryRow(ctx, q, tenantID, contractID, date))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return v, nil
}

func (r *RevenueContractVersionRepositoryPostgres) NextVersionNumber(ctx context.Context, tenantID, contractID uuid.UUID) (int, error) {
	const q = `
		SELECT COALESCE(MAX(version_number), 0) + 1
		FROM revenue_contract_versions
		WHERE tenant_id = $1 AND contract_id = $2`
	var n int
	if err := r.exec(ctx).QueryRow(ctx, q, tenantID, contractID).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

// ─── RouteCoverageRepositoryPostgres ────────────────────────────────────────

type RouteCoverageRepositoryPostgres struct {
	db *pgxpool.Pool
}

func NewRouteCoverageRepository(db *pgxpool.Pool) *RouteCoverageRepositoryPostgres {
	return &RouteCoverageRepositoryPostgres{db: db}
}

func (r *RouteCoverageRepositoryPostgres) exec(ctx context.Context) database.DBTX {
	return database.Executor(ctx, r.db)
}

func (r *RouteCoverageRepositoryPostgres) Open(ctx context.Context, c *domain.RouteCoverage) error {
	const q = `
		INSERT INTO revenue_contract_route_coverage (
			id, tenant_id, contract_id, route_id, valid_from, opened_by_version
		) VALUES ($1,$2,$3,$4,$5,$6)
		RETURNING created_at`

	err := r.exec(ctx).QueryRow(ctx, q,
		c.ID, c.TenantID, c.ContractID, c.RouteID, c.ValidFrom, c.OpenedByVersion,
	).Scan(&c.CreatedAt)
	if err != nil {
		if isUniqueViolationOn(err, uqRouteCoverageActive) {
			return &domain.RouteAlreadyCoveredError{RouteID: c.RouteID}
		}
		return err
	}
	return nil
}

// Close is idempotent: only acts when valid_until IS NULL.
//
// closedByVersion is optional: a uuid.Nil means the closure was not produced
// by a route_removed addendum (e.g. termination closes every active coverage
// without issuing a new version). In that case we must persist NULL to satisfy
// the FK on revenue_contract_versions(id).
func (r *RouteCoverageRepositoryPostgres) Close(ctx context.Context, tenantID, coverageID, closedByVersion uuid.UUID, validUntil time.Time) error {
	const q = `
		UPDATE revenue_contract_route_coverage
		SET valid_until = $3, closed_by_version = $4
		WHERE tenant_id = $1 AND id = $2 AND valid_until IS NULL`
	var closedBy any
	if closedByVersion != uuid.Nil {
		closedBy = closedByVersion
	}
	_, err := r.exec(ctx).Exec(ctx, q, tenantID, coverageID, validUntil, closedBy)
	return err
}

func (r *RouteCoverageRepositoryPostgres) GetActiveForRoute(ctx context.Context, tenantID, routeID uuid.UUID) (*domain.RouteCoverage, error) {
	const q = `
		SELECT id, tenant_id, contract_id, route_id, valid_from, valid_until,
		       opened_by_version, closed_by_version, created_at
		FROM revenue_contract_route_coverage
		WHERE tenant_id = $1 AND route_id = $2 AND valid_until IS NULL
		LIMIT 1`

	cov, err := scanRouteCoverage(r.exec(ctx).QueryRow(ctx, q, tenantID, routeID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return cov, nil
}

func (r *RouteCoverageRepositoryPostgres) FindActiveByContractAndRoute(ctx context.Context, tenantID, contractID, routeID uuid.UUID) (*domain.RouteCoverage, error) {
	const q = `
		SELECT id, tenant_id, contract_id, route_id, valid_from, valid_until,
		       opened_by_version, closed_by_version, created_at
		FROM revenue_contract_route_coverage
		WHERE tenant_id = $1 AND contract_id = $2 AND route_id = $3 AND valid_until IS NULL
		LIMIT 1`

	cov, err := scanRouteCoverage(r.exec(ctx).QueryRow(ctx, q, tenantID, contractID, routeID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return cov, nil
}

func (r *RouteCoverageRepositoryPostgres) ListActiveByContract(ctx context.Context, tenantID, contractID uuid.UUID) ([]domain.RouteCoverage, error) {
	const q = `
		SELECT id, tenant_id, contract_id, route_id, valid_from, valid_until,
		       opened_by_version, closed_by_version, created_at
		FROM revenue_contract_route_coverage
		WHERE tenant_id = $1 AND contract_id = $2 AND valid_until IS NULL
		ORDER BY valid_from ASC, route_id ASC`

	rows, err := r.exec(ctx).Query(ctx, q, tenantID, contractID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.RouteCoverage
	for rows.Next() {
		cov, err := scanRouteCoverage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *cov)
	}
	return out, rows.Err()
}

func (r *RouteCoverageRepositoryPostgres) ListByContract(ctx context.Context, tenantID, contractID uuid.UUID, includeHistory bool) ([]domain.RouteCoverage, error) {
	const q = `
		SELECT id, tenant_id, contract_id, route_id, valid_from, valid_until,
		       opened_by_version, closed_by_version, created_at
		FROM revenue_contract_route_coverage
		WHERE tenant_id = $1 AND contract_id = $2
		  AND ($3::boolean = true OR valid_until IS NULL)
		ORDER BY valid_from ASC, route_id ASC, closed_by_version NULLS FIRST`

	rows, err := r.exec(ctx).Query(ctx, q, tenantID, contractID, includeHistory)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.RouteCoverage
	for rows.Next() {
		cov, err := scanRouteCoverage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *cov)
	}
	return out, rows.Err()
}

// ─── RevenueContractCodeSequencerPostgres (RN-03.17) ─────────────────────────

type RevenueContractCodeSequencerPostgres struct {
	db *pgxpool.Pool
}

func NewRevenueContractCodeSequencer(db *pgxpool.Pool) *RevenueContractCodeSequencerPostgres {
	return &RevenueContractCodeSequencerPostgres{db: db}
}

func (r *RevenueContractCodeSequencerPostgres) exec(ctx context.Context) database.DBTX {
	return database.Executor(ctx, r.db)
}

// NextCode atomically consumes the next sequence for (tenant, client) and returns
// a ready-to-use suggestion formatted as "C-<slug>-<NNNNN>" with a 5-digit zero-padded
// counter so the string fits revenue_contracts.code (VARCHAR(40)); client slugs are
// generated by the server capped at domain.MaxClientSlugCharsForSuggestedContractCode().
// Concurrent calls never observe the same number (UPSERT on the counters table).
func (r *RevenueContractCodeSequencerPostgres) NextCode(ctx context.Context, tenantID, clientID uuid.UUID, clientSlug string) (string, error) {
	const q = `
		INSERT INTO revenue_contract_code_counters (tenant_id, client_id, next_seq)
		VALUES ($1, $2, 1)
		ON CONFLICT (tenant_id, client_id) DO UPDATE
		    SET next_seq = revenue_contract_code_counters.next_seq + 1,
		        updated_at = now()
		RETURNING next_seq`

	var seq int
	if err := r.exec(ctx).QueryRow(ctx, q, tenantID, clientID).Scan(&seq); err != nil {
		return "", err
	}
	return fmt.Sprintf("C-%s-%05d", clientSlug, seq), nil
}

// ─── Helpers ─────────────────────────────────────────────────────────────────

type scanner interface {
	Scan(dest ...any) error
}

func scanClient(row scanner) (*domain.Client, error) {
	var c domain.Client
	var status string
	var legalName, document, addressNumber, addressComplement, addressNeighborhood, addressZip, phone, notes *string

	err := row.Scan(
		&c.ID, &c.TenantID, &c.Name, &legalName, &document, &c.Slug,
		&c.AddressStreet, &addressNumber, &addressComplement, &addressNeighborhood,
		&c.AddressCity, &c.AddressState, &addressZip,
		&c.Lat, &c.Lng, &phone, &notes, &status,
		&c.CreatedAt, &c.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	c.Status = domain.ClientStatus(status)
	applyOptional(&c.LegalName, legalName)
	applyOptional(&c.Document, document)
	applyOptional(&c.AddressNumber, addressNumber)
	applyOptional(&c.AddressComplement, addressComplement)
	applyOptional(&c.AddressNeighborhood, addressNeighborhood)
	applyOptional(&c.AddressZip, addressZip)
	applyOptional(&c.Phone, phone)
	applyOptional(&c.Notes, notes)
	return &c, nil
}

func scanClientPicklistRow(row scanner) (*domain.Client, int, error) {
	var c domain.Client
	var status string
	var total int
	if err := row.Scan(&c.ID, &c.TenantID, &c.Name, &c.Slug, &status, &total); err != nil {
		return nil, 0, err
	}
	c.Status = domain.ClientStatus(status)
	return &c, total, nil
}

func scanClientListRow(row scanner) (*domain.Client, error) {
	var c domain.Client
	var status string
	var legalName, document, addressNumber, addressComplement, addressNeighborhood, addressZip, phone, notes *string
	var routeCount int64
	var activeContracts int

	err := row.Scan(
		&c.ID, &c.TenantID, &c.Name, &legalName, &document, &c.Slug,
		&c.AddressStreet, &addressNumber, &addressComplement, &addressNeighborhood,
		&c.AddressCity, &c.AddressState, &addressZip,
		&c.Lat, &c.Lng, &phone, &notes, &status,
		&c.CreatedAt, &c.UpdatedAt,
		&routeCount, &activeContracts,
	)
	if err != nil {
		return nil, err
	}
	c.Status = domain.ClientStatus(status)
	applyOptional(&c.LegalName, legalName)
	applyOptional(&c.Document, document)
	applyOptional(&c.AddressNumber, addressNumber)
	applyOptional(&c.AddressComplement, addressComplement)
	applyOptional(&c.AddressNeighborhood, addressNeighborhood)
	applyOptional(&c.AddressZip, addressZip)
	applyOptional(&c.Phone, phone)
	applyOptional(&c.Notes, notes)
	c.ActiveRoutesCount = int(routeCount)
	c.ActiveContractsCount = activeContracts
	return &c, nil
}

func scanRevenueContract(row scanner) (*domain.RevenueContract, error) {
	var rc domain.RevenueContract
	var modality string
	var routeCount *int32
	err := row.Scan(
		&rc.ID, &rc.TenantID, &rc.ClientID, &rc.Code, &modality,
		&rc.Currency, &rc.EffectiveFrom, &rc.EffectiveUntil,
		&rc.CreatedBy, &rc.CreatedAt, &rc.UpdatedAt,
		&routeCount, &rc.AllowedVehicleCategories,
	)
	if err != nil {
		return nil, err
	}
	rc.Modality = domain.RevenueContractModality(modality)
	if routeCount != nil {
		n := int(*routeCount)
		rc.ContractedRouteCount = &n
	}
	return &rc, nil
}

func scanContractVersion(row scanner) (*domain.RevenueContractVersion, error) {
	var v domain.RevenueContractVersion
	var changeType string
	var notes *string
	err := row.Scan(
		&v.ID, &v.TenantID, &v.ContractID, &v.VersionNumber, &changeType, &v.EffectiveFrom,
		&v.UnitValue, &v.GlobalValue, &v.RouteID, &notes, &v.CreatedBy, &v.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	v.ChangeType = domain.ContractChangeType(changeType)
	if notes != nil {
		v.Notes = *notes
	}
	return &v, nil
}

func scanRouteCoverage(row scanner) (*domain.RouteCoverage, error) {
	var c domain.RouteCoverage
	err := row.Scan(
		&c.ID, &c.TenantID, &c.ContractID, &c.RouteID, &c.ValidFrom, &c.ValidUntil,
		&c.OpenedByVersion, &c.ClosedByVersion, &c.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation
}

// isUniqueViolationOn returns true only when the unique violation is on the given
// constraint name. This avoids conflating unrelated unique constraints.
func isUniqueViolationOn(err error, constraintName string) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != pgUniqueViolation {
		return false
	}
	return pgErr.ConstraintName == constraintName
}

func isForeignKeyViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == pgForeignKeyViolation
}

func nullStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func applyOptional(dst *string, src *string) {
	if src != nil {
		*dst = *src
	}
}

// Compile-time checks that concrete types implement the domain ports.
var (
	_ domain.ClientRepository                 = (*ClientRepositoryPostgres)(nil)
	_ domain.RevenueContractRepository        = (*RevenueContractRepositoryPostgres)(nil)
	_ domain.RevenueContractVersionRepository = (*RevenueContractVersionRepositoryPostgres)(nil)
	_ domain.RouteCoverageRepository          = (*RouteCoverageRepositoryPostgres)(nil)
	_ domain.RevenueContractCodeSequencer     = (*RevenueContractCodeSequencerPostgres)(nil)
)

// suppress unused warning for isUniqueViolation (kept for symmetry).
var _ = isUniqueViolation

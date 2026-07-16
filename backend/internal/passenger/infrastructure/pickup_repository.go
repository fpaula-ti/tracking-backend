package infrastructure

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

// PickupPointRepositoryPostgres implements domain.PickupPointRepository.
type PickupPointRepositoryPostgres struct {
	db *pgxpool.Pool
}

func NewPickupPointRepository(db *pgxpool.Pool) *PickupPointRepositoryPostgres {
	return &PickupPointRepositoryPostgres{db: db}
}

func (r *PickupPointRepositoryPostgres) Create(ctx context.Context, pp *domain.PickupPoint) error {
	const q = `
		INSERT INTO pickup_points (
			id, tenant_id, route_id, sequence_order, reference_name, address_description, lat, lng
		) VALUES ($1,$2,$3,$4,$5,$6,$7::numeric,$8::numeric)
		RETURNING created_at, updated_at`
	return r.db.QueryRow(ctx, q,
		pp.ID, pp.TenantID, pp.RouteID, pp.SequenceOrder, pp.ReferenceName, pp.AddressDescription, pp.Lat, pp.Lng,
	).Scan(&pp.CreatedAt, &pp.UpdatedAt)
}

func (r *PickupPointRepositoryPostgres) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.PickupPoint, error) {
	const q = `
		SELECT id, tenant_id, route_id, sequence_order, reference_name, address_description,
		       lat::float8, lng::float8, created_at, updated_at
		FROM pickup_points WHERE tenant_id = $1 AND id = $2`
	return scanPickupRow(r.db.QueryRow(ctx, q, tenantID, id))
}

func scanPickupRow(row rowScanner) (*domain.PickupPoint, error) {
	var pp domain.PickupPoint
	var addr *string
	if err := row.Scan(
		&pp.ID, &pp.TenantID, &pp.RouteID, &pp.SequenceOrder, &pp.ReferenceName, &addr,
		&pp.Lat, &pp.Lng, &pp.CreatedAt, &pp.UpdatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, &domain.PickupPointNotFoundError{}
		}
		return nil, err
	}
	pp.AddressDescription = addr
	return &pp, nil
}

func (r *PickupPointRepositoryPostgres) ListByRoute(ctx context.Context, tenantID, routeID uuid.UUID) ([]domain.PickupPoint, error) {
	const q = `
		SELECT id, tenant_id, route_id, sequence_order, reference_name, address_description,
		       lat::float8, lng::float8, created_at, updated_at
		FROM pickup_points WHERE tenant_id = $1 AND route_id = $2
		ORDER BY sequence_order ASC, id ASC`
	rows, err := r.db.Query(ctx, q, tenantID, routeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.PickupPoint
	for rows.Next() {
		p, err := scanPickupRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

func (r *PickupPointRepositoryPostgres) Update(ctx context.Context, pp *domain.PickupPoint) error {
	const q = `
		UPDATE pickup_points SET
			sequence_order = $3,
			reference_name = $4,
			address_description = $5,
			lat = $6::numeric,
			lng = $7::numeric,
			updated_at = now()
		WHERE tenant_id = $1 AND id = $2
		RETURNING updated_at`
	err := r.db.QueryRow(ctx, q,
		pp.TenantID, pp.ID, pp.SequenceOrder, pp.ReferenceName, pp.AddressDescription, pp.Lat, pp.Lng,
	).Scan(&pp.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return &domain.PickupPointNotFoundError{}
		}
		return err
	}
	return nil
}

func (r *PickupPointRepositoryPostgres) MaxSequenceOrder(ctx context.Context, tenantID, routeID uuid.UUID) (int, error) {
	const q = `SELECT COALESCE(MAX(sequence_order), 0)::int FROM pickup_points WHERE tenant_id = $1 AND route_id = $2`
	var m int
	err := r.db.QueryRow(ctx, q, tenantID, routeID).Scan(&m)
	return m, err
}

func (r *PickupPointRepositoryPostgres) BulkUpdateSequenceOrder(ctx context.Context, updates []domain.SequenceOrderUpdate) error {
	if len(updates) == 0 {
		return nil
	}
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tid := updates[0].TenantID
	rid := updates[0].RouteID
	if _, err := tx.Exec(ctx, `UPDATE pickup_points SET sequence_order = sequence_order + $3, updated_at = now()
		WHERE tenant_id = $1 AND route_id = $2`, tid, rid, pickupSequenceScratchOffset); err != nil {
		return err
	}
	for _, u := range updates {
		if _, err := tx.Exec(ctx, `UPDATE pickup_points SET sequence_order = $3, updated_at = now()
			WHERE tenant_id = $1 AND id = $2`, u.TenantID, u.ID, u.SequenceOrder); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (r *PickupPointRepositoryPostgres) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	const q = `DELETE FROM pickup_points WHERE tenant_id = $1 AND id = $2`
	cmd, err := r.db.Exec(ctx, q, tenantID, id)
	if err != nil {
		return err
	}
	if cmd.RowsAffected() == 0 {
		return &domain.PickupPointNotFoundError{}
	}
	return nil
}

var _ domain.PickupPointRepository = (*PickupPointRepositoryPostgres)(nil)

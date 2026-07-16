package infrastructure

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

// TenantConfigReaderPostgres implements domain.TenantConfigReader.
type TenantConfigReaderPostgres struct{ db *pgxpool.Pool }

func NewTenantConfigReader(db *pgxpool.Pool) *TenantConfigReaderPostgres {
	return &TenantConfigReaderPostgres{db: db}
}

func (r *TenantConfigReaderPostgres) GetMinStopDistanceM(ctx context.Context, tenantID uuid.UUID) (int, error) {
	const q = `SELECT min_stop_distance_m FROM tenant_configs WHERE tenant_id = $1`
	var n int
	if err := r.db.QueryRow(ctx, q, tenantID).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

func (r *TenantConfigReaderPostgres) GetPickupPointSnapMaxM(ctx context.Context, tenantID uuid.UUID) (int, error) {
	const q = `SELECT pickup_point_snap_max_meters FROM tenant_configs WHERE tenant_id = $1`
	var n int
	if err := r.db.QueryRow(ctx, q, tenantID).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

var _ domain.TenantConfigReader = (*TenantConfigReaderPostgres)(nil)

package infrastructure

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/simulation/domain"
)

// StaleDataDetectorPostgres compares snapshots with live entity timestamps (RN-14.10).
type StaleDataDetectorPostgres struct {
	pool *pgxpool.Pool
}

func NewStaleDataDetector(pool *pgxpool.Pool) *StaleDataDetectorPostgres {
	return &StaleDataDetectorPostgres{pool: pool}
}

func (d *StaleDataDetectorPostgres) HasStaleEntities(ctx context.Context, snaps []domain.InputSnapshot) (bool, []uuid.UUID, error) {
	if len(snaps) == 0 {
		return false, nil, nil
	}
	current := make(map[uuid.UUID]time.Time, len(snaps))
	for _, snap := range snaps {
		ts, err := d.getEntityUpdatedAt(ctx, snap.TenantID, snap.EntityType, snap.EntityID)
		if err != nil {
			return false, nil, err
		}
		if ts != nil {
			current[snap.EntityID] = *ts
		}
	}
	stale, ids := domain.DetectStale(snaps, current)
	return stale, ids, nil
}

func (d *StaleDataDetectorPostgres) getEntityUpdatedAt(ctx context.Context, tenantID uuid.UUID, entityType domain.EntityType, entityID uuid.UUID) (*time.Time, error) {
	var table string
	switch entityType {
	case domain.EntityTypeRoute:
		table = "routes"
	case domain.EntityTypePassenger:
		table = "passengers"
	case domain.EntityTypeVehicle:
		table = "vehicles"
	case domain.EntityTypePickupPoint:
		table = "pickup_points"
	default:
		return nil, nil
	}
	q := "SELECT updated_at FROM " + table + " WHERE tenant_id = $1 AND id = $2"
	var ts time.Time
	err := d.pool.QueryRow(ctx, q, tenantID, entityID).Scan(&ts)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &ts, nil
}

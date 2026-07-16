package infrastructure

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	mdomain "github.com/FlavioVilaca/tracking/internal/monitoring/domain"
)

// PostgresPositionCache reads last positions from vehicle_live_position.
type PostgresPositionCache struct {
	Pool *pgxpool.Pool
}

func NewPostgresPositionCache(pool *pgxpool.Pool) *PostgresPositionCache {
	return &PostgresPositionCache{Pool: pool}
}

var _ mdomain.PositionCache = (*PostgresPositionCache)(nil)

// GetLastPositions returns map vehicle_id→position; skips missing rows without error (RN-10.5 partial).
func (c *PostgresPositionCache) GetLastPositions(ctx context.Context, tenantID uuid.UUID, vehicleIDs []uuid.UUID) (map[uuid.UUID]mdomain.LastKnownPosition, error) {
	if c == nil || c.Pool == nil || len(vehicleIDs) == 0 {
		return map[uuid.UUID]mdomain.LastKnownPosition{}, nil
	}

	rows, err := c.Pool.Query(ctx, `
SELECT vehicle_id, lat, lng, recorded_at, speed_kmh, heading, route_execution_id
FROM vehicle_live_position
WHERE tenant_id = $1 AND vehicle_id = ANY($2)
`, tenantID, vehicleIDs)
	if err != nil {
		return nil, fmt.Errorf("query vehicle_live_position: %w", err)
	}
	defer rows.Close()

	out := make(map[uuid.UUID]mdomain.LastKnownPosition)
	for rows.Next() {
		var vid uuid.UUID
		var lat, lng float64
		var recordedAt time.Time
		var speed, heading *float64
		var routeExec *uuid.UUID
		if err := rows.Scan(&vid, &lat, &lng, &recordedAt, &speed, &heading, &routeExec); err != nil {
			return nil, err
		}
		var routeExecStr *string
		if routeExec != nil {
			s := routeExec.String()
			routeExecStr = &s
		}
		out[vid] = mdomain.LastKnownPosition{
			Lat:                 lat,
			Lng:                 lng,
			RecordedAt:          recordedAt.UTC(),
			SpeedKmh:            speed,
			Heading:             heading,
			RouteExecutionIDStr: routeExecStr,
		}
	}
	return out, rows.Err()
}

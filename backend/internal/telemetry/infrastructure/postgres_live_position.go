package infrastructure

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	tdomain "github.com/FlavioVilaca/tracking/internal/telemetry/domain"
)

const upsertLivePositionSQL = `
INSERT INTO vehicle_live_position (
    tenant_id, vehicle_id, journey_id, route_execution_id,
    recorded_at, received_at, lat, lng, accuracy_m, speed_kmh, heading
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
ON CONFLICT (tenant_id, vehicle_id) DO UPDATE SET
    journey_id = EXCLUDED.journey_id,
    route_execution_id = EXCLUDED.route_execution_id,
    recorded_at = EXCLUDED.recorded_at,
    received_at = EXCLUDED.received_at,
    lat = EXCLUDED.lat,
    lng = EXCLUDED.lng,
    accuracy_m = EXCLUDED.accuracy_m,
    speed_kmh = EXCLUDED.speed_kmh,
    heading = EXCLUDED.heading,
    updated_at = now()
WHERE EXCLUDED.recorded_at >= vehicle_live_position.recorded_at + make_interval(secs => $12)
RETURNING vehicle_id`

// PostgresLivePositionStore persists current vehicle GPS via atomic UPSERT (RN-11.7 + last position).
type PostgresLivePositionStore struct {
	Pool *pgxpool.Pool
}

func NewPostgresLivePositionStore(pool *pgxpool.Pool) *PostgresLivePositionStore {
	return &PostgresLivePositionStore{Pool: pool}
}

var _ tdomain.LivePositionStore = (*PostgresLivePositionStore)(nil)

// UpsertIfNewer returns accepted=true when the row was inserted or updated (gap satisfied).
func (s *PostgresLivePositionStore) UpsertIfNewer(
	ctx context.Context,
	tenantID, vehicleID, journeyID uuid.UUID,
	point tdomain.TelemetryPoint,
	receivedAt time.Time,
	minGap time.Duration,
) (bool, error) {
	if s == nil || s.Pool == nil {
		return false, fmt.Errorf("postgres live position store not configured")
	}
	gapSec := minGap.Seconds()
	if gapSec < 0 {
		gapSec = 0
	}

	var routeExec *uuid.UUID
	if point.RouteExecutionID != nil {
		routeExec = point.RouteExecutionID
	}

	var vid uuid.UUID
	err := s.Pool.QueryRow(ctx, upsertLivePositionSQL,
		tenantID, vehicleID, journeyID, routeExec,
		point.RecordedAt.UTC(), receivedAt.UTC(),
		point.Lat, point.Lng,
		point.AccuracyM, point.SpeedKmh, point.Heading,
		gapSec,
	).Scan(&vid)
	if err != nil {
		if err == pgx.ErrNoRows {
			return false, nil
		}
		return false, fmt.Errorf("upsert vehicle_live_position: %w", err)
	}
	return true, nil
}

// Delete removes the live row for a vehicle (after route_end km is frozen).
func (s *PostgresLivePositionStore) Delete(ctx context.Context, tenantID, vehicleID uuid.UUID) error {
	if s == nil || s.Pool == nil {
		return fmt.Errorf("postgres live position store not configured")
	}
	_, err := s.Pool.Exec(ctx, `
DELETE FROM vehicle_live_position
WHERE tenant_id = $1 AND vehicle_id = $2`, tenantID, vehicleID)
	if err != nil {
		return fmt.Errorf("delete vehicle_live_position: %w", err)
	}
	return nil
}

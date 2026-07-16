package infrastructure

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	tdomain "github.com/FlavioVilaca/tracking/internal/telemetry/domain"
)

// PostgresTelemetryTrailStore appends GPS points to vehicle_telemetry_points.
type PostgresTelemetryTrailStore struct {
	Pool *pgxpool.Pool
}

func NewPostgresTelemetryTrailStore(pool *pgxpool.Pool) *PostgresTelemetryTrailStore {
	return &PostgresTelemetryTrailStore{Pool: pool}
}

var _ tdomain.TrailStore = (*PostgresTelemetryTrailStore)(nil)

// AppendBatch inserts all accepted points in a single statement.
func (s *PostgresTelemetryTrailStore) AppendBatch(
	ctx context.Context,
	tenantID, vehicleID, journeyID uuid.UUID,
	points []tdomain.TelemetryPoint,
	receivedAts []time.Time,
) error {
	if len(points) == 0 {
		return nil
	}
	if s == nil || s.Pool == nil {
		return fmt.Errorf("postgres telemetry trail store not configured")
	}
	if len(receivedAts) != len(points) {
		return fmt.Errorf("receivedAts length %d != points length %d", len(receivedAts), len(points))
	}

	const cols = 11
	args := make([]any, 0, len(points)*cols)
	var b strings.Builder
	b.WriteString(`INSERT INTO vehicle_telemetry_points (
    tenant_id, vehicle_id, journey_id, route_execution_id,
    recorded_at, received_at, lat, lng, accuracy_m, speed_kmh, heading
) VALUES `)

	for i, p := range points {
		if i > 0 {
			b.WriteString(", ")
		}
		base := i*cols + 1
		b.WriteString(fmt.Sprintf("($%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d)",
			base, base+1, base+2, base+3, base+4, base+5, base+6, base+7, base+8, base+9, base+10))

		var routeExec *uuid.UUID
		if p.RouteExecutionID != nil {
			routeExec = p.RouteExecutionID
		}
		args = append(args,
			tenantID, vehicleID, journeyID, routeExec,
			p.RecordedAt.UTC(), receivedAts[i].UTC(),
			p.Lat, p.Lng,
			p.AccuracyM, p.SpeedKmh, p.Heading,
		)
	}

	_, err := s.Pool.Exec(ctx, b.String(), args...)
	if err != nil {
		return fmt.Errorf("insert vehicle_telemetry_points: %w", err)
	}
	return nil
}

package infrastructure

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
	tdomain "github.com/FlavioVilaca/tracking/internal/telemetry/domain"
)

// OperationalContextAdapter resolves active journey + vehicle for ingest (RN-11.1/RN-11.6/RN-09.13).
type OperationalContextAdapter struct {
	jr rexecd.JourneyRepository
	xr rexecd.RouteExecutionRepository
}

var (
	_ tdomain.OperationalContextReader = (*OperationalContextAdapter)(nil)
	_ tdomain.ExecutionAffinityChecker = (*OperationalContextAdapter)(nil)
)

func NewOperationalContextAdapter(jr rexecd.JourneyRepository, xr rexecd.RouteExecutionRepository) *OperationalContextAdapter {
	return &OperationalContextAdapter{jr: jr, xr: xr}
}

func (a *OperationalContextAdapter) ResolveOperationalContext(ctx context.Context, tenantID, driverID uuid.UUID) (tdomain.OperationalContext, error) {
	if a == nil || a.jr == nil || a.xr == nil {
		return tdomain.OperationalContext{}, tdomain.ErrTelemetryVehicleUnresolved
	}
	j, err := a.jr.GetActiveForDriver(ctx, tenantID, driverID)
	if err != nil {
		return tdomain.OperationalContext{}, err
	}
	if j == nil {
		return tdomain.OperationalContext{}, tdomain.ErrNoActiveJourney
	}
	ex, err := a.xr.GetInProgressForJourney(ctx, tenantID, j.ID)
	if err != nil {
		return tdomain.OperationalContext{}, err
	}
	if ex != nil && ex.EffectiveDriverID == driverID {
		return tdomain.OperationalContext{
			JourneyID: j.ID,
			VehicleID: ex.EffectiveVehicleID,
			Mode:      tdomain.IngestModeLiveAndTrail,
		}, nil
	}
	latest, err := a.xr.GetLatestForJourney(ctx, tenantID, j.ID)
	if err != nil {
		return tdomain.OperationalContext{}, err
	}
	if latest == nil || latest.EffectiveDriverID != driverID {
		return tdomain.OperationalContext{}, tdomain.ErrTelemetryVehicleUnresolved
	}
	op := tdomain.OperationalContext{
		JourneyID: j.ID,
		VehicleID: latest.EffectiveVehicleID,
		Mode:      tdomain.IngestModeTrailOnly,
	}
	if latest.EndedAt != nil {
		t := latest.EndedAt.UTC()
		op.IgnoreTrailAtOrBefore = &t
	}
	return op, nil
}

func (a *OperationalContextAdapter) ExecutionBelongsToDriverJourney(ctx context.Context, tenantID, driverID, journeyID, routeExecutionID uuid.UUID) bool {
	if a == nil || a.xr == nil {
		return false
	}
	ex, err := a.xr.GetByID(ctx, tenantID, routeExecutionID)
	if err != nil || ex == nil {
		return false
	}
	return ex.JourneyID == journeyID && ex.EffectiveDriverID == driverID
}

// PostgresTrailGapReader reads the latest trail timestamp for rate limiting (RN-11.7 trail-only).
type PostgresTrailGapReader struct {
	Pool *pgxpool.Pool
}

func NewPostgresTrailGapReader(pool *pgxpool.Pool) *PostgresTrailGapReader {
	return &PostgresTrailGapReader{Pool: pool}
}

var _ tdomain.TrailGapReader = (*PostgresTrailGapReader)(nil)

func (r *PostgresTrailGapReader) LastTrailRecordedAt(ctx context.Context, tenantID, vehicleID uuid.UUID) (*time.Time, error) {
	if r == nil || r.Pool == nil {
		return nil, fmt.Errorf("trail gap reader not configured")
	}
	var ts time.Time
	err := r.Pool.QueryRow(ctx, `
SELECT recorded_at FROM vehicle_telemetry_points
WHERE tenant_id = $1 AND vehicle_id = $2
ORDER BY recorded_at DESC
LIMIT 1`, tenantID, vehicleID).Scan(&ts)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("last trail recorded_at: %w", err)
	}
	ts = ts.UTC()
	return &ts, nil
}

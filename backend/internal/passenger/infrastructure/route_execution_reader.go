package infrastructure

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

// PassengerRouteExecutionReaderPostgres implements domain.RouteExecutionReader for M21.
type PassengerRouteExecutionReaderPostgres struct {
	db *pgxpool.Pool
}

func NewPassengerRouteExecutionReader(db *pgxpool.Pool) *PassengerRouteExecutionReaderPostgres {
	return &PassengerRouteExecutionReaderPostgres{db: db}
}

func (r *PassengerRouteExecutionReaderPostgres) OperationalDateForTenant(ctx context.Context, tenantID uuid.UUID) (string, error) {
	const q = `SELECT timezone FROM tenants WHERE id = $1`
	var tz string
	if err := r.db.QueryRow(ctx, q, tenantID).Scan(&tz); err != nil {
		return "", err
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc = time.UTC
	}
	return time.Now().In(loc).Format("2006-01-02"), nil
}

func (r *PassengerRouteExecutionReaderPostgres) GetActiveForRoute(
	ctx context.Context, tenantID, routeID uuid.UUID, operationalDate string,
) (*domain.RouteExecutionSnapshot, error) {
	const q = `
		SELECT id, status, direction, effective_vehicle_id
		FROM route_executions
		WHERE tenant_id = $1
		  AND route_id = $2
		  AND operational_date = $3::date
		  AND status IN ('in_progress', 'interrupted_contingency')
		ORDER BY CASE status WHEN 'in_progress' THEN 0 ELSE 1 END,
		         COALESCE(started_at, created_at) DESC
		LIMIT 1`

	var snap domain.RouteExecutionSnapshot
	err := r.db.QueryRow(ctx, q, tenantID, routeID, operationalDate).Scan(
		&snap.ID, &snap.Status, &snap.Direction, &snap.EffectiveVehicleID,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &snap, nil
}

func (r *PassengerRouteExecutionReaderPostgres) GetPassengerCollectionStatus(
	ctx context.Context, tenantID, routeExecutionID, passengerID uuid.UUID,
) (string, error) {
	const q = `
		SELECT event_type
		FROM execution_events
		WHERE tenant_id = $1
		  AND route_execution_id = $2
		  AND passenger_id = $3
		  AND event_type IN ('passenger_boarded', 'passenger_absent')
		ORDER BY device_occurred_at DESC
		LIMIT 1`

	var eventType string
	err := r.db.QueryRow(ctx, q, tenantID, routeExecutionID, passengerID).Scan(&eventType)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "pending", nil
		}
		return "", err
	}
	switch eventType {
	case "passenger_boarded":
		return "collected", nil
	case "passenger_absent":
		return "absent", nil
	default:
		return "pending", nil
	}
}

var _ domain.RouteExecutionReader = (*PassengerRouteExecutionReaderPostgres)(nil)

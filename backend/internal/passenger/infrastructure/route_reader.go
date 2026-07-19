package infrastructure

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

// RouteReaderPostgres implements domain.RouteReader.
type RouteReaderPostgres struct{ db *pgxpool.Pool }

func NewRouteReader(db *pgxpool.Pool) *RouteReaderPostgres { return &RouteReaderPostgres{db: db} }

func (r *RouteReaderPostgres) GetRoutePickupAnchorContext(ctx context.Context, tenantID, routeID uuid.UUID) (*domain.RoutePickupAnchorContext, error) {
	const q = `
		SELECT r.vehicle_id, t.destination_lat::float8, t.destination_lng::float8, r.encoded_polyline
		FROM routes r
		INNER JOIN tenants t ON t.id = r.tenant_id
		WHERE r.tenant_id = $1 AND r.id = $2`
	var out domain.RoutePickupAnchorContext
	var enc *string
	err := r.db.QueryRow(ctx, q, tenantID, routeID).Scan(
		&out.VehicleID, &out.ClientLat, &out.ClientLng, &enc,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, &domain.RouteNotFoundError{}
		}
		return nil, err
	}
	out.EncodedPolyline = enc
	return &out, nil
}

func (r *RouteReaderPostgres) GetRouteForPassengerValidation(ctx context.Context, tenantID, routeID uuid.UUID) (vehicleID uuid.UUID, err error) {
	ctxData, err := r.GetRoutePickupAnchorContext(ctx, tenantID, routeID)
	if err != nil {
		return uuid.Nil, err
	}
	return ctxData.VehicleID, nil
}

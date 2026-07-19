package infrastructure

import (
	"context"
	"errors"

	"github.com/FlavioVilaca/tracking/internal/dataimport/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type LookupReaderPostgres struct {
	db *pgxpool.Pool
}

func NewLookupReader(db *pgxpool.Pool) *LookupReaderPostgres {
	return &LookupReaderPostgres{db: db}
}

func (r *LookupReaderPostgres) FindCarrierByDocumentDigits(ctx context.Context, tenantID uuid.UUID, documentDigits string) (*domain.CarrierLookup, error) {
	if documentDigits == "" {
		return nil, nil
	}
	const q = `
		SELECT id
		FROM carriers
		WHERE tenant_id = $1
		  AND regexp_replace(COALESCE(document, ''), '[^0-9]', '', 'g') = $2
		LIMIT 1`
	row := r.db.QueryRow(ctx, q, tenantID, documentDigits)
	var out domain.CarrierLookup
	if err := row.Scan(&out.ID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &out, nil
}

func (r *LookupReaderPostgres) FindVehicleByPlateDigits(ctx context.Context, tenantID uuid.UUID, plateDigits string) (*domain.VehicleLookup, error) {
	if plateDigits == "" {
		return nil, nil
	}
		const q = `
		SELECT id, carrier_id, license_plate, passenger_capacity
		FROM vehicles
		WHERE tenant_id = $1
		  AND regexp_replace(COALESCE(license_plate, ''), '[^0-9]', '', 'g') = $2
		LIMIT 1`
	row := r.db.QueryRow(ctx, q, tenantID, plateDigits)
	var out domain.VehicleLookup
	if err := row.Scan(&out.ID, &out.CarrierID, &out.LicensePlate, &out.PassengerCapacity); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &out, nil
}

func (r *LookupReaderPostgres) FindDriverByDocumentDigits(ctx context.Context, tenantID uuid.UUID, documentDigits string) (*domain.DriverLookup, error) {
	if documentDigits == "" {
		return nil, nil
	}
	const q = `
		SELECT id, document
		FROM drivers
		WHERE tenant_id = $1
		  AND regexp_replace(COALESCE(document, ''), '[^0-9]', '', 'g') = $2
		LIMIT 1`
	row := r.db.QueryRow(ctx, q, tenantID, documentDigits)
	var out domain.DriverLookup
	if err := row.Scan(&out.ID, &out.Document); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &out, nil
}

func (r *LookupReaderPostgres) FindPassengerByDocumentDigits(ctx context.Context, tenantID uuid.UUID, documentDigits string) (*domain.PassengerLookup, error) {
	if documentDigits == "" {
		return nil, nil
	}
	const q = `
		SELECT id, route_id, document
		FROM passengers
		WHERE tenant_id = $1
		  AND regexp_replace(COALESCE(document, ''), '[^0-9]', '', 'g') = $2
		LIMIT 1`
	row := r.db.QueryRow(ctx, q, tenantID, documentDigits)
	var out domain.PassengerLookup
	if err := row.Scan(&out.ID, &out.RouteID, &out.Document); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &out, nil
}

func (r *LookupReaderPostgres) FindRouteByCode(ctx context.Context, tenantID uuid.UUID, routeCode string) (*domain.RouteLookup, error) {
	if routeCode == "" {
		return nil, nil
	}
	const q = `
		SELECT id, code
		FROM routes
		WHERE tenant_id = $1 AND code = $2
		LIMIT 1`
	row := r.db.QueryRow(ctx, q, tenantID, routeCode)
	var out domain.RouteLookup
	if err := row.Scan(&out.ID, &out.Code); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &out, nil
}

var _ domain.LookupReader = (*LookupReaderPostgres)(nil)

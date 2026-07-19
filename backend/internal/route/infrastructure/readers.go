package infrastructure

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

// TenantConfigReaderPostgres implements domain.TenantConfigReader.
type TenantConfigReaderPostgres struct{ db *pgxpool.Pool }

func NewTenantConfigReader(db *pgxpool.Pool) *TenantConfigReaderPostgres {
	return &TenantConfigReaderPostgres{db: db}
}

func (r *TenantConfigReaderPostgres) GetConfig(ctx context.Context, tenantID uuid.UUID) (*domain.TenantConfigValues, error) {
	const q = `
		SELECT max_route_duration_min, default_arrival_buffer_min, min_stop_distance_m
		FROM tenant_configs WHERE tenant_id = $1`
	var v domain.TenantConfigValues
	if err := r.db.QueryRow(ctx, q, tenantID).Scan(&v.MaxRouteDurationMin, &v.DefaultArrivalBufferMin, &v.MinStopDistanceM); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		return nil, err
	}
	return &v, nil
}

// VehicleReaderPostgres implements domain.VehicleReader.
type VehicleReaderPostgres struct{ db *pgxpool.Pool }

func NewVehicleReader(db *pgxpool.Pool) *VehicleReaderPostgres { return &VehicleReaderPostgres{db: db} }

func (r *VehicleReaderPostgres) GetVehicleCapacityAndStatus(ctx context.Context, tenantID, id uuid.UUID) (capacity int, status string, err error) {
	capacity, _, status, err = r.GetVehicleCapacityCategoryAndStatus(ctx, tenantID, id)
	return capacity, status, err
}

func (r *VehicleReaderPostgres) GetVehicleCapacityCategoryAndStatus(ctx context.Context, tenantID, id uuid.UUID) (capacity int, category, status string, err error) {
	const q = `
		SELECT passenger_capacity, COALESCE(vehicle_category, ''), status
		FROM vehicles WHERE tenant_id = $1 AND id = $2`
	err = r.db.QueryRow(ctx, q, tenantID, id).Scan(&capacity, &category, &status)
	return capacity, category, status, err
}

func (r *VehicleReaderPostgres) GetVehicleCarrierID(ctx context.Context, tenantID, vehicleID uuid.UUID) (uuid.UUID, error) {
	const q = `SELECT carrier_id FROM vehicles WHERE tenant_id = $1 AND id = $2`
	var carrierID uuid.UUID
	err := r.db.QueryRow(ctx, q, tenantID, vehicleID).Scan(&carrierID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, &domain.CrossTenantReferenceError{Field: "vehicle_id"}
		}
		return uuid.Nil, err
	}
	return carrierID, nil
}

// CarrierReaderPostgres implements domain.CarrierReader.
type CarrierReaderPostgres struct{ db *pgxpool.Pool }

func NewCarrierReader(db *pgxpool.Pool) *CarrierReaderPostgres { return &CarrierReaderPostgres{db: db} }

func (r *CarrierReaderPostgres) GetCarrierNameAndStatus(ctx context.Context, tenantID, carrierID uuid.UUID) (name, status string, err error) {
	const q = `SELECT name, status FROM carriers WHERE tenant_id = $1 AND id = $2`
	err = r.db.QueryRow(ctx, q, tenantID, carrierID).Scan(&name, &status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", &domain.CarrierNotFoundError{}
		}
		return "", "", err
	}
	return name, status, nil
}

func (r *CarrierReaderPostgres) GetCarrierContractRoutesCount(ctx context.Context, tenantID, carrierID uuid.UUID) (int, error) {
	const q = `SELECT contract_routes_count FROM carriers WHERE tenant_id = $1 AND id = $2`
	var n int
	err := r.db.QueryRow(ctx, q, tenantID, carrierID).Scan(&n)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, &domain.CarrierNotFoundError{}
		}
		return 0, err
	}
	return n, nil
}

var _ domain.CarrierReader = (*CarrierReaderPostgres)(nil)

// DriverReaderPostgres implements domain.DriverReader.
type DriverReaderPostgres struct{ db *pgxpool.Pool }

func NewDriverReader(db *pgxpool.Pool) *DriverReaderPostgres { return &DriverReaderPostgres{db: db} }

func (r *DriverReaderPostgres) GetDriverStatus(ctx context.Context, tenantID, id uuid.UUID) (status string, err error) {
	const q = `SELECT status FROM drivers WHERE tenant_id = $1 AND id = $2`
	err = r.db.QueryRow(ctx, q, tenantID, id).Scan(&status)
	if err != nil {
		return "", err
	}
	return status, nil
}

// TenantDestinationReaderPostgres implements domain.TenantDestinationReader.
type TenantDestinationReaderPostgres struct{ db *pgxpool.Pool }

func NewTenantDestinationReader(db *pgxpool.Pool) *TenantDestinationReaderPostgres {
	return &TenantDestinationReaderPostgres{db: db}
}

func (r *TenantDestinationReaderPostgres) GetDestination(ctx context.Context, tenantID uuid.UUID) (lat, lng float64, status string, err error) {
	const q = `SELECT destination_lat::float8, destination_lng::float8, status FROM tenants WHERE id = $1`
	err = r.db.QueryRow(ctx, q, tenantID).Scan(&lat, &lng, &status)
	return lat, lng, status, err
}

func (r *TenantDestinationReaderPostgres) GetSlugAndStatus(ctx context.Context, tenantID uuid.UUID) (slug, status string, err error) {
	const q = `SELECT slug, status FROM tenants WHERE id = $1`
	err = r.db.QueryRow(ctx, q, tenantID).Scan(&slug, &status)
	return slug, status, err
}

// PickupPointReaderPostgres implements domain.PickupPointReader.
type PickupPointReaderPostgres struct{ db *pgxpool.Pool }

func NewPickupPointReader(db *pgxpool.Pool) *PickupPointReaderPostgres {
	return &PickupPointReaderPostgres{db: db}
}

func (r *PickupPointReaderPostgres) ListActiveOrderedByRoute(ctx context.Context, tenantID, routeID uuid.UUID) ([]domain.RoutePickupStop, error) {
	const q = `
		SELECT id, lat::float8, lng::float8
		FROM pickup_points
		WHERE tenant_id = $1 AND route_id = $2
		ORDER BY sequence_order ASC`
	rows, err := r.db.Query(ctx, q, tenantID, routeID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "42P01" {
			return nil, &domain.PickupPointsUnavailableError{}
		}
		return nil, err
	}
	defer rows.Close()
	var out []domain.RoutePickupStop
	for rows.Next() {
		var p domain.RoutePickupStop
		if err := rows.Scan(&p.ID, &p.Lat, &p.Lng); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *PickupPointReaderPostgres) CountPickupPointsByRoute(ctx context.Context, tenantID, routeID uuid.UUID) (int, error) {
	const q = `
		SELECT COUNT(*)::int FROM pickup_points
		WHERE tenant_id = $1 AND route_id = $2`
	var n int
	err := r.db.QueryRow(ctx, q, tenantID, routeID).Scan(&n)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "42P01" {
			return 0, nil
		}
		return 0, err
	}
	return n, nil
}

// PassengerReaderPostgres implements domain.PassengerReader.
type PassengerReaderPostgres struct{ db *pgxpool.Pool }

func NewPassengerReader(db *pgxpool.Pool) *PassengerReaderPostgres {
	return &PassengerReaderPostgres{db: db}
}

func (r *PassengerReaderPostgres) CountActivePassengersForRoute(ctx context.Context, tenantID, routeID uuid.UUID) (int, error) {
	const q = `
		SELECT COUNT(*)::int FROM passengers
		WHERE tenant_id = $1 AND route_id = $2 AND status = 'active'`
	var n int
	err := r.db.QueryRow(ctx, q, tenantID, routeID).Scan(&n)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "42P01" {
			return 0, nil
		}
		return 0, err
	}
	return n, nil
}

func (r *PassengerReaderPostgres) CountActivePassengersForRoutes(ctx context.Context, tenantID uuid.UUID, routeIDs []uuid.UUID) (map[uuid.UUID]int, error) {
	out := make(map[uuid.UUID]int)
	if len(routeIDs) == 0 {
		return out, nil
	}
	const q = `
		SELECT route_id, COUNT(id)::int
		FROM passengers
		WHERE tenant_id = $1 AND route_id = ANY($2::uuid[]) AND status = 'active'
		GROUP BY route_id`
	rows, err := r.db.Query(ctx, q, tenantID, routeIDs)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "42P01" {
			return out, nil
		}
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var routeID uuid.UUID
		var n int
		if err := rows.Scan(&routeID, &n); err != nil {
			return nil, err
		}
		out[routeID] = n
	}
	return out, rows.Err()
}

func (r *PassengerReaderPostgres) CountActivePassengersPerPickupPoint(ctx context.Context, tenantID, routeID uuid.UUID) (map[uuid.UUID]int, error) {
	const q = `
		SELECT pp.id, COUNT(p.id)::int
		FROM pickup_points pp
		LEFT JOIN passengers p ON p.pickup_point_id = pp.id AND p.tenant_id = pp.tenant_id AND p.status = 'active'
		WHERE pp.tenant_id = $1 AND pp.route_id = $2
		GROUP BY pp.id`
	rows, err := r.db.Query(ctx, q, tenantID, routeID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "42P01" {
			return map[uuid.UUID]int{}, nil
		}
		return nil, err
	}
	defer rows.Close()
	out := make(map[uuid.UUID]int)
	for rows.Next() {
		var pid uuid.UUID
		var c int
		if err := rows.Scan(&pid, &c); err != nil {
			return nil, err
		}
		out[pid] = c
	}
	return out, rows.Err()
}

// CountActiveBagPassengersByTenant counts active passengers without pickup (bolsa) for the tenant.
func (r *PassengerReaderPostgres) CountActiveBagPassengersByTenant(ctx context.Context, tenantID uuid.UUID) (int, error) {
	const q = `
		SELECT COUNT(*)::int FROM passengers
		WHERE tenant_id = $1 AND status = 'active' AND route_id IS NULL`
	var n int
	err := r.db.QueryRow(ctx, q, tenantID).Scan(&n)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "42P01" {
			return 0, nil
		}
		return 0, err
	}
	return n, nil
}

// ListActiveBagPassengerIDsByTenant returns bag passenger ids ordered by name for deterministic stub runs.
func (r *PassengerReaderPostgres) ListActiveBagPassengerIDsByTenant(ctx context.Context, tenantID uuid.UUID) ([]uuid.UUID, error) {
	const q = `
		SELECT id FROM passengers
		WHERE tenant_id = $1 AND status = 'active' AND route_id IS NULL
		ORDER BY name ASC, id ASC`
	rows, err := r.db.Query(ctx, q, tenantID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "42P01" {
			return nil, nil
		}
		return nil, err
	}
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// ListMotorEligiblePassengers returns geocoded bag passengers from the given ids.
func (r *PassengerReaderPostgres) ListMotorEligiblePassengers(ctx context.Context, tenantID uuid.UUID, passengerIDs []uuid.UUID) ([]domain.MotorPassenger, error) {
	if len(passengerIDs) == 0 {
		return nil, nil
	}
	const q = `
		SELECT id, residential_lat::float8, residential_lng::float8
		FROM passengers
		WHERE tenant_id = $1 AND status = 'active'
		  AND route_id IS NULL
		  AND geocode_quality = 'ok'
		  AND residential_lat IS NOT NULL AND residential_lng IS NOT NULL
		  AND id = ANY($2::uuid[])
		ORDER BY name ASC, id ASC`
	rows, err := r.db.Query(ctx, q, tenantID, passengerIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.MotorPassenger
	for rows.Next() {
		var m domain.MotorPassenger
		if err := rows.Scan(&m.ID, &m.Lat, &m.Lng); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

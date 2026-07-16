//go:build integration

package application_test

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"

	platformintegrationtest "github.com/FlavioVilaca/tracking/internal/platform/integrationtest"
	"github.com/FlavioVilaca/tracking/internal/passenger/application"
	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
	passengerinfra "github.com/FlavioVilaca/tracking/internal/passenger/infrastructure"
)

var (
	sharedPool        *pgxpool.Pool
	sharedContainer   testcontainers.Container
	tenantCNPJCounter int64
	clientDocCounter  int64
	plateCounter      int32
)

var appMigrations = []string{
	"../../../db/migrations/0001_create_tenants.up.sql",
	"../../../db/migrations/0002_create_auth_tables.up.sql",
	"../../../db/migrations/0003_create_credentials_tables.up.sql",
	"../../../db/migrations/0004_create_device_token_tables.up.sql",
	"../../../db/migrations/0005_create_clients_tables.up.sql",
	"../../../db/migrations/0006_create_vehicles_tables.up.sql",
	"../../../db/migrations/0007_create_drivers_tables.up.sql",
	"../../../db/migrations/0008_create_routes_tables.up.sql",
	"../../../db/migrations/0009_create_pickup_points_passengers.up.sql",
	"../../../db/migrations/0024_route_proposal_bag_osrm.up.sql",
	"../../../db/migrations/0039_passengers_route_id_pickup_lifecycle.up.sql",
}

func TestMain(m *testing.M) {
	ctx := context.Background()

	pool, container, err := platformintegrationtest.StartPostgresContainer(ctx)
	if err != nil {
		log.Printf("skipping passenger application integration tests: %v", err)
		os.Exit(0)
	}
	sharedContainer = container

	if err := platformintegrationtest.ApplyMigrations(ctx, pool, appMigrations); err != nil {
		pool.Close()
		_ = container.Terminate(ctx)
		log.Fatalf("migrations: %v", err)
	}

	sharedPool = pool
	code := m.Run()

	pool.Close()
	_ = container.Terminate(ctx)
	os.Exit(code)
}

func freshTenantCNPJ() string {
	n := atomic.AddInt64(&tenantCNPJCounter, 1)
	return fmt.Sprintf("99%012d", n)
}

func freshClientCNPJ() string {
	n := atomic.AddInt64(&clientDocCounter, 1)
	return fmt.Sprintf("88%012d", n)
}

func freshPlate() string {
	n := atomic.AddInt32(&plateCounter, 1)
	return fmt.Sprintf("APP%04d", n%10000)
}

func setupAppPool(t *testing.T) (*pgxpool.Pool, func()) {
	t.Helper()
	if sharedPool == nil {
		t.Skip("postgres container not available (TestMain skipped)")
	}
	return sharedPool, func() {}
}

func seedAppRoute(t *testing.T, pool *pgxpool.Pool) (tenantID, clientID, routeID uuid.UUID, vehicleID uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	tenantID = uuid.New()
	cnpj := freshTenantCNPJ()
	_, err := pool.Exec(ctx,
		`INSERT INTO tenants (id, name, legal_name, document, email, status, timezone)
		 VALUES ($1,'T','T',$2,$3,'active','America/Sao_Paulo')`,
		tenantID, cnpj, fmt.Sprintf("t%s@test.com", tenantID.String()[:8]),
	)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO tenant_configs (tenant_id, min_stop_distance_m) VALUES ($1, 50)`, tenantID)
	require.NoError(t, err)

	clientID = uuid.New()
	clientDoc := freshClientCNPJ()
	_, err = pool.Exec(ctx,
		`INSERT INTO clients (id, tenant_id, name, legal_name, document, slug, address_street, address_number, address_city, address_state, address_zip, lat, lng, phone, status)
		 VALUES ($1,$2,'C','C',$3,'c-app','Rua','100','City','SP','01310100',-23.5,-46.6,'5511972346639','active')`,
		clientID, tenantID, clientDoc,
	)
	require.NoError(t, err)

	uid := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO users (id, tenant_id, name, email, status) VALUES ($1,$2,'U',$3,'active')`, uid, tenantID, "u@app.com")
	require.NoError(t, err)
	vehicleID = uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO vehicles (id, tenant_id, license_plate, passenger_capacity, status) VALUES ($1,$2,$3,20,'active')`, vehicleID, tenantID, freshPlate())
	require.NoError(t, err)
	did := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO drivers (id, tenant_id, user_id, name, status) VALUES ($1,$2,$3,'D','active')`, did, tenantID, uid)
	require.NoError(t, err)

	routeID = uuid.New()
	ic := "R-" + strings.ReplaceAll(routeID.String(), "-", "")
	_, err = pool.Exec(ctx,
		`INSERT INTO routes (id, tenant_id, client_id, vehicle_id, driver_id, internal_code, code, name, arrival_deadline, status, operational_status)
		 VALUES ($1,$2,$3,$4,$5,$6,'RT-APP','R','08:00:00','draft','inactive')`,
		routeID, tenantID, clientID, vehicleID, did, ic,
	)
	require.NoError(t, err)
	return tenantID, clientID, routeID, vehicleID
}

type appRouteReader struct{ pool *pgxpool.Pool }

func (r appRouteReader) GetRouteForPassengerValidation(ctx context.Context, tenantID, routeID uuid.UUID) (uuid.UUID, uuid.UUID, error) {
	var clientID, vehicleID uuid.UUID
	err := r.pool.QueryRow(ctx, `SELECT client_id, vehicle_id FROM routes WHERE tenant_id = $1 AND id = $2`, tenantID, routeID).Scan(&clientID, &vehicleID)
	if err != nil {
		return uuid.Nil, uuid.Nil, &domain.RouteNotFoundError{}
	}
	return clientID, vehicleID, nil
}

func (r appRouteReader) GetRoutePickupAnchorContext(ctx context.Context, tenantID, routeID uuid.UUID) (*domain.RoutePickupAnchorContext, error) {
	clientID, vehicleID, err := r.GetRouteForPassengerValidation(ctx, tenantID, routeID)
	if err != nil {
		return nil, err
	}
	var lat, lng float64
	_ = r.pool.QueryRow(ctx, `SELECT lat, lng FROM clients c JOIN routes r ON r.client_id = c.id WHERE r.tenant_id = $1 AND r.id = $2`, tenantID, routeID).Scan(&lat, &lng)
	return &domain.RoutePickupAnchorContext{ClientID: clientID, VehicleID: vehicleID, ClientLat: lat, ClientLng: lng}, nil
}

type appVehicleReader struct{ pool *pgxpool.Pool }

func (v appVehicleReader) GetPassengerCapacity(ctx context.Context, tenantID, vehicleID uuid.UUID) (int, error) {
	var cap int
	err := v.pool.QueryRow(ctx, `SELECT passenger_capacity FROM vehicles WHERE tenant_id = $1 AND id = $2`, tenantID, vehicleID).Scan(&cap)
	return cap, err
}

type appTenantCfg struct{ pool *pgxpool.Pool }

func (c appTenantCfg) GetMinStopDistanceM(ctx context.Context, tenantID uuid.UUID) (int, error) {
	var m int
	err := c.pool.QueryRow(ctx, `SELECT min_stop_distance_m FROM tenant_configs WHERE tenant_id = $1`, tenantID).Scan(&m)
	return m, err
}

func (c appTenantCfg) GetPickupPointSnapMaxM(ctx context.Context, tenantID uuid.UUID) (int, error) {
	var m int
	err := c.pool.QueryRow(ctx, `SELECT pickup_point_snap_max_m FROM tenant_configs WHERE tenant_id = $1`, tenantID).Scan(&m)
	if err != nil {
		return 80, nil
	}
	return m, err
}

func TestReorderPickupPoints_Integration(t *testing.T) {
	pool, cleanup := setupAppPool(t)
	defer cleanup()
	ctx := context.Background()
	tenantID, _, routeID, _ := seedAppRoute(t, pool)

	pickupRepo := passengerinfra.NewPickupPointRepository(pool)
	p1 := uuid.New()
	p2 := uuid.New()
	_, err := pool.Exec(ctx,
		`INSERT INTO pickup_points (id, tenant_id, route_id, sequence_order, reference_name, lat, lng) VALUES
		 ($1,$2,$3,1,'P1',-23.55,-46.63), ($4,$2,$3,2,'P2',-23.56,-46.64)`,
		p1, tenantID, routeID, p2,
	)
	require.NoError(t, err)

	uc := application.NewReorderPickupPointsUseCase(pickupRepo, appRouteReader{pool}, appTenantCfg{pool})
	out, err := uc.Execute(ctx, tenantID, routeID, []uuid.UUID{p2, p1})
	require.NoError(t, err)
	require.Len(t, out, 2)
	assert.Equal(t, 1, out[0].SequenceOrder)
	assert.Equal(t, "P2", out[0].ReferenceName)
}

func TestMovePickupPoint_Integration_SameRoute(t *testing.T) {
	pool, cleanup := setupAppPool(t)
	defer cleanup()
	ctx := context.Background()
	tenantID, clientID, routeID, _ := seedAppRoute(t, pool)

	p1 := uuid.New()
	p2 := uuid.New()
	_, err := pool.Exec(ctx,
		`INSERT INTO pickup_points (id, tenant_id, route_id, sequence_order, reference_name, lat, lng) VALUES
		 ($1,$2,$3,1,'P1',-23.55,-46.63), ($4,$2,$3,2,'P2',-23.56,-46.64)`,
		p1, tenantID, routeID, p2,
	)
	require.NoError(t, err)

	uid1 := uuid.New()
	uid2 := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO users (id, tenant_id, name, email, status) VALUES ($1,$2,'U1',$3,'active'),($4,$2,'U2',$5,'active')`,
		uid1, tenantID, "m1@test.com", uid2, "m2@test.com")
	require.NoError(t, err)
	pass1 := uuid.New()
	pass2 := uuid.New()
	_, err = pool.Exec(ctx,
		`INSERT INTO passengers (id, tenant_id, user_id, client_id, route_id, pickup_point_id, name, residential_street, residential_city, residential_state, status) VALUES
		 ($1,$2,$3,$4,$5,$6,'M1','R','C','SP','active'),
		 ($7,$2,$8,$4,$5,$6,'M2','R','C','SP','active')`,
		pass1, tenantID, uid1, clientID, routeID, p1, pass2, uid2,
	)
	require.NoError(t, err)

	passengerRepo := passengerinfra.NewPassengerRepository(pool)
	pickupRepo := passengerinfra.NewPickupPointRepository(pool)
	routeTx := passengerinfra.NewPassengerRouteTx(pool)
	uc := application.NewMovePickupPointUseCase(
		passengerRepo, pickupRepo, appRouteReader{pool}, appVehicleReader{pool}, routeTx,
	)
	out, err := uc.Execute(ctx, tenantID, pass1, p2)
	require.NoError(t, err)
	require.NotNil(t, out.PickupPointID)
	assert.Equal(t, p2, *out.PickupPointID)
}

func TestDeletePickupPoint_Integration_BlocksWhenActive(t *testing.T) {
	pool, cleanup := setupAppPool(t)
	defer cleanup()
	ctx := context.Background()
	tenantID, clientID, routeID, _ := seedAppRoute(t, pool)
	pickupID := uuid.New()
	_, err := pool.Exec(ctx,
		`INSERT INTO pickup_points (id, tenant_id, route_id, sequence_order, reference_name, lat, lng) VALUES ($1,$2,$3,1,'P',-23.55,-46.63)`,
		pickupID, tenantID, routeID,
	)
	require.NoError(t, err)
	uid := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO users (id, tenant_id, name, email, status) VALUES ($1,$2,'U',$3,'active')`, uid, tenantID, "del@test.com")
	require.NoError(t, err)
	_, err = pool.Exec(ctx,
		`INSERT INTO passengers (id, tenant_id, user_id, client_id, route_id, pickup_point_id, name, residential_street, residential_city, residential_state, status)
		 VALUES ($1,$2,$3,$4,$5,$6,'Active','R','C','SP','active')`,
		uuid.New(), tenantID, uid, clientID, routeID, pickupID,
	)
	require.NoError(t, err)

	pickupRepo := passengerinfra.NewPickupPointRepository(pool)
	passengerRepo := passengerinfra.NewPassengerRepository(pool)
	uc := application.NewDeletePickupPointUseCase(pickupRepo, passengerRepo, appRouteReader{pool})
	err = uc.Execute(ctx, tenantID, routeID, pickupID)
	var activeErr *domain.PickupHasActivePassengersError
	require.ErrorAs(t, err, &activeErr)
}

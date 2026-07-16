//go:build integration

package infrastructure_test

import (
	"context"
	"os"
	"testing"

	dataimportdomain "github.com/FlavioVilaca/tracking/internal/dataimport/domain"
	dataimportinfra "github.com/FlavioVilaca/tracking/internal/dataimport/infrastructure"
	platformintegrationtest "github.com/FlavioVilaca/tracking/internal/platform/integrationtest"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

var (
	lookupPool *pgxpool.Pool
)

func TestMain(m *testing.M) {
	ctx := context.Background()
	pool, container, err := platformintegrationtest.StartPostgresContainer(ctx)
	if err != nil {
		os.Exit(0)
	}
	migrations := []string{
		"../../../db/migrations/0001_create_tenants.up.sql",
		"../../../db/migrations/0002_create_auth_tables.up.sql",
		"../../../db/migrations/0005_create_clients_tables.up.sql",
		"../../../db/migrations/0006_create_vehicles_tables.up.sql",
		"../../../db/migrations/0007_create_drivers_tables.up.sql",
		"../../../db/migrations/0008_create_routes_tables.up.sql",
		"../../../db/migrations/0009_create_pickup_points_passengers.up.sql",
	}
	if err := platformintegrationtest.ApplyMigrations(ctx, pool, migrations); err != nil {
		_ = container.Terminate(ctx)
		pool.Close()
		os.Exit(1)
	}
	lookupPool = pool
	code := m.Run()
	pool.Close()
	_ = container.Terminate(ctx)
	os.Exit(code)
}

func seedTenant(t *testing.T, pool *pgxpool.Pool) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := pool.Exec(context.Background(),
		`INSERT INTO tenants (id, name, legal_name, document, email, status, timezone)
		 VALUES ($1,'T','T',$2,$3,'active','America/Sao_Paulo')`,
		id, "88"+id.String()[:10], "t-"+id.String()+"@test.local")
	require.NoError(t, err)
	_, err = pool.Exec(context.Background(), `INSERT INTO tenant_configs (tenant_id) VALUES ($1)`, id)
	require.NoError(t, err)
	return id
}

func TestLookupReader_FindVehicleByPlateDigits(t *testing.T) {
	tenantID := seedTenant(t, lookupPool)
	vehicleID := uuid.New()
	_, err := lookupPool.Exec(context.Background(),
		`INSERT INTO vehicles (id, tenant_id, license_plate, passenger_capacity, status) VALUES ($1,$2,'ABC-1234',20,'active')`,
		vehicleID, tenantID)
	require.NoError(t, err)

	reader := dataimportinfra.NewLookupReader(lookupPool)
	found, err := reader.FindVehicleByPlateDigits(context.Background(), tenantID, "1234")
	require.NoError(t, err)
	require.NotNil(t, found)
	require.Equal(t, vehicleID, found.ID)

	missing, err := reader.FindVehicleByPlateDigits(context.Background(), tenantID, "")
	require.NoError(t, err)
	require.Nil(t, missing)
}

func TestLookupReader_FindDriverByDocumentDigits(t *testing.T) {
	tenantID := seedTenant(t, lookupPool)
	userID := uuid.New()
	_, err := lookupPool.Exec(context.Background(),
		`INSERT INTO users (id, tenant_id, name, email, status) VALUES ($1,$2,'U',$3,'active')`,
		userID, tenantID, "u-"+userID.String()+"@test.local")
	require.NoError(t, err)
	driverID := uuid.New()
	_, err = lookupPool.Exec(context.Background(),
		`INSERT INTO drivers (id, tenant_id, user_id, name, document, status) VALUES ($1,$2,$3,'D','390.533.447-05','active')`,
		driverID, tenantID, userID)
	require.NoError(t, err)

	reader := dataimportinfra.NewLookupReader(lookupPool)
	found, err := reader.FindDriverByDocumentDigits(context.Background(), tenantID, "39053344705")
	require.NoError(t, err)
	require.NotNil(t, found)
	require.Equal(t, driverID, found.ID)
}

func TestLookupReader_FindRouteByCodeAndClient(t *testing.T) {
	tenantID := seedTenant(t, lookupPool)
	clientID := uuid.New()
	_, err := lookupPool.Exec(context.Background(), `
		INSERT INTO clients (id, tenant_id, name, legal_name, document, slug, address_street, address_number, address_city, address_state, address_zip, lat, lng, status)
		VALUES ($1,$2,'C','C','11444777000161','c','R','1','Manaus','AM','69000000',-3.11,-60.02,'active')`,
		clientID, tenantID)
	require.NoError(t, err)
	userID := uuid.New()
	_, err = lookupPool.Exec(context.Background(),
		`INSERT INTO users (id, tenant_id, name, email, status) VALUES ($1,$2,'U',$3,'active')`,
		userID, tenantID, "u-"+userID.String()+"@test.local")
	require.NoError(t, err)
	vehicleID := uuid.New()
	_, err = lookupPool.Exec(context.Background(),
		`INSERT INTO vehicles (id, tenant_id, license_plate, passenger_capacity, status) VALUES ($1,$2,'XYZ-9999',10,'active')`,
		vehicleID, tenantID)
	require.NoError(t, err)
	driverID := uuid.New()
	_, err = lookupPool.Exec(context.Background(),
		`INSERT INTO drivers (id, tenant_id, user_id, name, status) VALUES ($1,$2,$3,'D','active')`,
		driverID, tenantID, userID)
	require.NoError(t, err)
	routeID := uuid.New()
	_, err = lookupPool.Exec(context.Background(),
		`INSERT INTO routes (id, tenant_id, client_id, vehicle_id, driver_id, internal_code, code, name, arrival_deadline, status, operational_status)
		 VALUES ($1,$2,$3,$4,$5,'ic','R-CODE','Rota','08:00','draft','inactive')`,
		routeID, tenantID, clientID, vehicleID, driverID)
	require.NoError(t, err)

	reader := dataimportinfra.NewLookupReader(lookupPool)
	found, err := reader.FindRouteByCodeAndClient(context.Background(), tenantID, clientID, "R-CODE")
	require.NoError(t, err)
	require.NotNil(t, found)
	require.Equal(t, routeID, found.ID)

	empty, err := reader.FindRouteByCodeAndClient(context.Background(), tenantID, clientID, "")
	require.NoError(t, err)
	require.Nil(t, empty)
}

var _ dataimportdomain.LookupReader = (*dataimportinfra.LookupReaderPostgres)(nil)

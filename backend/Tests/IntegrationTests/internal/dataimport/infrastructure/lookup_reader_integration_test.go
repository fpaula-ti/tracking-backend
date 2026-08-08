//go:build integration

package infrastructure_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	dataimportdomain "github.com/FlavioVilaca/tracking/internal/dataimport/domain"
	dataimportinfra "github.com/FlavioVilaca/tracking/internal/dataimport/infrastructure"
	platformintegrationtest "github.com/FlavioVilaca/tracking/internal/platform/integrationtest"
	"github.com/FlavioVilaca/tracking/internal/routeexecution/testfixtures"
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
	if err := platformintegrationtest.ApplyMigrations(ctx, pool, testfixtures.MigrationPathsRelative()); err != nil {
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
	slug := fmt.Sprintf("lkp-%s", id.String()[:8])
	_, err := pool.Exec(context.Background(),
		`INSERT INTO tenants (id, name, legal_name, document, email, slug, destination_address, destination_lat, destination_lng, status, timezone, ibge_municipio_id)
		 VALUES ($1,'T','T',$2,$3,$4,'Av. Paulista, 1000, São Paulo, SP',-23.5505200,-46.6333080,'active','America/Sao_Paulo',3550308)`,
		id, "88"+id.String()[:10], "t-"+id.String()+"@test.local", slug)
	require.NoError(t, err)
	_, err = pool.Exec(context.Background(), `INSERT INTO tenant_configs (tenant_id) VALUES ($1)`, id)
	require.NoError(t, err)
	return id
}

func TestLookupReader_FindCarrierByDocumentDigits(t *testing.T) {
	tenantID := seedTenant(t, lookupPool)
	cnpj := testfixtures.FreshCarrierCNPJ()
	carrierID := testfixtures.SeedCarrier(t, lookupPool, tenantID, "Carrier LKP", cnpj)

	reader := dataimportinfra.NewLookupReader(lookupPool)
	digits := strings.NewReplacer(".", "", "/", "", "-", "").Replace(cnpj)
	found, err := reader.FindCarrierByDocumentDigits(context.Background(), tenantID, digits)
	require.NoError(t, err)
	require.NotNil(t, found)
	require.Equal(t, carrierID, found.ID)

	missing, err := reader.FindCarrierByDocumentDigits(context.Background(), tenantID, "")
	require.NoError(t, err)
	require.Nil(t, missing)
}

func TestLookupReader_FindVehicleByPlateDigits(t *testing.T) {
	tenantID := seedTenant(t, lookupPool)
	vehicleID := testfixtures.SeedVehicle(t, lookupPool, tenantID, "ABC-1234", 20, "active")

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
	email := fmt.Sprintf("driver-%s@test.local", driverID)
	_, err = lookupPool.Exec(context.Background(),
		`INSERT INTO drivers (id, tenant_id, user_id, name, document, email, phone, status) VALUES ($1,$2,$3,'D','390.533.447-05',$4,'5511999999999','active')`,
		driverID, tenantID, userID, email)
	require.NoError(t, err)

	reader := dataimportinfra.NewLookupReader(lookupPool)
	found, err := reader.FindDriverByDocumentDigits(context.Background(), tenantID, "39053344705")
	require.NoError(t, err)
	require.NotNil(t, found)
	require.Equal(t, driverID, found.ID)
}

func TestLookupReader_FindRouteByCode(t *testing.T) {
	tenantID := seedTenant(t, lookupPool)
	userID := uuid.New()
	_, err := lookupPool.Exec(context.Background(),
		`INSERT INTO users (id, tenant_id, name, email, status) VALUES ($1,$2,'U',$3,'active')`,
		userID, tenantID, "u-"+userID.String()+"@test.local")
	require.NoError(t, err)
	vehicleID := testfixtures.SeedVehicle(t, lookupPool, tenantID, "XYZ-9999", 10, "active")
	driverID := uuid.New()
	doc := fmt.Sprintf("%011d", time.Now().UnixNano()%100000000000)
	email := fmt.Sprintf("driver-%s@test.local", driverID)
	_, err = lookupPool.Exec(context.Background(),
		`INSERT INTO drivers (id, tenant_id, user_id, name, document, email, phone, status) VALUES ($1,$2,$3,'D',$4,$5,'5511999999999','active')`,
		driverID, tenantID, userID, doc, email)
	require.NoError(t, err)
	routeID := uuid.New()
	carrierID := testfixtures.VehicleCarrierID(t, lookupPool, tenantID, vehicleID)
	_, err = lookupPool.Exec(context.Background(),
		`INSERT INTO routes (id, tenant_id, carrier_id, vehicle_id, driver_id, internal_code, code, name, arrival_deadline, status, operational_status)
		 VALUES ($1,$2,$3,$4,$5,'ic','R-CODE','Rota','08:00','draft','inactive')`,
		routeID, tenantID, carrierID, vehicleID, driverID)
	require.NoError(t, err)

	reader := dataimportinfra.NewLookupReader(lookupPool)
	found, err := reader.FindRouteByCode(context.Background(), tenantID, "R-CODE")
	require.NoError(t, err)
	require.NotNil(t, found)
	require.Equal(t, routeID, found.ID)

	empty, err := reader.FindRouteByCode(context.Background(), tenantID, "")
	require.NoError(t, err)
	require.Nil(t, empty)
}

var _ dataimportdomain.LookupReader = (*dataimportinfra.LookupReaderPostgres)(nil)

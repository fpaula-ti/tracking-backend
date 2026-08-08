//go:build integration

package infrastructure_test

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	identityinfra "github.com/FlavioVilaca/tracking/internal/identity/infrastructure"
	platformintegrationtest "github.com/FlavioVilaca/tracking/internal/platform/integrationtest"
	"github.com/FlavioVilaca/tracking/internal/routeexecution/testfixtures"
	"github.com/FlavioVilaca/tracking/internal/vehicle/application"
	vehicledomain "github.com/FlavioVilaca/tracking/internal/vehicle/domain"
	vehicleinfra "github.com/FlavioVilaca/tracking/internal/vehicle/infrastructure"
)

var sharedPool *pgxpool.Pool

func TestMain(m *testing.M) {
	ctx := context.Background()
	pool, container, err := platformintegrationtest.StartPostgresContainer(ctx)
	if err != nil {
		m.Run()
		return
	}
	if err := platformintegrationtest.ApplyMigrations(ctx, pool, testfixtures.MigrationPathsRelative()); err != nil {
		pool.Close()
		_ = container.Terminate(ctx)
		panic(err)
	}
	permCache := identityinfra.NewInMemoryPermissionCache(pool)
	_ = permCache.Load(ctx)
	sharedPool = pool
	code := m.Run()
	pool.Close()
	_ = container.Terminate(ctx)
	os.Exit(code)
}

func seedTenant(t *testing.T) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := sharedPool.Exec(context.Background(),
		`INSERT INTO tenants (id, name, legal_name, document, email, slug, destination_address, destination_lat, destination_lng, status, timezone, ibge_municipio_id)
		 VALUES ($1,$2,$2,$3,$4,$5,'Addr',-23.5,-46.6,'active','America/Sao_Paulo',3550308)`,
		id, "T-"+id.String()[:8], testfixtures.FreshCarrierCNPJ(), id.String()+"@t.com", "slug-"+id.String()[:8],
	)
	require.NoError(t, err)
	return id
}

func TestRepository_CreateGetListUpdate(t *testing.T) {
	if sharedPool == nil {
		t.Skip("postgres unavailable")
	}
	tenantID := seedTenant(t)
	carrierID := testfixtures.SeedCarrier(t, sharedPool, tenantID, "Repo Carrier", testfixtures.FreshCarrierCNPJ())
	repo := vehicleinfra.NewRepository(sharedPool)

	v := &vehicledomain.Vehicle{
		ID: uuid.New(), TenantID: tenantID, CarrierID: carrierID,
		LicensePlate: "ABC9999", PassengerCapacity: 30, Status: vehicledomain.VehicleStatusActive,
	}
	require.NoError(t, repo.Create(context.Background(), v))

	got, err := repo.GetByID(context.Background(), tenantID, v.ID)
	require.NoError(t, err)
	assert.Equal(t, carrierID, got.CarrierID)

	list, total, err := repo.List(context.Background(), vehicledomain.VehicleFilter{TenantID: tenantID, Page: 1, Limit: 10})
	require.NoError(t, err)
	assert.GreaterOrEqual(t, total, 1)
	assert.NotEmpty(t, list)

	got.PassengerCapacity = 28
	require.NoError(t, repo.Update(context.Background(), got))
}

func TestRepository_TimelineReader_Empty(t *testing.T) {
	if sharedPool == nil {
		t.Skip("postgres unavailable")
	}
	tenantID := seedTenant(t)
	vehicleID := testfixtures.SeedVehicle(t, sharedPool, tenantID, testfixtures.FreshPlate("TL"), 20, "active")
	reader := vehicleinfra.NewTimelineReader(sharedPool)

	items, total, err := reader.ListVehicleTimeline(context.Background(), tenantID, vehicleID, application.TimelineFilter{Page: 1, PerPage: 10})
	require.NoError(t, err)
	assert.Empty(t, items)
	assert.Equal(t, int64(0), total)

	summary, err := reader.GetVehicleTimelineSummary(context.Background(), tenantID, vehicleID, application.TimelineFilter{})
	require.NoError(t, err)
	assert.Equal(t, 0.0, summary.TotalCost)
}

func TestRepository_UpdateStatusAndCarrierLookup(t *testing.T) {
	if sharedPool == nil {
		t.Skip("postgres unavailable")
	}
	tenantID := seedTenant(t)
	repo := vehicleinfra.NewRepository(sharedPool)
	vehicleID := testfixtures.SeedVehicle(t, sharedPool, tenantID, testfixtures.FreshPlate("ST"), 20, "active")

	require.NoError(t, repo.UpdateStatus(context.Background(), tenantID, vehicleID, vehicledomain.VehicleStatusInactive))
	_, err := repo.GetCarrierInTenant(context.Background(), tenantID, uuid.New())
	require.Error(t, err)
	var cnf *vehicledomain.CarrierNotFoundError
	assert.ErrorAs(t, err, &cnf)
}

func TestRepository_ListWithFilters(t *testing.T) {
	if sharedPool == nil {
		t.Skip("postgres unavailable")
	}
	tenantID := seedTenant(t)
	repo := vehicleinfra.NewRepository(sharedPool)
	plate := testfixtures.FreshPlate("LF")
	testfixtures.SeedVehicle(t, sharedPool, tenantID, plate, 20, "active")

	active := vehicledomain.VehicleStatusActive
	list, total, err := repo.List(context.Background(), vehicledomain.VehicleFilter{
		TenantID: tenantID, Status: &active, Search: plate[3:], Page: 1, Limit: 500,
	})
	require.NoError(t, err)
	assert.GreaterOrEqual(t, total, 1)
	assert.NotEmpty(t, list)
}

func TestRepository_CreateDuplicatePlate(t *testing.T) {
	if sharedPool == nil {
		t.Skip("postgres unavailable")
	}
	tenantID := seedTenant(t)
	carrierID := testfixtures.SeedCarrier(t, sharedPool, tenantID, "Dup Carrier", testfixtures.FreshCarrierCNPJ())
	repo := vehicleinfra.NewRepository(sharedPool)
	v := &vehicledomain.Vehicle{
		ID: uuid.New(), TenantID: tenantID, CarrierID: carrierID,
		LicensePlate: "DUP0001", PassengerCapacity: 10, Status: vehicledomain.VehicleStatusActive,
	}
	require.NoError(t, repo.Create(context.Background(), v))
	err := repo.Create(context.Background(), &vehicledomain.Vehicle{
		ID: uuid.New(), TenantID: tenantID, CarrierID: carrierID,
		LicensePlate: "DUP0001", PassengerCapacity: 10, Status: vehicledomain.VehicleStatusActive,
	})
	require.Error(t, err)
	var dup *vehicledomain.DuplicateLicensePlateError
	assert.ErrorAs(t, err, &dup)
}

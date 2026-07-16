//go:build integration

package infrastructure

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	costd "github.com/FlavioVilaca/tracking/internal/cost/domain"
	"github.com/FlavioVilaca/tracking/internal/routeexecution/testfixtures"
)

func TestRepository_InsertOrGet_List_GetLastOdometer(t *testing.T) {
	pool := requireSharedPool(t)

	tenantID := testfixtures.SeedTenant(t, pool, "RepoCost", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, "REP9001", 20, "active")

	repo := NewRepository(pool)
	ctx := context.Background()
	cid := uuid.New()
	occ := time.Now().UTC().Truncate(time.Millisecond)
	ev := costd.CostEvent{
		ID:            uuid.New(),
		TenantID:      tenantID,
		VehicleID:     vehicleID,
		EventType:     costd.EventFuelSupply,
		OccurredAt:    occ,
		Amount:        "88.50",
		Currency:      "BRL",
		Source:        "web",
		CreatedBy:     userID,
		Payload:       []byte(`{"liters":30,"odometer_km":15000,"total_amount":88.5}`),
		ClientEventID: cid,
	}
	out1, created1, err := repo.InsertOrGet(ctx, ev)
	require.NoError(t, err)
	require.True(t, created1)
	require.NotEqual(t, uuid.Nil, out1.ID)

	ev2 := ev
	ev2.ID = uuid.New()
	out2, created2, err := repo.InsertOrGet(ctx, ev2)
	require.NoError(t, err)
	require.False(t, created2)
	require.Equal(t, out1.ID, out2.ID)

	got, err := repo.GetByID(ctx, tenantID, out1.ID)
	require.NoError(t, err)
	require.Equal(t, out1.ID, got.ID)

	last, err := repo.GetLastFuelOdometerKm(ctx, tenantID, vehicleID)
	require.NoError(t, err)
	require.NotNil(t, last)
	require.InDelta(t, 15000, *last, 0.01)

	list, total, err := repo.List(ctx, tenantID, costd.ListFilter{Page: 1, PerPage: 10})
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, list, 1)

	_, err = repo.GetByID(ctx, tenantID, uuid.New())
	require.ErrorIs(t, err, costd.ErrCostEventNotFound)
}

func TestRepository_ListPagination(t *testing.T) {
	pool := requireSharedPool(t)

	tenantID := testfixtures.SeedTenant(t, pool, "RepoCostPage", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, "REP-PAGE1", 20, "active")
	repo := NewRepository(pool)
	ctx := context.Background()
	occ := time.Now().UTC().Truncate(time.Millisecond)
	for i := 0; i < 3; i++ {
		ev := costd.CostEvent{
			ID:            uuid.New(),
			TenantID:      tenantID,
			VehicleID:     vehicleID,
			EventType:     costd.EventFuelSupply,
			OccurredAt:    occ.Add(time.Duration(i) * time.Minute),
			Amount:        "10.00",
			Currency:      "BRL",
			Source:        "web",
			CreatedBy:     userID,
			Payload:       []byte(`{"liters":1,"odometer_km":1000,"total_amount":10}`),
			ClientEventID: uuid.New(),
		}
		_, created, err := repo.InsertOrGet(ctx, ev)
		require.NoError(t, err)
		require.True(t, created)
	}
	list, total, err := repo.List(ctx, tenantID, costd.ListFilter{Page: 2, PerPage: 1})
	require.NoError(t, err)
	require.Equal(t, int64(3), total)
	require.Len(t, list, 1)
}

func TestRepository_ListPerPageCap(t *testing.T) {
	pool := requireSharedPool(t)

	tenantID := testfixtures.SeedTenant(t, pool, "RepoCostCap", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, "REP-CAP1", 20, "active")
	repo := NewRepository(pool)
	ctx := context.Background()
	ev := costd.CostEvent{
		ID:            uuid.New(),
		TenantID:      tenantID,
		VehicleID:     vehicleID,
		EventType:     costd.EventFuelSupply,
		OccurredAt:    time.Now().UTC(),
		Amount:        "5.00",
		Currency:      "BRL",
		Source:        "web",
		CreatedBy:     userID,
		Payload:       []byte(`{"liters":1,"odometer_km":500,"total_amount":5}`),
		ClientEventID: uuid.New(),
	}
	_, created, err := repo.InsertOrGet(ctx, ev)
	require.NoError(t, err)
	require.True(t, created)

	list, total, err := repo.List(ctx, tenantID, costd.ListFilter{Page: 1, PerPage: 500})
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, list, 1)
}

func TestRepository_GetByClientEventID(t *testing.T) {
	pool := requireSharedPool(t)

	tenantID := testfixtures.SeedTenant(t, pool, "RepoCostCID", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, "REP-CID1", 20, "active")
	repo := NewRepository(pool)
	ctx := context.Background()
	cid := uuid.New()
	ev := costd.CostEvent{
		ID:            uuid.New(),
		TenantID:      tenantID,
		VehicleID:     vehicleID,
		EventType:     costd.EventFuelSupply,
		OccurredAt:    time.Now().UTC().Truncate(time.Millisecond),
		Amount:        "12.00",
		Currency:      "BRL",
		Source:        "web",
		CreatedBy:     userID,
		Payload:       []byte(`{"liters":2,"odometer_km":800,"total_amount":12}`),
		ClientEventID: cid,
	}
	inserted, created, err := repo.InsertOrGet(ctx, ev)
	require.NoError(t, err)
	require.True(t, created)

	got, err := repo.GetByClientEventID(ctx, tenantID, cid)
	require.NoError(t, err)
	require.Equal(t, inserted.ID, got.ID)

	_, err = repo.GetByClientEventID(ctx, tenantID, uuid.New())
	require.ErrorIs(t, err, costd.ErrCostEventNotFound)
}

func TestRepository_GetByID_TenantIsolation(t *testing.T) {
	pool := requireSharedPool(t)

	tenantA := testfixtures.SeedTenant(t, pool, "RepoCostTA", testfixtures.FreshTenantCNPJ())
	userA := testfixtures.SeedUser(t, pool, tenantA)
	vehicleA := testfixtures.SeedVehicle(t, pool, tenantA, "REP-ISO1", 20, "active")
	tenantB := testfixtures.SeedTenant(t, pool, "RepoCostTB", testfixtures.FreshTenantCNPJ())
	repo := NewRepository(pool)
	ctx := context.Background()
	ev := costd.CostEvent{
		ID:            uuid.New(),
		TenantID:      tenantA,
		VehicleID:     vehicleA,
		EventType:     costd.EventMaintenance,
		OccurredAt:    time.Now().UTC(),
		Amount:        "200.00",
		Currency:      "BRL",
		Source:        "web",
		CreatedBy:     userA,
		Payload:       []byte(`{"category":"tires","description":"swap"}`),
		ClientEventID: uuid.New(),
	}
	inserted, created, err := repo.InsertOrGet(ctx, ev)
	require.NoError(t, err)
	require.True(t, created)

	_, err = repo.GetByID(ctx, tenantB, inserted.ID)
	require.ErrorIs(t, err, costd.ErrCostEventNotFound)
}

func TestRepository_GetLastFuelOdometerKm_NoHistory(t *testing.T) {
	pool := requireSharedPool(t)

	tenantID := testfixtures.SeedTenant(t, pool, "RepoCostOdo0", testfixtures.FreshTenantCNPJ())
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, "REP-ODO0", 20, "active")
	repo := NewRepository(pool)
	ctx := context.Background()

	last, err := repo.GetLastFuelOdometerKm(ctx, tenantID, vehicleID)
	require.NoError(t, err)
	require.Nil(t, last)
}

func TestRepository_GetLastFuelOdometerKm_IgnoresMaintenance(t *testing.T) {
	pool := requireSharedPool(t)

	tenantID := testfixtures.SeedTenant(t, pool, "RepoCostOdoM", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, "REP-ODOM", 20, "active")
	repo := NewRepository(pool)
	ctx := context.Background()
	occ := time.Now().UTC().Truncate(time.Millisecond)

	maint := costd.CostEvent{
		ID:            uuid.New(),
		TenantID:      tenantID,
		VehicleID:     vehicleID,
		EventType:     costd.EventMaintenance,
		OccurredAt:    occ,
		Amount:        "300.00",
		Currency:      "BRL",
		Source:        "web",
		CreatedBy:     userID,
		Payload:       []byte(`{"category":"engine","odometer_km":99999}`),
		ClientEventID: uuid.New(),
	}
	_, created, err := repo.InsertOrGet(ctx, maint)
	require.NoError(t, err)
	require.True(t, created)

	last, err := repo.GetLastFuelOdometerKm(ctx, tenantID, vehicleID)
	require.NoError(t, err)
	require.Nil(t, last)

	fuel := costd.CostEvent{
		ID:            uuid.New(),
		TenantID:      tenantID,
		VehicleID:     vehicleID,
		EventType:     costd.EventFuelSupply,
		OccurredAt:    occ.Add(time.Minute),
		Amount:        "50.00",
		Currency:      "BRL",
		Source:        "web",
		CreatedBy:     userID,
		Payload:       []byte(`{"liters":10,"odometer_km":12000,"total_amount":50}`),
		ClientEventID: uuid.New(),
	}
	_, created, err = repo.InsertOrGet(ctx, fuel)
	require.NoError(t, err)
	require.True(t, created)

	last, err = repo.GetLastFuelOdometerKm(ctx, tenantID, vehicleID)
	require.NoError(t, err)
	require.NotNil(t, last)
	require.InDelta(t, 12000, *last, 0.01)
}

func TestRepository_ListFilters(t *testing.T) {
	pool := requireSharedPool(t)

	tenantID := testfixtures.SeedTenant(t, pool, "RepoCostFilt", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	vehicleA := testfixtures.SeedVehicle(t, pool, tenantID, "REP-FA01", 20, "active")
	vehicleB := testfixtures.SeedVehicle(t, pool, tenantID, "REP-FB01", 20, "active")
	repo := NewRepository(pool)
	ctx := context.Background()
	base := time.Now().UTC().Truncate(time.Millisecond)

	seed := func(vehicleID uuid.UUID, et costd.EventType, at time.Time, cid uuid.UUID) {
		t.Helper()
		payload := []byte(`{"liters":1,"odometer_km":1000,"total_amount":10}`)
		if et == costd.EventMaintenance {
			payload = []byte(`{"category":"tires"}`)
		}
		ev := costd.CostEvent{
			ID:            uuid.New(),
			TenantID:      tenantID,
			VehicleID:     vehicleID,
			EventType:     et,
			OccurredAt:    at,
			Amount:        "10.00",
			Currency:      "BRL",
			Source:        "web",
			CreatedBy:     userID,
			Payload:       payload,
			ClientEventID: cid,
		}
		_, created, err := repo.InsertOrGet(ctx, ev)
		require.NoError(t, err)
		require.True(t, created)
	}
	seed(vehicleA, costd.EventFuelSupply, base.Add(-2*time.Hour), uuid.New())
	seed(vehicleA, costd.EventMaintenance, base.Add(-1*time.Hour), uuid.New())
	seed(vehicleB, costd.EventFuelSupply, base, uuid.New())

	fuel := costd.EventFuelSupply
	list, total, err := repo.List(ctx, tenantID, costd.ListFilter{
		VehicleID: &vehicleA,
		EventType: &fuel,
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, list, 1)
	require.Equal(t, vehicleA, list[0].VehicleID)

	from := base.Add(-90 * time.Minute)
	to := base.Add(-30 * time.Minute)
	list, total, err = repo.List(ctx, tenantID, costd.ListFilter{From: &from, To: &to})
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, list, 1)
	require.Equal(t, costd.EventMaintenance, list[0].EventType)
}

//go:build integration

package infrastructure_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
	passengerinfra "github.com/FlavioVilaca/tracking/internal/passenger/infrastructure"
)

func TestRouteExecutionReader_OperationalDateAndActiveExecution(t *testing.T) {
	pool, cleanup := setupPool(t)
	defer cleanup()
	ctx := context.Background()
	tenantID, clientID, routeID, pickupID := seedTenantClientRoute(t, pool)

	var vehicleID, driverID uuid.UUID
	require.NoError(t, pool.QueryRow(ctx, `SELECT vehicle_id, driver_id FROM routes WHERE id = $1`, routeID).Scan(&vehicleID, &driverID))

	uid := uuid.New()
	_, err := pool.Exec(ctx, `INSERT INTO users (id, tenant_id, name, email, status) VALUES ($1,$2,'Pax',$3,'active')`, uid, tenantID, "rex@test.com")
	require.NoError(t, err)
	passID := uuid.New()
	_, err = pool.Exec(ctx,
		`INSERT INTO passengers (id, tenant_id, user_id, client_id, route_id, pickup_point_id, name, residential_street, residential_city, residential_state, status, geocode_quality)
		 VALUES ($1,$2,$3,$4,$5,$6,'Rex','R','C','SP','active','none')`,
		passID, tenantID, uid, clientID, routeID, pickupID,
	)
	require.NoError(t, err)

	reader := passengerinfra.NewPassengerRouteExecutionReader(pool)
	opDate, err := reader.OperationalDateForTenant(ctx, tenantID)
	require.NoError(t, err)
	require.NotEmpty(t, opDate)

	none, err := reader.GetActiveForRoute(ctx, tenantID, routeID, opDate)
	require.NoError(t, err)
	assert.Nil(t, none)

	journeyID := uuid.New()
	_, err = pool.Exec(ctx,
		`INSERT INTO driver_journeys (id, tenant_id, driver_id, operational_date, status, started_at)
		 VALUES ($1,$2,$3,$4::date,'active',now())`,
		journeyID, tenantID, driverID, opDate,
	)
	require.NoError(t, err)

	execID := uuid.New()
	_, err = pool.Exec(ctx,
		`INSERT INTO route_executions (
			id, tenant_id, journey_id, route_id, operational_date, direction,
			effective_vehicle_id, effective_driver_id, status, started_at
		) VALUES ($1,$2,$3,$4,$5::date,'outbound',$6,$7,'in_progress',now())`,
		execID, tenantID, journeyID, routeID, opDate, vehicleID, driverID,
	)
	require.NoError(t, err)

	snap, err := reader.GetActiveForRoute(ctx, tenantID, routeID, opDate)
	require.NoError(t, err)
	require.NotNil(t, snap)
	assert.Equal(t, execID, snap.ID)
	assert.Equal(t, "in_progress", snap.Status)

	status, err := reader.GetPassengerCollectionStatus(ctx, tenantID, execID, passID)
	require.NoError(t, err)
	assert.Equal(t, "pending", status)

	_, err = pool.Exec(ctx,
		`INSERT INTO execution_events (id, tenant_id, journey_id, route_execution_id, passenger_id, event_type, client_event_id, device_occurred_at)
		 VALUES ($1,$2,$3,$4,$5,'passenger_boarded',$6,now())`,
		uuid.New(), tenantID, journeyID, execID, passID, uuid.New(),
	)
	require.NoError(t, err)

	status, err = reader.GetPassengerCollectionStatus(ctx, tenantID, execID, passID)
	require.NoError(t, err)
	assert.Equal(t, "collected", status)
}

func TestVehicleReader_GetPassengerCapacity(t *testing.T) {
	pool, cleanup := setupPool(t)
	defer cleanup()
	ctx := context.Background()
	tenantID, _, _, _ := seedTenantClientRoute(t, pool)

	vid := uuid.New()
	_, err := pool.Exec(ctx,
		`INSERT INTO vehicles (id, tenant_id, license_plate, passenger_capacity, status) VALUES ($1,$2,'CAP9K99',15,'active')`,
		vid, tenantID,
	)
	require.NoError(t, err)

	reader := passengerinfra.NewVehicleReader(pool)
	cap, err := reader.GetPassengerCapacity(ctx, tenantID, vid)
	require.NoError(t, err)
	assert.Equal(t, 15, cap)

	_, err = reader.GetPassengerCapacity(ctx, tenantID, uuid.New())
	require.Error(t, err)
}

func TestTenantConfigReader_SnapMaxMeters(t *testing.T) {
	pool, cleanup := setupPool(t)
	defer cleanup()
	ctx := context.Background()
	tenantID, _, _, _ := seedTenantClientRoute(t, pool)

	_, err := pool.Exec(ctx,
		`UPDATE tenant_configs SET pickup_point_snap_max_meters = 120 WHERE tenant_id = $1`, tenantID,
	)
	require.NoError(t, err)

	reader := passengerinfra.NewTenantConfigReader(pool)
	minM, err := reader.GetMinStopDistanceM(ctx, tenantID)
	require.NoError(t, err)
	assert.Equal(t, 200, minM)

	snapM, err := reader.GetPickupPointSnapMaxM(ctx, tenantID)
	require.NoError(t, err)
	assert.Equal(t, 120, snapM)
}

func TestRecompactActivePickupSequencesInTx(t *testing.T) {
	pool, cleanup := setupPool(t)
	defer cleanup()
	ctx := context.Background()
	tenantID, _, routeID, pickupSeed := seedTenantClientRoute(t, pool)
	_, err := pool.Exec(ctx, `DELETE FROM pickup_points WHERE tenant_id = $1 AND id = $2`, tenantID, pickupSeed)
	require.NoError(t, err)

	p1, p2 := uuid.New(), uuid.New()
	_, err = pool.Exec(ctx,
		`INSERT INTO pickup_points (id, tenant_id, route_id, sequence_order, reference_name, lat, lng) VALUES
		 ($1,$2,$3,5,'A',-23.55,-46.63), ($4,$2,$3,10,'B',-23.56,-46.64)`,
		p1, tenantID, routeID, p2,
	)
	require.NoError(t, err)

	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	require.NoError(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	require.NoError(t, passengerinfra.RecompactActivePickupSequencesInTx(ctx, tx, tenantID, routeID))
	require.NoError(t, tx.Commit(ctx))

	var seq1, seq2 int
	require.NoError(t, pool.QueryRow(ctx, `SELECT sequence_order FROM pickup_points WHERE id = $1`, p1).Scan(&seq1))
	require.NoError(t, pool.QueryRow(ctx, `SELECT sequence_order FROM pickup_points WHERE id = $1`, p2).Scan(&seq2))
	assert.Equal(t, 1, seq1)
	assert.Equal(t, 2, seq2)
}

func TestPassengerRouteTx_CreatePickupAssignsSemParadaPassenger(t *testing.T) {
	pool, cleanup := setupPool(t)
	defer cleanup()
	ctx := context.Background()
	tenantID, clientID, routeID, _ := seedTenantClientRoute(t, pool)

	uid := uuid.New()
	_, err := pool.Exec(ctx, `INSERT INTO users (id, tenant_id, name, email, status) VALUES ($1,$2,'U',$3,'active')`, uid, tenantID, "sem@test.com")
	require.NoError(t, err)
	passID := uuid.New()
	_, err = pool.Exec(ctx,
		`INSERT INTO passengers (id, tenant_id, user_id, client_id, route_id, pickup_point_id, name, residential_street, residential_city, residential_state, status, geocode_quality)
		 VALUES ($1,$2,$3,$4,$5,NULL,'SemParada','R','C','SP','active','none')`,
		passID, tenantID, uid, clientID, routeID,
	)
	require.NoError(t, err)

	pp := &domain.PickupPoint{
		ID: uuid.New(), TenantID: tenantID, RouteID: routeID,
		SequenceOrder: 2, ReferenceName: "Nova", Lat: -23.51, Lng: -46.61,
	}
	tx := passengerinfra.NewPassengerRouteTx(pool)
	require.NoError(t, tx.CreatePickupAndAssignPassengers(ctx, pp, []uuid.UUID{passID}))

	var gotPickup *uuid.UUID
	require.NoError(t, pool.QueryRow(ctx, `SELECT pickup_point_id FROM passengers WHERE id = $1`, passID).Scan(&gotPickup))
	require.NotNil(t, gotPickup)
	assert.Equal(t, pp.ID, *gotPickup)
}

func TestDeactivatePassengerCascade_KeepsPickupWhenOthersRemain(t *testing.T) {
	pool, cleanup := setupPool(t)
	defer cleanup()
	ctx := context.Background()
	tenantID, clientID, routeID, pickupID := seedTenantClientRoute(t, pool)

	seedPass := func(name, email string) uuid.UUID {
		uid := uuid.New()
		_, err := pool.Exec(ctx, `INSERT INTO users (id, tenant_id, name, email, status) VALUES ($1,$2,$3,$4,'active')`, uid, tenantID, name, email)
		require.NoError(t, err)
		_, err = pool.Exec(ctx, `INSERT INTO user_roles (user_id, role_id, tenant_id) SELECT $1, id, $2 FROM roles WHERE name = 'passenger'`, uid, tenantID)
		require.NoError(t, err)
		_, err = pool.Exec(ctx, `INSERT INTO passenger_activations (user_id, tenant_id) VALUES ($1,$2)`, uid, tenantID)
		require.NoError(t, err)
		pid := uuid.New()
		_, err = pool.Exec(ctx,
			`INSERT INTO passengers (id, tenant_id, user_id, client_id, route_id, pickup_point_id, name, residential_street, residential_city, residential_state, status, geocode_quality)
			 VALUES ($1,$2,$3,$4,$5,$6,$7,'R','C','SP','active','none')`,
			pid, tenantID, uid, clientID, routeID, pickupID, name,
		)
		require.NoError(t, err)
		return pid
	}

	keep := seedPass("Keep", fmt.Sprintf("keep%s@test.com", strings.ReplaceAll(uuid.NewString(), "-", "")[:8]))
	remove := seedPass("Remove", fmt.Sprintf("rem%s@test.com", strings.ReplaceAll(uuid.NewString(), "-", "")[:8]))

	txRepo := passengerinfra.NewPassengerTxRepository(pool)
	require.NoError(t, txRepo.DeactivatePassengerCascade(ctx, tenantID, remove))

	var n int
	require.NoError(t, pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM pickup_points WHERE id = $1`, pickupID).Scan(&n))
	assert.Equal(t, 1, n)

	var st string
	require.NoError(t, pool.QueryRow(ctx, `SELECT status FROM passengers WHERE id = $1`, keep).Scan(&st))
	assert.Equal(t, "active", st)
}

func TestPassengerRepository_UpdateNotFound(t *testing.T) {
	pool, cleanup := setupPool(t)
	defer cleanup()
	ctx := context.Background()
	tenantID, _, _, _ := seedTenantClientRoute(t, pool)

	repo := passengerinfra.NewPassengerRepository(pool)
	err := repo.Update(ctx, &domain.Passenger{
		ID: uuid.New(), TenantID: tenantID, Name: "X",
		ResidentialStreet: "R", ResidentialCity: "C", ResidentialState: "SP",
	})
	var nf *domain.PassengerNotFoundError
	require.ErrorAs(t, err, &nf)
}

func TestPickupPointRepository_Update(t *testing.T) {
	pool, cleanup := setupPool(t)
	defer cleanup()
	ctx := context.Background()
	tenantID, _, routeID, pickupID := seedTenantClientRoute(t, pool)

	repo := passengerinfra.NewPickupPointRepository(pool)
	pp, err := repo.GetByID(ctx, tenantID, pickupID)
	require.NoError(t, err)
	pp.ReferenceName = "UpdatedRef"
	pp.Lat = -23.552
	pp.Lng = -46.642
	desc := "Corner"
	pp.AddressDescription = &desc
	require.NoError(t, repo.Update(ctx, pp))

	got, err := repo.GetByID(ctx, tenantID, pickupID)
	require.NoError(t, err)
	assert.Equal(t, "UpdatedRef", got.ReferenceName)
	assert.InDelta(t, -23.552, got.Lat, 1e-6)
	require.NotNil(t, got.AddressDescription)
	assert.Equal(t, "Corner", *got.AddressDescription)

	err = repo.Update(ctx, &domain.PickupPoint{
		ID: uuid.New(), TenantID: tenantID, RouteID: routeID,
		ReferenceName: "X", Lat: 0, Lng: 0, SequenceOrder: 1,
	})
	var pnf *domain.PickupPointNotFoundError
	require.ErrorAs(t, err, &pnf)
}

func TestPassengerRouteTx_MovePassengerDeletesOrphanPickup(t *testing.T) {
	pool, cleanup := setupPool(t)
	defer cleanup()
	ctx := context.Background()
	tenantID, clientID, route1, pickup1 := seedTenantClientRoute(t, pool)

	uid := uuid.New()
	_, err := pool.Exec(ctx, `INSERT INTO users (id, tenant_id, name, email, status) VALUES ($1,$2,'U',$3,'active')`, uid, tenantID, "move@test.com")
	require.NoError(t, err)
	vid := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO vehicles (id, tenant_id, license_plate, passenger_capacity, status) VALUES ($1,$2,'MOV1D23',10,'active')`, vid, tenantID)
	require.NoError(t, err)
	did := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO drivers (id, tenant_id, user_id, name, status) VALUES ($1,$2,$3,'D','active')`, did, tenantID, uid)
	require.NoError(t, err)

	route2 := uuid.New()
	ic := "R2-" + strings.ReplaceAll(route2.String(), "-", "")
	_, err = pool.Exec(ctx,
		`INSERT INTO routes (id, tenant_id, client_id, vehicle_id, driver_id, internal_code, code, name, arrival_deadline, status, operational_status)
		 VALUES ($1,$2,$3,$4,$5,$6,'RT-2','R2','08:00:00','draft','inactive')`,
		route2, tenantID, clientID, vid, did, ic,
	)
	require.NoError(t, err)
	pickup2 := uuid.New()
	_, err = pool.Exec(ctx,
		`INSERT INTO pickup_points (id, tenant_id, route_id, sequence_order, reference_name, lat, lng)
		 VALUES ($1,$2,$3,1,'Dest',-23.57,-46.65)`, pickup2, tenantID, route2,
	)
	require.NoError(t, err)

	passID := uuid.New()
	passUID := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO users (id, tenant_id, name, email, status) VALUES ($1,$2,'P',$3,'active')`, passUID, tenantID, "pass-move@test.com")
	require.NoError(t, err)
	_, err = pool.Exec(ctx,
		`INSERT INTO passengers (id, tenant_id, user_id, client_id, route_id, pickup_point_id, name, residential_street, residential_city, residential_state, status, geocode_quality)
		 VALUES ($1,$2,$3,$4,$5,$6,'Mover','R','C','SP','active','none')`,
		passID, tenantID, passUID, clientID, route1, pickup1,
	)
	require.NoError(t, err)

	tx := passengerinfra.NewPassengerRouteTx(pool)
	require.NoError(t, tx.MovePassengerToRoute(ctx, tenantID, passID, route2, &pickup2))

	var n int
	require.NoError(t, pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM pickup_points WHERE id = $1`, pickup1).Scan(&n))
	assert.Equal(t, 0, n)

	var gotRoute, gotPickup uuid.UUID
	require.NoError(t, pool.QueryRow(ctx, `SELECT route_id, pickup_point_id FROM passengers WHERE id = $1`, passID).Scan(&gotRoute, &gotPickup))
	assert.Equal(t, route2, gotRoute)
	assert.Equal(t, pickup2, gotPickup)
}

func TestDeleteOrphanPickupInTx_KeepsPickupWithActivePassengers(t *testing.T) {
	pool, cleanup := setupPool(t)
	defer cleanup()
	ctx := context.Background()
	tenantID, clientID, routeID, pickupID := seedTenantClientRoute(t, pool)

	uid := uuid.New()
	_, err := pool.Exec(ctx, `INSERT INTO users (id, tenant_id, name, email, status) VALUES ($1,$2,'U',$3,'active')`, uid, tenantID, "keep@test.com")
	require.NoError(t, err)
	passID := uuid.New()
	_, err = pool.Exec(ctx,
		`INSERT INTO passengers (id, tenant_id, user_id, client_id, route_id, pickup_point_id, name, residential_street, residential_city, residential_state, status, geocode_quality)
		 VALUES ($1,$2,$3,$4,$5,$6,'Keep','R','C','SP','active','none')`,
		passID, tenantID, uid, clientID, routeID, pickupID,
	)
	require.NoError(t, err)

	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	require.NoError(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	require.NoError(t, passengerinfra.DeleteOrphanPickupInTx(ctx, tx, tenantID, pickupID, routeID))
	require.NoError(t, tx.Commit(ctx))

	var n int
	require.NoError(t, pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM pickup_points WHERE id = $1`, pickupID).Scan(&n))
	assert.Equal(t, 1, n)
}

//go:build integration

package infrastructure_test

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

var infraMigrations = []string{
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
	"../../../db/migrations/0025_create_route_execution_tables.up.sql",
	"../../../db/migrations/0039_passengers_route_id_pickup_lifecycle.up.sql",
}

func TestMain(m *testing.M) {
	ctx := context.Background()

	pool, container, err := platformintegrationtest.StartPostgresContainer(ctx)
	if err != nil {
		log.Printf("skipping passenger infrastructure integration tests: %v", err)
		os.Exit(0)
	}
	sharedContainer = container

	if err := platformintegrationtest.ApplyMigrations(ctx, pool, infraMigrations); err != nil {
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
	return fmt.Sprintf("INF%04d", n%10000)
}

func setupPool(t *testing.T) (*pgxpool.Pool, func()) {
	t.Helper()
	if sharedPool == nil {
		t.Skip("postgres container not available (TestMain skipped)")
	}
	return sharedPool, func() {}
}

func seedTenantClientRoute(t *testing.T, pool *pgxpool.Pool) (tenantID, clientID, routeID, pickupID uuid.UUID) {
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
	_, err = pool.Exec(ctx, `INSERT INTO tenant_configs (tenant_id, min_stop_distance_m) VALUES ($1, 200)`, tenantID)
	require.NoError(t, err)

	clientID = uuid.New()
	clientDoc := freshClientCNPJ()
	_, err = pool.Exec(ctx,
		`INSERT INTO clients (id, tenant_id, name, legal_name, document, slug, address_street, address_number, address_city, address_state, address_zip, lat, lng, phone, status)
		 VALUES ($1,$2,'C','C',$3,'c-seed','Rua','100','City','SP','01310100',-23.5,-46.6,'5511972346639','active')`,
		clientID, tenantID, clientDoc,
	)
	require.NoError(t, err)

	uid := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO users (id, tenant_id, name, email, status) VALUES ($1,$2,'U',$3,'active')`,
		uid, tenantID, fmt.Sprintf("u%s@test.com", uid.String()[:8]))
	require.NoError(t, err)
	vid := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO vehicles (id, tenant_id, license_plate, passenger_capacity, status) VALUES ($1,$2,$3,10,'active')`, vid, tenantID, freshPlate())
	require.NoError(t, err)
	did := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO drivers (id, tenant_id, user_id, name, status) VALUES ($1,$2,$3,'D','active')`, did, tenantID, uid)
	require.NoError(t, err)

	routeID = uuid.New()
	ic := "R-" + strings.ReplaceAll(routeID.String(), "-", "")
	_, err = pool.Exec(ctx,
		`INSERT INTO routes (id, tenant_id, client_id, vehicle_id, driver_id, internal_code, code, name, arrival_deadline, status, operational_status)
		 VALUES ($1,$2,$3,$4,$5,$6,'RT-1','R1','08:00:00','draft','inactive')`,
		routeID, tenantID, clientID, vid, did, ic,
	)
	require.NoError(t, err)

	pickupID = uuid.New()
	_, err = pool.Exec(ctx,
		`INSERT INTO pickup_points (id, tenant_id, route_id, sequence_order, reference_name, lat, lng)
		 VALUES ($1,$2,$3,1,'P1',-23.5,-46.6)`, pickupID, tenantID, routeID,
	)
	require.NoError(t, err)
	return tenantID, clientID, routeID, pickupID
}

func TestPassengerRepository_ListFilters_HasPickupPoint(t *testing.T) {
	pool, cleanup := setupPool(t)
	defer cleanup()
	ctx := context.Background()
	tenantID, clientID, routeID, pickupID := seedTenantClientRoute(t, pool)

	uid1 := uuid.New()
	uid2 := uuid.New()
	_, err := pool.Exec(ctx, `INSERT INTO users (id, tenant_id, name, email, status) VALUES ($1,$2,'U1',$3,'active'),($4,$2,'U2',$5,'active')`,
		uid1, tenantID, "u1@test.com", uid2, "u2@test.com")
	require.NoError(t, err)

	p1 := uuid.New()
	p2 := uuid.New()
	_, err = pool.Exec(ctx,
		`INSERT INTO passengers (id, tenant_id, user_id, client_id, route_id, pickup_point_id, name, residential_street, residential_city, residential_state, status)
		 VALUES ($1,$2,$3,$4,$5,$6,'ComParada','R','C','SP','active')`,
		p1, tenantID, uid1, clientID, routeID, pickupID,
	)
	require.NoError(t, err)
	_, err = pool.Exec(ctx,
		`INSERT INTO passengers (id, tenant_id, user_id, client_id, route_id, pickup_point_id, name, residential_street, residential_city, residential_state, status)
		 VALUES ($1,$2,$3,$4,$5,NULL,'SemParada','R','C','SP','active')`,
		p2, tenantID, uid2, clientID, routeID,
	)
	require.NoError(t, err)

	repo := passengerinfra.NewPassengerRepository(pool)
	hasPickup := false
	list, total, err := repo.List(ctx, domain.PassengerFilter{
		TenantID: tenantID, HasPickupPoint: &hasPickup,
	})
	require.NoError(t, err)
	assert.Equal(t, 1, total)
	require.Len(t, list, 1)
	assert.Equal(t, "SemParada", list[0].Name)
}

func TestPassengerRouteTx_MoveAndCreatePickup(t *testing.T) {
	pool, cleanup := setupPool(t)
	defer cleanup()
	ctx := context.Background()
	tenantID, clientID, routeID, pickupID := seedTenantClientRoute(t, pool)

	uid := uuid.New()
	_, err := pool.Exec(ctx, `INSERT INTO users (id, tenant_id, name, email, status) VALUES ($1,$2,'U',$3,'active')`, uid, tenantID, "m@test.com")
	require.NoError(t, err)
	passID := uuid.New()
	_, err = pool.Exec(ctx,
		`INSERT INTO passengers (id, tenant_id, user_id, client_id, route_id, pickup_point_id, name, residential_street, residential_city, residential_state, status)
		 VALUES ($1,$2,$3,$4,$5,$6,'Pax','R','C','SP','active')`,
		passID, tenantID, uid, clientID, routeID, pickupID,
	)
	require.NoError(t, err)

	route2 := uuid.New()
	vid := uuid.New()
	uid2 := uuid.New()
	did2 := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO users (id, tenant_id, name, email, status) VALUES ($1,$2,'U2',$3,'active')`, uid2, tenantID, "u2@test.com")
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO vehicles (id, tenant_id, license_plate, passenger_capacity, status) VALUES ($1,$2,'XYZ9K99',10,'active')`, vid, tenantID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO drivers (id, tenant_id, user_id, name, status) VALUES ($1,$2,$3,'D2','active')`, did2, tenantID, uid2)
	require.NoError(t, err)
	ic := "R2-" + strings.ReplaceAll(route2.String(), "-", "")[:10]
	_, err = pool.Exec(ctx,
		`INSERT INTO routes (id, tenant_id, client_id, vehicle_id, driver_id, internal_code, code, name, arrival_deadline, status, operational_status)
		 VALUES ($1,$2,$3,$4,$5,$6,'RT-2','R2','09:00:00','draft','inactive')`,
		route2, tenantID, clientID, vid, did2, ic,
	)
	require.NoError(t, err)

	tx := passengerinfra.NewPassengerRouteTx(pool)
	require.NoError(t, tx.MovePassengerToRoute(ctx, tenantID, passID, route2, nil))

	var gotRoute *uuid.UUID
	var gotPickup *uuid.UUID
	require.NoError(t, pool.QueryRow(ctx, `SELECT route_id, pickup_point_id FROM passengers WHERE id = $1`, passID).Scan(&gotRoute, &gotPickup))
	require.NotNil(t, gotRoute)
	assert.Equal(t, route2, *gotRoute)
	assert.Nil(t, gotPickup)

	pp := &domain.PickupPoint{
		ID: uuid.New(), TenantID: tenantID, RouteID: route2,
		SequenceOrder: 1, ReferenceName: "Nova", Lat: -23.51, Lng: -46.61,
	}
	require.NoError(t, tx.CreatePickupAndAssignPassengers(ctx, pp, []uuid.UUID{passID}))
}

func TestPassengerTx_DeactivateCascadeDeletesOrphanPickup(t *testing.T) {
	pool, cleanup := setupPool(t)
	defer cleanup()
	ctx := context.Background()
	tenantID, clientID, routeID, pickupID := seedTenantClientRoute(t, pool)

	uid := uuid.New()
	_, err := pool.Exec(ctx, `INSERT INTO users (id, tenant_id, name, email, status) VALUES ($1,$2,'U',$3,'active')`, uid, tenantID, "d@test.com")
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO user_roles (user_id, role_id, tenant_id) SELECT $1, id, $2 FROM roles WHERE name = 'passenger'`, uid, tenantID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO passenger_activations (user_id, tenant_id) VALUES ($1,$2)`, uid, tenantID)
	require.NoError(t, err)

	passID := uuid.New()
	_, err = pool.Exec(ctx,
		`INSERT INTO passengers (id, tenant_id, user_id, client_id, route_id, pickup_point_id, name, residential_street, residential_city, residential_state, status)
		 VALUES ($1,$2,$3,$4,$5,$6,'Solo','R','C','SP','active')`,
		passID, tenantID, uid, clientID, routeID, pickupID,
	)
	require.NoError(t, err)

	txRepo := passengerinfra.NewPassengerTxRepository(pool)
	require.NoError(t, txRepo.DeactivatePassengerCascade(ctx, tenantID, passID))

	var n int
	require.NoError(t, pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM pickup_points WHERE id = $1`, pickupID).Scan(&n))
	assert.Equal(t, 0, n)
}

func TestPassengerRepository_CreateUpdateAndCounts(t *testing.T) {
	pool, cleanup := setupPool(t)
	defer cleanup()
	ctx := context.Background()
	tenantID, clientID, routeID, pickupID := seedTenantClientRoute(t, pool)

	uid := uuid.New()
	_, err := pool.Exec(ctx, `INSERT INTO users (id, tenant_id, name, email, status) VALUES ($1,$2,'U',$3,'active')`, uid, tenantID, "cr@test.com")
	require.NoError(t, err)

	repo := passengerinfra.NewPassengerRepository(pool)
	doc := "52998224725"
	passID := uuid.New()
	p := &domain.Passenger{
		ID: passID, TenantID: tenantID, UserID: uid, ClientID: clientID,
		RouteID: &routeID, PickupPointID: &pickupID,
		Name: "CreateMe", Document: &doc,
		ResidentialStreet: "Rua B", ResidentialCity: "City", ResidentialState: "SP",
		Status: domain.PassengerStatusActive, GeocodeQuality: domain.GeocodeOK,
	}
	require.NoError(t, repo.Create(ctx, p))
	assert.False(t, p.CreatedAt.IsZero())

	dupUID := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO users (id, tenant_id, name, email, status) VALUES ($1,$2,'Dup',$3,'active')`, dupUID, tenantID, "dup@test.com")
	require.NoError(t, err)
	dup := &domain.Passenger{
		ID: uuid.New(), TenantID: tenantID, UserID: dupUID, ClientID: clientID,
		Name: "Dup", Document: &doc,
		ResidentialStreet: "R", ResidentialCity: "C", ResidentialState: "SP",
		Status: domain.PassengerStatusActive, GeocodeQuality: domain.GeocodeNone,
	}
	err = repo.Create(ctx, dup)
	var dupErr *domain.DuplicatePassengerDocumentError
	require.ErrorAs(t, err, &dupErr)

	got, err := repo.GetByUserID(ctx, tenantID, uid)
	require.NoError(t, err)
	assert.Equal(t, passID, got.ID)

	n, err := repo.CountActiveAtPickupPoint(ctx, tenantID, pickupID)
	require.NoError(t, err)
	assert.Equal(t, 1, n)

	linked, err := repo.CountPassengersLinkedToPickupPoint(ctx, tenantID, pickupID)
	require.NoError(t, err)
	assert.Equal(t, 1, linked)

	p.Name = "Updated"
	require.NoError(t, repo.Update(ctx, p))
	require.NoError(t, repo.UpdateStatus(ctx, tenantID, passID, domain.PassengerStatusInactive))
}

func TestPassengerRepository_ExistsDocumentAndListSearch(t *testing.T) {
	pool, cleanup := setupPool(t)
	defer cleanup()
	ctx := context.Background()
	tenantID, clientID, routeID, pickupID := seedTenantClientRoute(t, pool)

	uid := uuid.New()
	_, err := pool.Exec(ctx, `INSERT INTO users (id, tenant_id, name, email, status) VALUES ($1,$2,'U',$3,'active')`, uid, tenantID, "sr@test.com")
	require.NoError(t, err)
	doc := "52998224725"
	passID := uuid.New()
	_, err = pool.Exec(ctx,
		`INSERT INTO passengers (id, tenant_id, user_id, client_id, route_id, pickup_point_id, name, document, residential_street, residential_city, residential_state, status, geocode_quality)
		 VALUES ($1,$2,$3,$4,$5,$6,'SearchMe',$7,'R','C','SP','active','none')`,
		passID, tenantID, uid, clientID, routeID, pickupID, doc,
	)
	require.NoError(t, err)

	repo := passengerinfra.NewPassengerRepository(pool)
	ok, err := repo.ExistsActivePassengerWithDocumentDigits(ctx, tenantID, "52998224725")
	require.NoError(t, err)
	assert.True(t, ok)

	list, total, err := repo.List(ctx, domain.PassengerFilter{TenantID: tenantID, Search: "SearchMe"})
	require.NoError(t, err)
	assert.Equal(t, 1, total)
	require.Len(t, list, 1)
}

func TestPassengerRepository_UpdateRouteAndPickupMethods(t *testing.T) {
	pool, cleanup := setupPool(t)
	defer cleanup()
	ctx := context.Background()
	tenantID, clientID, routeID, pickupID := seedTenantClientRoute(t, pool)

	uid := uuid.New()
	_, err := pool.Exec(ctx, `INSERT INTO users (id, tenant_id, name, email, status) VALUES ($1,$2,'U',$3,'active')`, uid, tenantID, "ur@test.com")
	require.NoError(t, err)
	passID := uuid.New()
	_, err = pool.Exec(ctx,
		`INSERT INTO passengers (id, tenant_id, user_id, client_id, route_id, pickup_point_id, name, residential_street, residential_city, residential_state, status)
		 VALUES ($1,$2,$3,$4,$5,$6,'U','R','C','SP','active')`,
		passID, tenantID, uid, clientID, routeID, pickupID,
	)
	require.NoError(t, err)

	repo := passengerinfra.NewPassengerRepository(pool)
	p2 := uuid.New()
	_, err = pool.Exec(ctx,
		`INSERT INTO pickup_points (id, tenant_id, route_id, sequence_order, reference_name, lat, lng)
		 VALUES ($1,$2,$3,2,'P2',-23.51,-46.61)`, p2, tenantID, routeID,
	)
	require.NoError(t, err)

	require.NoError(t, repo.UpdatePickupPoint(ctx, tenantID, passID, p2))
	require.NoError(t, repo.ClearPickupPoint(ctx, tenantID, passID))
	require.NoError(t, repo.UpdateRouteAndPickup(ctx, tenantID, passID, &routeID, &pickupID))
}

func TestPickupRepository_CRUDAndReorder(t *testing.T) {
	pool, cleanup := setupPool(t)
	defer cleanup()
	ctx := context.Background()
	tenantID, _, routeID, pickupSeed := seedTenantClientRoute(t, pool)
	_, err := pool.Exec(ctx, `DELETE FROM pickup_points WHERE tenant_id = $1 AND id = $2`, tenantID, pickupSeed)
	require.NoError(t, err)

	repo := passengerinfra.NewPickupPointRepository(pool)
	pp1 := &domain.PickupPoint{
		ID: uuid.New(), TenantID: tenantID, RouteID: routeID,
		SequenceOrder: 1, ReferenceName: "A", Lat: -23.55, Lng: -46.63,
	}
	pp2 := &domain.PickupPoint{
		ID: uuid.New(), TenantID: tenantID, RouteID: routeID,
		SequenceOrder: 2, ReferenceName: "B", Lat: -23.56, Lng: -46.64,
	}
	require.NoError(t, repo.Create(ctx, pp1))
	require.NoError(t, repo.Create(ctx, pp2))

	maxSeq, err := repo.MaxSequenceOrder(ctx, tenantID, routeID)
	require.NoError(t, err)
	assert.Equal(t, 2, maxSeq)

	pp1.ReferenceName = "A2"
	require.NoError(t, repo.Update(ctx, pp1))

	require.NoError(t, repo.BulkUpdateSequenceOrder(ctx, []domain.SequenceOrderUpdate{
		{ID: pp2.ID, SequenceOrder: 1, TenantID: tenantID, RouteID: routeID},
		{ID: pp1.ID, SequenceOrder: 2, TenantID: tenantID, RouteID: routeID},
	}))
	list, err := repo.ListByRoute(ctx, tenantID, routeID)
	require.NoError(t, err)
	require.Len(t, list, 2)
	assert.Equal(t, "B", list[0].ReferenceName)

	require.NoError(t, repo.Delete(ctx, tenantID, pp2.ID))
	_, err = repo.GetByID(ctx, tenantID, pp2.ID)
	var nf *domain.PickupPointNotFoundError
	require.ErrorAs(t, err, &nf)
}

func TestPassengerTx_CreatePassengerAndRegenerate(t *testing.T) {
	pool, cleanup := setupPool(t)
	defer cleanup()
	ctx := context.Background()
	tenantID, clientID, routeID, pickupID := seedTenantClientRoute(t, pool)

	txRepo := passengerinfra.NewPassengerTxRepository(pool)
	out, err := txRepo.CreatePassenger(ctx, domain.CreatePassengerTxInput{
		TenantID: tenantID, ClientID: clientID, Name: "TxCreate",
		ResidentialStreet: "R", ResidentialCity: "C", ResidentialState: "SP",
		RouteID: &routeID, PickupPointID: &pickupID,
		Email: "txcreate@test.com", ActivationCodeHash: "hash123",
		GeocodeQuality: domain.GeocodeNone,
	})
	require.NoError(t, err)
	require.NotNil(t, out)

	require.NoError(t, txRepo.RegenerateActivationCode(ctx, tenantID, out.UserID, "newhash"))
}

func TestPassengerTx_CreatePassengerBagMode(t *testing.T) {
	pool, cleanup := setupPool(t)
	defer cleanup()
	ctx := context.Background()
	tenantID, clientID, _, _ := seedTenantClientRoute(t, pool)

	txRepo := passengerinfra.NewPassengerTxRepository(pool)
	out, err := txRepo.CreatePassenger(ctx, domain.CreatePassengerTxInput{
		TenantID: tenantID, ClientID: clientID, Name: "BagOnly",
		ResidentialStreet: "R", ResidentialCity: "C", ResidentialState: "SP",
		Email: "bagonly@test.com", ActivationCodeHash: "hashbag",
		GeocodeQuality: domain.GeocodeNone,
	})
	require.NoError(t, err)
	require.NotNil(t, out)

	var routeID *uuid.UUID
	require.NoError(t, pool.QueryRow(ctx, `SELECT route_id FROM passengers WHERE id = $1`, out.PassengerID).Scan(&routeID))
	assert.Nil(t, routeID)
}

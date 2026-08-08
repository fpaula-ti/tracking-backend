//go:build integration

package infrastructure_test

import (
	"context"
	"log"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	platformintegrationtest "github.com/FlavioVilaca/tracking/internal/platform/integrationtest"
	"github.com/FlavioVilaca/tracking/internal/route/domain"
	"github.com/FlavioVilaca/tracking/internal/route/infrastructure"
	"github.com/FlavioVilaca/tracking/internal/routeexecution/testfixtures"
)

var sharedPool *pgxpool.Pool

func TestMain(m *testing.M) {
	ctx := context.Background()
	pool, container, err := platformintegrationtest.StartPostgresContainer(ctx)
	if err != nil {
		log.Printf("skip route repository integration tests: %v", err)
		os.Exit(0)
	}
	if err := platformintegrationtest.ApplyMigrations(ctx, pool, testfixtures.MigrationPathsRelative()); err != nil {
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

func newRepo(t *testing.T) *infrastructure.RepositoryPostgres {
	t.Helper()
	return infrastructure.NewRepository(sharedPool)
}

func seedRoute(t *testing.T, repo *infrastructure.RepositoryPostgres, tenantID uuid.UUID) *domain.Route {
	t.Helper()
	ctx := context.Background()
	vid := testfixtures.SeedVehicle(t, sharedPool, tenantID, testfixtures.FreshPlate("RP"), 10, "active")
	carrierID := testfixtures.VehicleCarrierID(t, sharedPool, tenantID, vid)
	uid := testfixtures.SeedUser(t, sharedPool, tenantID)
	did := testfixtures.SeedDriver(t, sharedPool, tenantID, uid, "active")
	suffix := uuid.New().String()[:8]
	rt := &domain.Route{
		ID:                uuid.New(),
		TenantID:          tenantID,
		CarrierID:         carrierID,
		VehicleID:         vid,
		DriverID:          did,
		InternalCode:      "R-repo-" + suffix,
		Code:              "CR-" + suffix,
		Name:              "Repo Route",
		ArrivalDeadline:   "08:30",
		Status:            domain.RouteStatusDraft,
		OperationalStatus: domain.OperationalInactive,
		ApprovalStatus:    domain.ApprovalApproved,
	}
	require.NoError(t, repo.Create(ctx, rt))
	return rt
}

func TestRepository_ValidateRouteAssignments_InvalidDriver(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)
	tenantID := testfixtures.SeedTenant(t, sharedPool, "ValDrv", testfixtures.FreshTenantCNPJ())
	otherTenant := testfixtures.SeedTenant(t, sharedPool, "Other", testfixtures.FreshTenantCNPJ())
	vid := testfixtures.SeedVehicle(t, sharedPool, tenantID, testfixtures.FreshPlate("VD"), 10, "active")
	carrierID := testfixtures.VehicleCarrierID(t, sharedPool, tenantID, vid)
	otherUser := testfixtures.SeedUser(t, sharedPool, otherTenant)
	otherDriver := testfixtures.SeedDriver(t, sharedPool, otherTenant, otherUser, "active")

	err := repo.ValidateRouteAssignments(ctx, tenantID, carrierID, vid, otherDriver)
	var xref *domain.CrossTenantReferenceError
	require.ErrorAs(t, err, &xref)
	require.Equal(t, "driver_id", xref.Field)
}

func TestRepository_ValidateRouteAssignments_InvalidCarrier(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)
	tenantID := testfixtures.SeedTenant(t, sharedPool, "ValCrr", testfixtures.FreshTenantCNPJ())
	vid := testfixtures.SeedVehicle(t, sharedPool, tenantID, testfixtures.FreshPlate("VC"), 10, "active")
	uid := testfixtures.SeedUser(t, sharedPool, tenantID)
	did := testfixtures.SeedDriver(t, sharedPool, tenantID, uid, "active")

	err := repo.ValidateRouteAssignments(ctx, tenantID, uuid.New(), vid, did)
	var xref *domain.CrossTenantReferenceError
	require.ErrorAs(t, err, &xref)
	require.Equal(t, "carrier_id", xref.Field)
}

func TestRepository_ListRoutesPendingInactive(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)
	tenantID := testfixtures.SeedTenant(t, sharedPool, "Pending", testfixtures.FreshTenantCNPJ())
	rt := seedRoute(t, repo, tenantID)
	require.NoError(t, repo.SetOperationalStatus(ctx, tenantID, rt.ID, domain.OperationalInactivePending))

	pending, err := repo.ListRoutesPendingInactive(ctx, 10)
	require.NoError(t, err)
	found := false
	for _, p := range pending {
		if p.RouteID == rt.ID && p.TenantID == tenantID {
			found = true
			break
		}
	}
	require.True(t, found)
}

func TestRepository_HasActiveExecutions(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)
	tenantID := testfixtures.SeedTenant(t, sharedPool, "Exec", testfixtures.FreshTenantCNPJ())
	rt := seedRoute(t, repo, tenantID)

	ok, err := repo.HasActiveExecutions(ctx, tenantID, rt.ID)
	require.NoError(t, err)
	require.False(t, ok)

	journeyID := uuid.New()
	opDay := time.Date(2026, 7, 19, 0, 0, 0, 0, time.UTC)
	_, err = sharedPool.Exec(ctx, `
		INSERT INTO driver_journeys (id, tenant_id, driver_id, operational_date, status, started_at)
		VALUES ($1,$2,$3,$4,'active',now())`,
		journeyID, tenantID, rt.DriverID, opDay)
	require.NoError(t, err)
	_, err = sharedPool.Exec(ctx, `
		INSERT INTO route_executions (
			id, tenant_id, journey_id, route_id, operational_date, direction,
			effective_vehicle_id, effective_driver_id, status
		) VALUES ($1,$2,$3,$4,$5,'outbound',$6,$7,'in_progress')`,
		uuid.New(), tenantID, journeyID, rt.ID, opDay, rt.VehicleID, rt.DriverID)
	require.NoError(t, err)

	ok, err = repo.HasActiveExecutions(ctx, tenantID, rt.ID)
	require.NoError(t, err)
	require.True(t, ok)
}

func TestRepository_GetLatestRouteVehicleDriverDeadline(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)
	tenantID := testfixtures.SeedTenant(t, sharedPool, "Latest", testfixtures.FreshTenantCNPJ())

	_, _, _, err := repo.GetLatestRouteVehicleDriverDeadline(ctx, tenantID)
	var ntr *domain.NoTemplateRouteError
	require.ErrorAs(t, err, &ntr)

	rt := seedRoute(t, repo, tenantID)
	vid, did, deadline, err := repo.GetLatestRouteVehicleDriverDeadline(ctx, tenantID)
	require.NoError(t, err)
	require.Equal(t, rt.VehicleID, vid)
	require.Equal(t, rt.DriverID, did)
	require.Equal(t, "08:30", deadline)
}

func TestRepository_SetOperationalStatus_NotFound(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)
	tenantID := testfixtures.SeedTenant(t, sharedPool, "OpNF", testfixtures.FreshTenantCNPJ())
	err := repo.SetOperationalStatus(ctx, tenantID, uuid.New(), domain.OperationalActive)
	var nf *domain.RouteNotFoundError
	require.ErrorAs(t, err, &nf)
}

func TestRepository_NextInternalCodeSequence_PerCarrier(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)
	tenantID := testfixtures.SeedTenant(t, sharedPool, "Seq", testfixtures.FreshTenantCNPJ())
	c1 := testfixtures.SeedCarrier(t, sharedPool, tenantID, "Carrier One", "")
	c2 := testfixtures.SeedCarrier(t, sharedPool, tenantID, "Carrier Two", "")

	s1, err := repo.NextInternalCodeSequence(ctx, tenantID, c1)
	require.NoError(t, err)
	s2, err := repo.NextInternalCodeSequence(ctx, tenantID, c1)
	require.NoError(t, err)
	s3, err := repo.NextInternalCodeSequence(ctx, tenantID, c2)
	require.NoError(t, err)
	require.Equal(t, 1, s1)
	require.Equal(t, 2, s2)
	require.Equal(t, 1, s3)
}

func TestContractMotorReader_GetCarrierMotorInfo(t *testing.T) {
	ctx := context.Background()
	reader := infrastructure.NewContractMotorReader(sharedPool)
	tenantID := testfixtures.SeedTenant(t, sharedPool, "MotorC", testfixtures.FreshTenantCNPJ())
	carrierID := testfixtures.SeedCarrier(t, sharedPool, tenantID, "Motor Carrier", "")

	info, err := reader.GetCarrierMotorInfo(ctx, tenantID, carrierID)
	require.NoError(t, err)
	require.Equal(t, "closed_contract", info.Modality)
	require.Equal(t, 10, info.ContractedRouteCount)

	_, err = reader.GetCarrierMotorInfo(ctx, tenantID, uuid.New())
	var cnf *domain.CarrierNotFoundError
	require.ErrorAs(t, err, &cnf)

	_, err = sharedPool.Exec(ctx, `UPDATE carriers SET status = 'inactive' WHERE id = $1`, carrierID)
	require.NoError(t, err)
	_, err = reader.GetCarrierMotorInfo(ctx, tenantID, carrierID)
	var cie *domain.CarrierInactiveError
	require.ErrorAs(t, err, &cie)
}

func TestRouteMotorReader_CountAndRedistributeSlots(t *testing.T) {
	ctx := context.Background()
	reader := infrastructure.NewRouteMotorReader(sharedPool)
	repo := newRepo(t)
	tenantID := testfixtures.SeedTenant(t, sharedPool, "MotorR", testfixtures.FreshTenantCNPJ())
	rt := seedRoute(t, repo, tenantID)

	count, err := reader.CountActiveRoutesByCarrier(ctx, tenantID, rt.CarrierID)
	require.NoError(t, err)
	require.Equal(t, 1, count)

	slots, err := reader.ListRedistributeSlots(ctx, tenantID, rt.CarrierID)
	require.NoError(t, err)
	require.Len(t, slots, 1)
	require.Equal(t, rt.ID, slots[0].RouteID)
	require.Equal(t, rt.VehicleID, slots[0].VehicleID)
	require.Equal(t, 0, slots[0].Occupied)
}

func TestRouteExecutionReader_HasInProgress(t *testing.T) {
	ctx := context.Background()
	reader := infrastructure.NewRouteExecutionReader(sharedPool)
	repo := newRepo(t)
	tenantID := testfixtures.SeedTenant(t, sharedPool, "ExecR", testfixtures.FreshTenantCNPJ())
	rt := seedRoute(t, repo, tenantID)

	ok, err := reader.HasInProgress(ctx, tenantID, rt.ID)
	require.NoError(t, err)
	require.False(t, ok)

	journeyID := uuid.New()
	opDay := time.Date(2026, 7, 19, 0, 0, 0, 0, time.UTC)
	_, err = sharedPool.Exec(ctx, `
		INSERT INTO driver_journeys (id, tenant_id, driver_id, operational_date, status, started_at)
		VALUES ($1,$2,$3,$4,'active',now())`,
		journeyID, tenantID, rt.DriverID, opDay)
	require.NoError(t, err)
	_, err = sharedPool.Exec(ctx, `
		INSERT INTO route_executions (
			id, tenant_id, journey_id, route_id, operational_date, direction,
			effective_vehicle_id, effective_driver_id, status
		) VALUES ($1,$2,$3,$4,$5,'outbound',$6,$7,'planned')`,
		uuid.New(), tenantID, journeyID, rt.ID, opDay, rt.VehicleID, rt.DriverID)
	require.NoError(t, err)

	ok, err = reader.HasInProgress(ctx, tenantID, rt.ID)
	require.NoError(t, err)
	require.True(t, ok)
}

func TestRouteExecutionReader_CancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	reader := infrastructure.NewRouteExecutionReader(sharedPool)
	_, err := reader.HasInProgress(ctx, uuid.New(), uuid.New())
	require.Error(t, err)
}

//go:build integration

package handler_test

import (
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	driverinfra "github.com/FlavioVilaca/tracking/internal/driver/infrastructure"
	identityinfra "github.com/FlavioVilaca/tracking/internal/identity/infrastructure"
	passengerinfra "github.com/FlavioVilaca/tracking/internal/passenger/infrastructure"
	"github.com/FlavioVilaca/tracking/internal/platform/database"
	routeinfra "github.com/FlavioVilaca/tracking/internal/route/infrastructure"
	rexecapp "github.com/FlavioVilaca/tracking/internal/routeexecution/application"
	rexechandler "github.com/FlavioVilaca/tracking/internal/routeexecution/handler"
	rexecinfra "github.com/FlavioVilaca/tracking/internal/routeexecution/infrastructure"
	vehicleinfra "github.com/FlavioVilaca/tracking/internal/vehicle/infrastructure"
)

func newRouteExecutionHandler(t *testing.T, pool *pgxpool.Pool) *rexechandler.Handler {
	t.Helper()
	txManager := database.NewPgxTxManager(pool)
	rexecStore := rexecinfra.NewPostgres(pool)
	routeRepo := routeinfra.NewRepository(pool)
	driverRepo := driverinfra.NewRepository(pool)
	vehicleRepo := vehicleinfra.NewRepository(pool)

	rexecDriverBrief := rexecinfra.NewDriverBriefReader(driverRepo)
	rexecVehicleBrief := rexecinfra.NewVehicleBriefReader(vehicleRepo)
	rexecTenantTZ := rexecinfra.NewTenantTimezoneReader(pool)
	rexecRoutePub := rexecinfra.NewRoutePublishedSnapshotReader(routeRepo)
	rexecPickup := rexecinfra.NewPassengerPickupReader(pool)
	startRouteExecPrecond := rexecapp.NewStartRouteExecutionUseCase()
	rexecOperabilityGate := rexecinfra.NewRouteOperabilityGate(routeRepo, routeinfra.NewTenantDestinationReader(pool), startRouteExecPrecond)
	tenantStatus := identityinfra.NewTenantStatusAdapter(pool)
	passengerRepo := passengerinfra.NewPassengerRepository(pool)
	pickupRepo := passengerinfra.NewPickupPointRepository(pool)
	getExecDriver := rexecapp.NewGetRouteExecutionDriverUseCase(rexecStore, rexecDriverBrief)
	rexecGetOpView := rexecapp.NewGetDriverRouteOperationalViewUseCase(getExecDriver, routeRepo, pickupRepo, passengerRepo, rexecStore)

	return rexechandler.New(
		rexecDriverBrief,
		rexecapp.NewGetActiveJourneyUseCase(rexecStore),
		rexecapp.NewStartJourneyUseCase(txManager, rexecStore, rexecStore, rexecTenantTZ, tenantStatus),
		rexecapp.NewEndJourneyUseCase(txManager, rexecStore, rexecStore, tenantStatus),
		rexecapp.NewCreateRouteExecutionUseCase(rexecStore, rexecStore, rexecDriverBrief, rexecVehicleBrief, rexecOperabilityGate, tenantStatus),
		rexecapp.NewPostExecutionEventUseCase(txManager, rexecStore, rexecStore, rexecStore, rexecDriverBrief, tenantStatus, rexecRoutePub, rexecPickup, rexecOperabilityGate),
		rexecapp.NewAssumeRouteExecutionUseCase(txManager, rexecStore, rexecStore, rexecDriverBrief, rexecVehicleBrief, tenantStatus),
		getExecDriver,
		rexecapp.NewGetRouteExecutionAdminUseCase(rexecStore),
		rexecapp.NewListMyRouteExecutionsUseCase(rexecStore, rexecStore, rexecDriverBrief),
		rexecapp.NewListRouteExecutionsAdminUseCase(rexecStore),
		rexecapp.NewPatchRouteExecutionUseCase(rexecStore, rexecDriverBrief),
		rexecGetOpView,
	)
}

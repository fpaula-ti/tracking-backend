//go:build integration

package application_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/recommendation/application"
	"github.com/FlavioVilaca/tracking/internal/recommendation/domain"
	recinfra "github.com/FlavioVilaca/tracking/internal/recommendation/infrastructure"
	"github.com/FlavioVilaca/tracking/internal/routeexecution/testfixtures"
)

func TestGenerateInsightsUseCase_integration(t *testing.T) {
	pool := requireSharedPool(t)
	ctx := context.Background()
	tenantID := testfixtures.SeedTenant(t, pool, "RecGenUC", testfixtures.FreshTenantCNPJ())
	clientID := testfixtures.SeedClient(t, pool, tenantID, testfixtures.FreshClientCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, testfixtures.FreshPlate("RGU"), 20, "active")
	driverID := testfixtures.SeedDriver(t, pool, tenantID, userID, "active")
	testfixtures.SeedPublishedRoute(t, pool, tenantID, clientID, vehicleID, driverID)

	repo := recinfra.NewInsightRepository(pool)
	clock := recinfra.NewClock()
	uc := application.NewGenerateInsightsUseCase(
		recinfra.NewConsolidationReader(pool),
		recinfra.NewOccupancyReader(pool),
		recinfra.NewRouteReader(pool),
		repo,
		recinfra.NewTenantLister(pool),
		domain.DefaultThresholds(),
		clock,
	)
	n, err := uc.Run(ctx, tenantID, time.Now().UTC())
	require.NoError(t, err)
	require.GreaterOrEqual(t, n, 0)
}

func TestTenantLister_integration(t *testing.T) {
	pool := requireSharedPool(t)
	tenantID := testfixtures.SeedTenant(t, pool, "RecTL", testfixtures.FreshTenantCNPJ())
	ids, err := recinfra.NewTenantLister(pool).ActiveTenantIDs(context.Background())
	require.NoError(t, err)
	require.Contains(t, ids, tenantID)
}

package infrastructure_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"

	"github.com/FlavioVilaca/tracking/internal/recommendation/domain"
	recinfra "github.com/FlavioVilaca/tracking/internal/recommendation/infrastructure"
)

func TestNewClockNowUTC(t *testing.T) {
	t.Parallel()
	c := recinfra.NewClock()
	assert.False(t, c.Now().IsZero())
}

func TestNilRepoErrors(t *testing.T) {
	t.Parallel()
	var repo *recinfra.InsightRepositoryPostgres
	_, _, err := repo.ListActive(context.Background(), uuid.New(), domain.InsightFilter{})
	assert.Error(t, err)
	_, err = repo.GetByID(context.Background(), uuid.New(), uuid.New())
	assert.Error(t, err)
	assert.Error(t, repo.InsertBatch(context.Background(), nil))
	_, err = repo.Dismiss(context.Background(), uuid.New(), uuid.New(), uuid.New(), "")
	assert.Error(t, err)
	_, err = repo.Snooze(context.Background(), uuid.New(), uuid.New(), time.Now(), uuid.New())
	assert.Error(t, err)
	assert.Error(t, repo.UpsertTypeRouteSnooze(context.Background(), domain.TypeRouteSnooze{}))
	_, err = repo.ActiveTypeRouteSnoozes(context.Background(), uuid.New())
	assert.Error(t, err)
	assert.Error(t, repo.CarryForwardState(context.Background(), uuid.New(), nil))

	var fuel *recinfra.FuelEfficiencyReaderPostgres
	_, err = fuel.ListRouteKmPerLiter(context.Background(), uuid.New(), time.Now(), time.Now())
	assert.Error(t, err)

	var routes *recinfra.RouteReaderPostgres
	_, err = routes.GetActiveRoutesWithPickups(context.Background(), uuid.New())
	assert.Error(t, err)

	var occ *recinfra.OccupancyReaderPostgres
	_, err = occ.GetActiveRouteOccupancy(context.Background(), uuid.New())
	assert.Error(t, err)

	var tenants *recinfra.TenantListerPostgres
	_, err = tenants.ActiveTenantIDs(context.Background())
	assert.Error(t, err)
}

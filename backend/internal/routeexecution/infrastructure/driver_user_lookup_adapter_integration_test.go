//go:build integration

package infrastructure

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	driverinfra "github.com/FlavioVilaca/tracking/internal/driver/infrastructure"
	"github.com/FlavioVilaca/tracking/internal/routeexecution/testfixtures"
)

func TestDriverUserLookupAdapter_DriverUserID_postgres(t *testing.T) {
	t.Parallel()
	pool, cleanup := setupPool(t)
	defer cleanup()

	ctx := context.Background()
	tid := testfixtures.SeedTenant(t, pool, "LKUP", "11222333000190")
	userID := testfixtures.SeedUser(t, pool, tid)
	driverID := testfixtures.SeedDriver(t, pool, tid, userID, "active")

	driverRepo := driverinfra.NewRepository(pool)
	adapter := &DriverUserLookupAdapter{Reader: NewDriverBriefReader(driverRepo)}

	got, err := adapter.DriverUserID(ctx, tid, driverID)
	require.NoError(t, err)
	require.Equal(t, userID, got)

	_, err = adapter.DriverUserID(ctx, tid, uuid.New())
	require.Error(t, err)
}

func TestDriverUserLookupAdapter_nilReader(t *testing.T) {
	t.Parallel()
	var adapter *DriverUserLookupAdapter
	got, err := adapter.DriverUserID(context.Background(), uuid.New(), uuid.New())
	require.NoError(t, err)
	require.Equal(t, uuid.Nil, got)
}

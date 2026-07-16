package domain_test

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/simulation/domain"
)

func TestNewRouteSimulation_happyPath(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	clientID := uuid.New()
	routeID := uuid.New()
	createdBy := uuid.New()

	sim, err := domain.NewRouteSimulation(
		tenantID, clientID, "Merge rotas A+B", "desc",
		domain.SimTypeMerge, []uuid.UUID{routeID}, json.RawMessage(`{"max_routes":2}`), createdBy,
	)
	require.NoError(t, err)
	require.NotNil(t, sim)
	assert.Equal(t, domain.StatusGenerated, sim.Status)
	assert.Equal(t, domain.AlgorithmVersionV1, sim.AlgorithmVersion)
	assert.Equal(t, tenantID, sim.TenantID)
	assert.Equal(t, clientID, sim.ClientID)
	assert.Equal(t, []uuid.UUID{routeID}, sim.InputRouteIDs)
}

func TestNewRouteSimulation_validationErrors(t *testing.T) {
	t.Parallel()
	base := func() (uuid.UUID, uuid.UUID, uuid.UUID) {
		return uuid.New(), uuid.New(), uuid.New()
	}

	t.Run("empty name", func(t *testing.T) {
		tenantID, clientID, createdBy := base()
		_, err := domain.NewRouteSimulation(tenantID, clientID, "", "", domain.SimTypeMerge, []uuid.UUID{uuid.New()}, nil, createdBy)
		assert.ErrorIs(t, err, domain.ErrInvalidSimulationName)
	})

	t.Run("no input routes", func(t *testing.T) {
		tenantID, clientID, createdBy := base()
		_, err := domain.NewRouteSimulation(tenantID, clientID, "x", "", domain.SimTypeMerge, nil, nil, createdBy)
		assert.ErrorIs(t, err, domain.ErrEmptyInputRoutes)
	})

	t.Run("invalid type", func(t *testing.T) {
		tenantID, clientID, createdBy := base()
		_, err := domain.NewRouteSimulation(tenantID, clientID, "x", "", domain.SimulationType("bogus"), []uuid.UUID{uuid.New()}, nil, createdBy)
		assert.ErrorIs(t, err, domain.ErrInvalidSimulationType)
	})

	t.Run("nil parameters defaults to empty object", func(t *testing.T) {
		tenantID, clientID, createdBy := base()
		sim, err := domain.NewRouteSimulation(tenantID, clientID, "x", "", domain.SimTypeSplit, []uuid.UUID{uuid.New()}, nil, createdBy)
		require.NoError(t, err)
		assert.JSONEq(t, "{}", string(sim.Parameters))
	})
}

func TestDefaultDisclaimers_notEmpty(t *testing.T) {
	t.Parallel()
	d := domain.DefaultDisclaimers()
	require.GreaterOrEqual(t, len(d), 3)
}

package application

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

func TestValidatePickupSequenceMinDistance_RejectsTooClose(t *testing.T) {
	ordered := []domain.PickupPoint{
		{Lat: -23.550, Lng: -46.630},
		{Lat: -23.5501, Lng: -46.6301},
	}
	err := validatePickupSequenceMinDistance(ordered, 200)
	require.Error(t, err)
	var closeErr *domain.PickupTooCloseError
	require.ErrorAs(t, err, &closeErr)
	assert.Equal(t, 200, closeErr.MinimumM)
}

func TestValidatePickupSequenceMinDistance_AcceptsFarApart(t *testing.T) {
	ordered := []domain.PickupPoint{
		{Lat: -23.550, Lng: -46.630},
		{Lat: -23.560, Lng: -46.640},
	}
	assert.NoError(t, validatePickupSequenceMinDistance(ordered, 200))
}

func TestValidatePickupSequenceMinDistance_ShortCircuit(t *testing.T) {
	assert.NoError(t, validatePickupSequenceMinDistance(nil, 200))
	assert.NoError(t, validatePickupSequenceMinDistance([]domain.PickupPoint{{ID: uuid.New()}}, 0))
}

func TestAppendPickupMinDistanceToLast(t *testing.T) {
	existing := []domain.PickupPoint{{Lat: -23.55, Lng: -46.63}}
	err := appendPickupMinDistanceToLast(existing, -23.55005, -46.63005, 200)
	require.Error(t, err)
	assert.NoError(t, appendPickupMinDistanceToLast(existing, -23.56, -46.64, 200))
	assert.NoError(t, appendPickupMinDistanceToLast(nil, 0, 0, 200))
}

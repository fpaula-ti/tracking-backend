package domain_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

func TestGeocodeQuality_Valid(t *testing.T) {
	t.Parallel()
	assert.True(t, domain.GeocodeNone.Valid())
	assert.True(t, domain.GeocodePartial.Valid())
	assert.True(t, domain.GeocodeOK.Valid())
	assert.False(t, domain.GeocodeQuality("bad").Valid())
}

func TestPassengerStatus_Valid(t *testing.T) {
	t.Parallel()
	assert.True(t, domain.PassengerStatusActive.Valid())
	assert.True(t, domain.PassengerStatusInactive.Valid())
	assert.False(t, domain.PassengerStatus("x").Valid())
}

func TestValidateActivePassengerInvariants(t *testing.T) {
	t.Parallel()
	pickup := uuid.New()
	p := &domain.Passenger{
		Status: domain.PassengerStatusActive, PickupPointID: &pickup, RouteID: nil,
	}
	require.Error(t, p.ValidateActivePassengerInvariants())
	route := uuid.New()
	p.RouteID = &route
	assert.NoError(t, p.ValidateActivePassengerInvariants())
	p.Status = domain.PassengerStatusInactive
	assert.NoError(t, p.ValidateActivePassengerInvariants())
}

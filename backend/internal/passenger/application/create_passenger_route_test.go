package application_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/passenger/application"
	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

func TestCreatePassenger_RouteOnly_NoPickupInTx(t *testing.T) {
	tenantID := uuid.New()
	clientID := uuid.New()
	routeID := uuid.New()
	tx := &fakeTxRepo{nextUserID: uuid.New(), nextPassengerID: uuid.New()}
	rr := &fakeRouteReader{clientID: clientID, vehicleID: uuid.New()}
	vr := &fakeVehicleReader{capacity: 5}

	uc := application.NewCreatePassengerUseCase(newFakePassengerRepo(), &fakePickupRepo{byID: map[uuid.UUID]*domain.PickupPoint{}}, rr, vr, tx)
	out, err := uc.Execute(context.Background(), application.CreatePassengerInput{
		TenantID: tenantID, Name: "SemParada", ClientID: clientID, RouteID: &routeID,
		ResidentialStreet: "Rua A", ResidentialCity: "City", ResidentialState: "SP",
	})
	require.NoError(t, err)
	require.NotNil(t, out)
	require.Len(t, tx.createCalls, 1)
	require.NotNil(t, tx.createCalls[0].RouteID)
	assert.Equal(t, routeID, *tx.createCalls[0].RouteID)
	assert.Nil(t, tx.createCalls[0].PickupPointID)
}

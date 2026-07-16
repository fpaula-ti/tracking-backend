package application_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/dataimport/application"
	dataimportdomain "github.com/FlavioVilaca/tracking/internal/dataimport/domain"
)

func TestRouteImportPreview_MissingVehicle_Blocks(t *testing.T) {
	tenantID := uuid.New()
	clientID := uuid.New()
	plate := "ABC1234"
	deadline := "08:00"
	driverDoc := "12345678901"
	uc := application.NewRouteImportUseCase(
		&fakeLookup{
			vehicle: nil,
			driver:  &dataimportdomain.DriverLookup{ID: uuid.New(), Document: strPtr(driverDoc)},
		},
		nil, nil, nil, nil, nil,
	)
	out, err := uc.Preview(context.Background(), application.RouteImportInput{
		TenantID: tenantID,
		ClientID: clientID,
		Rows: []application.RouteImportRow{{
			RouteCode:           "R1",
			RouteName:           "Rota",
			VehicleLicensePlate: &plate,
			DriverDocument:      &driverDoc,
			ArrivalDeadline:     &deadline,
			PassengerName:       "Ana",
			ResidentialStreet:   strPtr("Rua"),
			ResidentialCity:     strPtr("City"),
			ResidentialState:    strPtr("SP"),
		}},
	})
	require.NoError(t, err)
	assert.False(t, out.CanCommit)
}

func TestRouteImportPreview_ValidRow_CanCommit(t *testing.T) {
	tenantID := uuid.New()
	clientID := uuid.New()
	plate := "ABC1234"
	deadline := "08:00"
	driverDoc := "12345678901"
	uc := application.NewRouteImportUseCase(
		&fakeLookup{
			vehicle: &dataimportdomain.VehicleLookup{ID: uuid.New(), LicensePlate: plate, PassengerCapacity: 40},
			driver:  &dataimportdomain.DriverLookup{ID: uuid.New(), Document: strPtr(driverDoc)},
		},
		nil, nil, nil, nil, nil,
	)
	out, err := uc.Preview(context.Background(), application.RouteImportInput{
		TenantID: tenantID,
		ClientID: clientID,
		Rows: []application.RouteImportRow{{
			RouteCode:           "R1",
			RouteName:           "Rota",
			VehicleLicensePlate: &plate,
			DriverDocument:      &driverDoc,
			ArrivalDeadline:     &deadline,
			PassengerName:       "Ana",
			ResidentialStreet:   strPtr("Rua"),
			ResidentialCity:     strPtr("City"),
			ResidentialState:    strPtr("SP"),
		}},
	})
	require.NoError(t, err)
	assert.True(t, out.CanCommit)
}

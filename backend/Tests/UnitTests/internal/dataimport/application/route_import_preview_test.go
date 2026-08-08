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
	carrierDoc := "11.222.333/0001-81"
	plate := "ABC1234"
	deadline := "08:00"
	driverDoc := "12345678901"
	carrierID := uuid.New()
	uc := application.NewRouteImportUseCase(
		&fakeLookup{
			carrier: &dataimportdomain.CarrierLookup{ID: carrierID},
			vehicle: nil,
			driver:  &dataimportdomain.DriverLookup{ID: uuid.New(), Document: strPtr(driverDoc)},
		},
		nil, nil, nil, nil, nil,
	)
	out, err := uc.Preview(context.Background(), application.RouteImportInput{
		TenantID: tenantID,
		Rows: []application.RouteImportRow{{
			RouteCode:           "R1",
			RouteName:           "Rota",
			CarrierDocument:     strPtr(carrierDoc),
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
	carrierDoc := "11.222.333/0001-81"
	carrierID := uuid.New()
	plate := "ABC1234"
	deadline := "08:00"
	driverDoc := "12345678901"
	vehicleID := uuid.New()
	uc := application.NewRouteImportUseCase(
		&fakeLookup{
			carrier: &dataimportdomain.CarrierLookup{ID: carrierID},
			vehicle: &dataimportdomain.VehicleLookup{ID: vehicleID, LicensePlate: plate, PassengerCapacity: 40, CarrierID: carrierID},
			driver:  &dataimportdomain.DriverLookup{ID: uuid.New(), Document: strPtr(driverDoc)},
		},
		nil, nil, nil, nil, nil,
	)
	out, err := uc.Preview(context.Background(), application.RouteImportInput{
		TenantID: tenantID,
		Rows: []application.RouteImportRow{{
			RouteCode:           "R1",
			RouteName:           "Rota",
			CarrierDocument:     strPtr(carrierDoc),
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

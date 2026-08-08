package domain_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

func TestDomainErrors_Messages(t *testing.T) {
	t.Parallel()
	cause := errors.New("network down")
	cases := []struct {
		err error
		msg string
	}{
		{&domain.ValidationError{Message: "bad field"}, "bad field"},
		{&domain.PassengerNotFoundError{}, "passenger not found"},
		{&domain.PickupPointNotFoundError{}, "pickup point not found"},
		{&domain.ClientMismatchError{}, "passenger client_id does not match route client"},
		{&domain.CapacityExceededError{Capacity: 4, Passengers: 5}, "capacity exceeded: 5 active passengers > 4 capacity"},
		{&domain.PickupTooCloseError{DistanceM: 50, MinimumM: 200}, "pickup too close: 50.0 m < 200 m minimum"},
		{&domain.PickupOutsideRouteAreaError{DistanceM: 9000, MaximumM: 8000}, "pickup outside route area: 9000 m > 8000 m maximum from route anchors"},
		{&domain.PickupPointNoRoadInRadiusError{DistanceM: 120, MaximumM: 80}, "no road within 80 m (nearest 120 m)"},
		{&domain.RoadSnapUnavailableError{Cause: cause}, "road snap unavailable"},
		{&domain.AddressNotFoundError{}, "address not found"},
		{&domain.GeocodeUnavailableError{Cause: cause}, "geocode unavailable"},
		{&domain.PickupHasActivePassengersError{}, "pickup point has active passengers"},
		{&domain.PickupHasLinkedPassengersError{}, "pickup point still has linked passengers"},
		{&domain.CrossTenantReferenceError{Field: "client_id"}, "cross-tenant reference: client_id"},
		{&domain.DuplicatePassengerDocumentError{}, "duplicate passenger document for tenant"},
		{&domain.RouteNotFoundError{}, "route not found"},
		{&domain.PassengerImportCannotCommitError{}, "passenger import cannot be committed: fix preview errors and retry"},
	}
	for _, tc := range cases {
		assert.Equal(t, tc.msg, tc.err.Error())
	}
	var snap *domain.RoadSnapUnavailableError
	require.ErrorAs(t, &domain.RoadSnapUnavailableError{Cause: cause}, &snap)
	assert.Equal(t, cause, errors.Unwrap(snap))
	var geo *domain.GeocodeUnavailableError
	require.ErrorAs(t, &domain.GeocodeUnavailableError{Cause: cause}, &geo)
	assert.Equal(t, cause, errors.Unwrap(geo))
}

package domain

import (
	"errors"
	"testing"
)

func TestSentinelErrors(t *testing.T) {
	t.Parallel()
	if !errors.Is(ErrNoActiveJourney, ErrNoActiveJourney) {
		t.Fatal("ErrNoActiveJourney")
	}
	if !errors.Is(ErrNoOperationalVehicle, ErrNoOperationalVehicle) {
		t.Fatal("ErrNoOperationalVehicle")
	}
	if !errors.Is(ErrCostEventNotFound, ErrCostEventNotFound) {
		t.Fatal("ErrCostEventNotFound")
	}
}

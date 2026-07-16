package domain

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSentinelErrors_Is(t *testing.T) {
	t.Parallel()
	require.True(t, errors.Is(ErrNoActiveJourney, ErrNoActiveJourney))
	require.True(t, errors.Is(ErrTelemetryVehicleUnresolved, ErrTelemetryVehicleUnresolved))
}

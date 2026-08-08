package domain_test

import (
	"errors"
	"testing"

	telemetrydomain "github.com/FlavioVilaca/tracking/internal/telemetry/domain"
	"github.com/stretchr/testify/require"
)

func TestSentinelErrors_Is(t *testing.T) {
	t.Parallel()
	require.True(t, errors.Is(telemetrydomain.ErrNoActiveJourney, telemetrydomain.ErrNoActiveJourney))
	require.True(t, errors.Is(telemetrydomain.ErrTelemetryVehicleUnresolved, telemetrydomain.ErrTelemetryVehicleUnresolved))
}

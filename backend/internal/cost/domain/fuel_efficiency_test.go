package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	costd "github.com/FlavioVilaca/tracking/internal/cost/domain"
)

func TestComputeKmPerLiter(t *testing.T) {
	km, ok := costd.ComputeKmPerLiter(1000, 1100, 50)
	assert.True(t, ok)
	assert.InDelta(t, 2.0, km, 0.001)

	_, ok = costd.ComputeKmPerLiter(1000, 1000, 50)
	assert.False(t, ok)
}

func TestEvaluateFuelEfficiency(t *testing.T) {
	prev := 1000.0
	curr := 1100.0
	liters := 100.0 // 1 km/L
	baseline := []float64{3, 3, 3, 3} // baseline 3 km/L — observed is ~67% below

	draft, ok := costd.EvaluateFuelEfficiency(&prev, curr, liters, baseline)
	assert.True(t, ok)
	assert.NotNil(t, draft)
	assert.Equal(t, costd.FuelAlertSeverityCritical, draft.Severity)
}

func TestEvaluateFuelEfficiency_insufficientBaseline(t *testing.T) {
	prev := 1000.0
	_, ok := costd.EvaluateFuelEfficiency(&prev, 1100, 50, []float64{2, 2})
	assert.False(t, ok)
}

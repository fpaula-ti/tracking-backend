package domain_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"

	"github.com/FlavioVilaca/tracking/internal/recommendation/domain"
)

func TestDetectExcessKm_ignoresLowReliability(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	th := domain.DefaultThresholds()
	from := time.Now().UTC()
	routeLow := uuid.New()
	routeHigh := uuid.New()
	metrics := []domain.RouteKmMetrics{
		{RouteID: routeLow, RouteCode: "L", RealKm: 50, PlannedKm: 20, LowReliability: true},
		{RouteID: routeHigh, RouteCode: "H", RealKm: 50, PlannedKm: 20, LowReliability: false},
		{RouteID: uuid.New(), RouteCode: "N", RealKm: 20, PlannedKm: 20, LowReliability: false},
	}
	insights := domain.DetectExcessKm(tenantID, metrics, th, from, from.Add(time.Hour), "job")
	for _, ins := range insights {
		assert.NotEqual(t, routeLow, ins.RelatedRouteIDs[0])
	}
}

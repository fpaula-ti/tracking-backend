package domain_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/recommendation/domain"
)

func TestDetectLowOccupancy_generatesInsightBelowThreshold(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	routeID := uuid.New()
	clientID := uuid.New()
	th := domain.DefaultThresholds()
	from := time.Now().UTC()
	until := from.Add(24 * time.Hour)
	occ := []domain.RouteOccupancy{{
		RouteID: routeID, ClientID: clientID, RouteCode: "R-01",
		ActivePassengers: 5, VehicleCapacity: 20,
	}}
	insights := domain.DetectLowOccupancy(tenantID, occ, th, from, until, "job-1")
	require.Len(t, insights, 1)
	assert.Equal(t, domain.InsightLowOccupancy, insights[0].InsightType)
	assertMetricsPresent(t, insights[0].Context)
}

func TestDetectLowOccupancy_skipsAboveThreshold(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	th := domain.DefaultThresholds()
	from := time.Now().UTC()
	occ := []domain.RouteOccupancy{{
		RouteID: uuid.New(), RouteCode: "R-02",
		ActivePassengers: 18, VehicleCapacity: 20,
	}}
	insights := domain.DetectLowOccupancy(tenantID, occ, th, from, from.Add(time.Hour), "job")
	assert.Empty(t, insights)
}

func TestDetectGeoOverlap_skipsDifferentTimeWindows(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	th := domain.DefaultThresholds()
	from := time.Now().UTC()
	base := time.Date(2026, 1, 1, 6, 0, 0, 0, time.UTC)
	routes := []domain.RouteWithPickups{
		{
			RouteID: uuid.New(), ClientID: uuid.New(), RouteCode: "A",
			ArrivalDeadline: base,
			Pickups:         []domain.LatLng{{Lat: -23.5, Lng: -46.6}},
		},
		{
			RouteID: uuid.New(), ClientID: uuid.New(), RouteCode: "B",
			ArrivalDeadline: base.Add(2 * time.Hour),
			Pickups:         []domain.LatLng{{Lat: -23.5001, Lng: -46.6001}},
		},
	}
	insights := domain.DetectGeoOverlap(tenantID, routes, th, from, from.Add(time.Hour), "job")
	assert.Empty(t, insights)
}

func TestDetectGeoOverlap_detectsWhenTimeWindowMatches(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	th := domain.DefaultThresholds()
	from := time.Now().UTC()
	base := time.Date(2026, 1, 1, 6, 0, 0, 0, time.UTC)
	samePickups := []domain.LatLng{
		{Lat: -23.5, Lng: -46.6},
		{Lat: -23.5001, Lng: -46.6001},
		{Lat: -23.5002, Lng: -46.6002},
	}
	routes := []domain.RouteWithPickups{
		{RouteID: uuid.New(), ClientID: uuid.New(), RouteCode: "A", ArrivalDeadline: base, Pickups: samePickups},
		{RouteID: uuid.New(), ClientID: uuid.New(), RouteCode: "B", ArrivalDeadline: base.Add(10 * time.Minute), Pickups: samePickups},
	}
	insights := domain.DetectGeoOverlap(tenantID, routes, th, from, from.Add(time.Hour), "job")
	require.NotEmpty(t, insights)
	assertMetricsPresent(t, insights[0].Context)
}

func TestDetectHighCostPerKm_ignoresLowReliability(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	th := domain.DefaultThresholds()
	from := time.Now().UTC()
	routeLow := uuid.New()
	routeHigh := uuid.New()
	metrics := []domain.RouteMetrics{
		{RouteID: routeLow, RouteCode: "L", CostPerKm: decimal.NewFromFloat(1), UsefulKm: decimal.NewFromInt(10), LowReliability: true},
		{RouteID: routeHigh, RouteCode: "H", CostPerKm: decimal.NewFromFloat(1), UsefulKm: decimal.NewFromInt(10), LowReliability: false},
		{RouteID: uuid.New(), RouteCode: "N", CostPerKm: decimal.NewFromFloat(1), UsefulKm: decimal.NewFromInt(10), LowReliability: false},
	}
	insights := domain.DetectHighCostPerKm(tenantID, metrics, th, from, from.Add(time.Hour), "job")
	for _, ins := range insights {
		assert.NotEqual(t, routeLow, ins.RelatedRouteIDs[0])
	}
}

func TestDetectOversizedVehicle(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	th := domain.DefaultThresholds()
	from := time.Now().UTC()
	occ := []domain.RouteOccupancy{{
		RouteID: uuid.New(), ClientID: uuid.New(), RouteCode: "BIG",
		ActivePassengers: 2, VehicleCapacity: 20,
	}}
	insights := domain.DetectOversizedVehicle(tenantID, occ, th, from, from.Add(time.Hour), "job")
	require.Len(t, insights, 1)
	assert.Equal(t, domain.InsightOversizedVehicle, insights[0].InsightType)
}

func TestInsightSummaryNoPII(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	th := domain.DefaultThresholds()
	from := time.Now().UTC()
	occ := []domain.RouteOccupancy{{
		RouteID: uuid.New(), ClientID: uuid.New(), RouteCode: "R-PII",
		ActivePassengers: 3, VehicleCapacity: 20,
	}}
	for _, ins := range domain.DetectLowOccupancy(tenantID, occ, th, from, from.Add(time.Hour), "job") {
		assert.NoError(t, domain.AssertNoPII(ins.Title))
		assert.NoError(t, domain.AssertNoPII(ins.Summary))
	}
}

func TestHaversineMeters_samePoint(t *testing.T) {
	t.Parallel()
	d := domain.HaversineMeters(-23.5, -46.6, -23.5, -46.6)
	assert.InDelta(t, 0, d, 0.001)
}

func assertMetricsPresent(t *testing.T, raw json.RawMessage) {
	t.Helper()
	var ctx domain.InsightContext
	require.NoError(t, json.Unmarshal(raw, &ctx))
	assert.NotEmpty(t, ctx.Metrics)
	assert.NotEmpty(t, ctx.ThresholdsUsed)
}

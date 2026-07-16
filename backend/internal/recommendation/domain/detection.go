package domain

import (
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type RouteMetrics struct {
	RouteID        uuid.UUID
	VehicleID      uuid.UUID
	ClientID       uuid.UUID
	RouteCode      string
	CostPerKm      decimal.Decimal
	UsefulKm       decimal.Decimal
	LowReliability bool
}

type RouteOccupancy struct {
	RouteID          uuid.UUID
	VehicleID        uuid.UUID
	ClientID         uuid.UUID
	RouteCode        string
	ActivePassengers int
	VehicleCapacity  int
}

type LatLng struct {
	Lat float64
	Lng float64
}

type RouteWithPickups struct {
	RouteID         uuid.UUID
	VehicleID       uuid.UUID
	ClientID        uuid.UUID
	RouteCode       string
	ArrivalDeadline time.Time
	Pickups         []LatLng
}

func DetectLowOccupancy(
	tenantID uuid.UUID,
	occ []RouteOccupancy,
	th Thresholds,
	from, until time.Time,
	jobID string,
) []Insight {
	var insights []Insight
	for _, o := range occ {
		if o.VehicleCapacity <= 0 {
			continue
		}
		pct := float64(o.ActivePassengers) / float64(o.VehicleCapacity) * 100
		if pct >= th.LowOccupancyPct {
			continue
		}
		impact := estimateOccupancyImpact(o, pct)
		metrics := map[string]any{
			"active_passengers":  o.ActivePassengers,
			"vehicle_capacity":   o.VehicleCapacity,
			"occupancy_pct":      pct,
			"threshold_pct":      th.LowOccupancyPct,
			"window_days":        th.WindowDays,
			"route_code":         o.RouteCode,
		}
		prefill := BuildSimulationPrefill(o.ClientID, "merge", []uuid.UUID{o.RouteID})
		ctx := BuildContext(metrics, th, prefill, nil)
		title := fmt.Sprintf("Rota %s com baixa ocupação (%.0f%%)", o.RouteCode, pct)
		summary := fmt.Sprintf(
			"Ocupação atual de %.0f%% (limiar %.0f%%). Considere fundir com rota vizinha.",
			pct, th.LowOccupancyPct,
		)
		ins, err := NewInsight(
			tenantID, InsightLowOccupancy, SeverityFromOccupancy(pct, th),
			title, summary, ctx, []uuid.UUID{o.RouteID}, from, until,
		)
		if err != nil {
			continue
		}
		ins.EstimatedImpactScore = &impact
		ins.BatchJobID = jobID
		insights = append(insights, *ins)
	}
	return insights
}

func DetectHighCostPerKm(
	tenantID uuid.UUID,
	metrics []RouteMetrics,
	th Thresholds,
	from, until time.Time,
	jobID string,
) []Insight {
	reliable := make([]RouteMetrics, 0, len(metrics))
	for _, m := range metrics {
		if m.LowReliability {
			continue
		}
		if m.UsefulKm.IsZero() || m.CostPerKm.IsZero() {
			continue
		}
		reliable = append(reliable, m)
	}
	if len(reliable) == 0 {
		return nil
	}
	mean, stdDev := fleetCostStats(reliable)
	if mean <= 0 {
		return nil
	}
	threshold := mean + th.HighCostStdDevFactor*stdDev

	var insights []Insight
	for _, m := range reliable {
		cpk, _ := m.CostPerKm.Float64()
		if cpk <= threshold {
			continue
		}
		ratio := cpk / mean
		impact := cpk - mean
		metricsMap := map[string]any{
			"cost_per_km":        cpk,
			"fleet_mean_cost_km": mean,
			"fleet_stddev":       stdDev,
			"threshold_cost_km":  threshold,
			"route_code":         m.RouteCode,
		}
		prefill := BuildSimulationPrefill(m.ClientID, "reorganization", []uuid.UUID{m.RouteID})
		ctx := BuildContext(metricsMap, th, prefill, nil)
		title := fmt.Sprintf("Rota %s com custo/km elevado", m.RouteCode)
		summary := fmt.Sprintf(
			"Custo/km de R$ %.2f acima da média da frota (R$ %.2f). Revise rota e abastecimentos.",
			cpk, mean,
		)
		ins, err := NewInsight(
			tenantID, InsightHighCostPerKm, SeverityFromCostRatio(ratio),
			title, summary, ctx, []uuid.UUID{m.RouteID}, from, until,
		)
		if err != nil {
			continue
		}
		ins.EstimatedImpactScore = &impact
		ins.BatchJobID = jobID
		insights = append(insights, *ins)
	}
	return insights
}

func DetectGeoOverlap(
	tenantID uuid.UUID,
	routes []RouteWithPickups,
	th Thresholds,
	from, until time.Time,
	jobID string,
) []Insight {
	window := time.Duration(th.TimeWindowMinutes) * time.Minute
	var insights []Insight
	for i := 0; i < len(routes); i++ {
		for j := i + 1; j < len(routes); j++ {
			if !SimilarTimeWindow(routes[i].ArrivalDeadline, routes[j].ArrivalDeadline, window) {
				continue
			}
			overlap := countClosePickupPoints(routes[i].Pickups, routes[j].Pickups, th.OverlapDistanceM)
			if overlap < th.MinOverlapPoints {
				continue
			}
			routeIDs := SortRouteIDs([]uuid.UUID{routes[i].RouteID, routes[j].RouteID})
			clientID := routes[i].ClientID
			if clientID != routes[j].ClientID {
				clientID = routes[i].ClientID
			}
			metricsMap := map[string]any{
				"overlap_points":      overlap,
				"min_overlap_points":  th.MinOverlapPoints,
				"overlap_distance_m":  th.OverlapDistanceM,
				"time_window_minutes": th.TimeWindowMinutes,
				"route_code_a":        routes[i].RouteCode,
				"route_code_b":        routes[j].RouteCode,
			}
			prefill := BuildSimulationPrefill(clientID, "merge", routeIDs)
			ctx := BuildContext(metricsMap, th, prefill, []uuid.UUID{routes[i].RouteID, routes[j].RouteID})
			title := fmt.Sprintf("Sobreposição geográfica: %s e %s", routes[i].RouteCode, routes[j].RouteCode)
			summary := fmt.Sprintf(
				"%d pontos de coleta a menos de %.0fm entre rotas com horários compatíveis.",
				overlap, th.OverlapDistanceM,
			)
			ins, err := NewInsight(
				tenantID, InsightGeoOverlap, SeverityWarning,
				title, summary, ctx, routeIDs, from, until,
			)
			if err != nil {
				continue
			}
			impact := float64(overlap)
			ins.EstimatedImpactScore = &impact
			ins.BatchJobID = jobID
			insights = append(insights, *ins)
		}
	}
	return insights
}

func DetectOversizedVehicle(
	tenantID uuid.UUID,
	occ []RouteOccupancy,
	th Thresholds,
	from, until time.Time,
	jobID string,
) []Insight {
	var insights []Insight
	for _, o := range occ {
		if o.VehicleCapacity <= 0 {
			continue
		}
		sparePct := float64(o.VehicleCapacity-o.ActivePassengers) / float64(o.VehicleCapacity) * 100
		if sparePct < th.OversizedSparePct {
			continue
		}
		metricsMap := map[string]any{
			"active_passengers": o.ActivePassengers,
			"vehicle_capacity":  o.VehicleCapacity,
			"spare_capacity_pct": sparePct,
			"threshold_spare_pct": th.OversizedSparePct,
			"route_code":        o.RouteCode,
		}
		prefill := BuildSimulationPrefill(o.ClientID, "vehicle_change", []uuid.UUID{o.RouteID})
		ctx := BuildContext(metricsMap, th, prefill, nil)
		title := fmt.Sprintf("Veículo superdimensionado na rota %s", o.RouteCode)
		summary := fmt.Sprintf(
			"Capacidade ociosa de %.0f%% (%d/%d lugares). Considere veículo menor.",
			sparePct, o.ActivePassengers, o.VehicleCapacity,
		)
		ins, err := NewInsight(
			tenantID, InsightOversizedVehicle, SeverityFromSparePct(sparePct, th),
			title, summary, ctx, []uuid.UUID{o.RouteID}, from, until,
		)
		if err != nil {
			continue
		}
		impact := sparePct
		ins.EstimatedImpactScore = &impact
		ins.BatchJobID = jobID
		insights = append(insights, *ins)
	}
	return insights
}

func SimilarTimeWindow(a, b time.Time, window time.Duration) bool {
	diff := a.Sub(b)
	if diff < 0 {
		diff = -diff
	}
	return diff <= window
}

func countClosePickupPoints(a, b []LatLng, maxDistM float64) int {
	count := 0
	for _, pa := range a {
		for _, pb := range b {
			if HaversineMeters(pa.Lat, pa.Lng, pb.Lat, pb.Lng) <= maxDistM {
				count++
			}
		}
	}
	return count
}

// HaversineMeters returns great-circle distance in meters (pure, no external deps).
func HaversineMeters(lat1, lng1, lat2, lng2 float64) float64 {
	const earthRadiusM = 6371000
	rad := math.Pi / 180
	φ1 := lat1 * rad
	φ2 := lat2 * rad
	dφ := (lat2 - lat1) * rad
	dλ := (lng2 - lng1) * rad
	a := math.Sin(dφ/2)*math.Sin(dφ/2) +
		math.Cos(φ1)*math.Cos(φ2)*math.Sin(dλ/2)*math.Sin(dλ/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	return earthRadiusM * c
}

func fleetCostStats(metrics []RouteMetrics) (mean, stdDev float64) {
	if len(metrics) == 0 {
		return 0, 0
	}
	sum := 0.0
	for _, m := range metrics {
		v, _ := m.CostPerKm.Float64()
		sum += v
	}
	mean = sum / float64(len(metrics))
	if len(metrics) == 1 {
		return mean, 0
	}
	variance := 0.0
	for _, m := range metrics {
		v, _ := m.CostPerKm.Float64()
		d := v - mean
		variance += d * d
	}
	variance /= float64(len(metrics))
	return mean, math.Sqrt(variance)
}

func estimateOccupancyImpact(o RouteOccupancy, pct float64) float64 {
	if o.VehicleCapacity <= 0 {
		return 0
	}
	return float64(o.VehicleCapacity-o.ActivePassengers) * (thLowOccupancyFactor(pct))
}

func thLowOccupancyFactor(pct float64) float64 {
	return (100 - pct) / 100
}

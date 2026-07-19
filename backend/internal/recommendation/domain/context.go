package domain

import (
	"encoding/json"

	"github.com/google/uuid"
)

// InsightContext holds structured JSON for recommendation_insights.context (RN-15.6, D8).
type InsightContext struct {
	Metrics           map[string]any `json:"metrics"`
	ThresholdsUsed    map[string]any `json:"thresholds_used"`
	SimulationPrefill map[string]any `json:"simulation_prefill,omitempty"`
	OverlapRoutePair  []string       `json:"overlap_route_pair,omitempty"`
	DismissNote       string         `json:"dismiss_note,omitempty"`
}

func BuildContext(
	metrics map[string]any,
	th Thresholds,
	prefill map[string]any,
	overlapPair []uuid.UUID,
) json.RawMessage {
	ctx := InsightContext{
		Metrics:        metrics,
		ThresholdsUsed: thresholdsToMap(th),
	}
	if len(prefill) > 0 {
		ctx.SimulationPrefill = prefill
	}
	if len(overlapPair) == 2 {
		ctx.OverlapRoutePair = []string{overlapPair[0].String(), overlapPair[1].String()}
	}
	b, _ := json.Marshal(ctx)
	return b
}

func BuildSimulationPrefill(simType string, routeIDs []uuid.UUID) map[string]any {
	ids := make([]string, len(routeIDs))
	for i, id := range routeIDs {
		ids[i] = id.String()
	}
	return map[string]any{
		"simulation_type": simType,
		"input_route_ids": ids,
	}
}

func thresholdsToMap(th Thresholds) map[string]any {
	return map[string]any{
		"low_occupancy_pct":        th.LowOccupancyPct,
		"window_days":              th.WindowDays,
		"excess_km_stddev_factor":  th.ExcessKmStdDevFactor,
		"excess_planned_ratio":     th.ExcessPlannedRatio,
		"overlap_distance_m":       th.OverlapDistanceM,
		"min_overlap_points":       th.MinOverlapPoints,
		"time_window_minutes":      th.TimeWindowMinutes,
		"oversized_spare_pct":      th.OversizedSparePct,
	}
}

func MergeDismissNote(existing json.RawMessage, note string) json.RawMessage {
	if note == "" {
		return existing
	}
	var m map[string]any
	if len(existing) > 0 {
		_ = json.Unmarshal(existing, &m)
	}
	if m == nil {
		m = map[string]any{}
	}
	m["dismiss_note"] = note
	b, _ := json.Marshal(m)
	return b
}

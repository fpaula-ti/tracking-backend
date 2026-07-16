package domain

import "time"

const routeExecStatusInProgress = "in_progress"

// ComputeMarkerStatus derives ok vs at_risk per product rules (snapshot MVP).
//
// cutoffUTC is inclusive latest acceptable ETA instant (deadline + buffer window end).
func ComputeMarkerStatus(
	execStatus string,
	hasLatLng bool,
	positionStale bool,
	etaUTC *time.Time,
	cutoffUTC time.Time,
	_ time.Time,
) MarkerStatus {
	if execStatus != routeExecStatusInProgress {
		return MarkerStatusAtRisk
	}
	if !hasLatLng {
		return MarkerStatusAtRisk
	}
	if positionStale {
		return MarkerStatusAtRisk
	}
	if etaUTC == nil {
		return MarkerStatusAtRisk
	}
	if etaUTC.After(cutoffUTC) {
		return MarkerStatusAtRisk
	}
	return MarkerStatusOK
}

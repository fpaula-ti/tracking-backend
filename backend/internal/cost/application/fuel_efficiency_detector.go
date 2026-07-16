package application

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"

	costd "github.com/FlavioVilaca/tracking/internal/cost/domain"
)

// FuelEfficiencyDetector runs synchronous km/L anomaly detection after fuel events.
type FuelEfficiencyDetector struct {
	repo   costd.Repository
	alerts costd.FuelAlertRepository
}

func NewFuelEfficiencyDetector(repo costd.Repository, alerts costd.FuelAlertRepository) *FuelEfficiencyDetector {
	return &FuelEfficiencyDetector{repo: repo, alerts: alerts}
}

// TryDetectAfterFuelSupply evaluates and persists an alert; errors are logged, never returned to caller.
func (d *FuelEfficiencyDetector) TryDetectAfterFuelSupply(
	ctx context.Context,
	tenantID, vehicleID uuid.UUID,
	prevOdometer *float64,
	currOdometer, liters float64,
	costEventID uuid.UUID,
) {
	if d == nil || d.alerts == nil {
		return
	}
	samples, err := d.alerts.ListRecentFuelKmPerLiter(ctx, tenantID, vehicleID, costd.FuelBaselineMaxSamples)
	if err != nil {
		slog.Warn("fuel efficiency baseline query failed", "err", err, "vehicle_id", vehicleID)
		return
	}
	draft, ok := costd.EvaluateFuelEfficiency(prevOdometer, currOdometer, liters, samples)
	if !ok || draft == nil {
		return
	}
	alert := costd.FuelEfficiencyAlert{
		ID:                 uuid.New(),
		TenantID:           tenantID,
		VehicleID:          vehicleID,
		CostEventID:        costEventID,
		KmPerLiter:         draft.KmPerLiter,
		BaselineKmPerLiter: draft.BaselineKmPerLiter,
		DeviationPct:       draft.DeviationPct,
		Severity:           draft.Severity,
		Status:             costd.FuelAlertStatusPending,
		CreatedAt:          time.Now().UTC(),
	}
	if err := d.alerts.InsertAlert(ctx, alert); err != nil {
		slog.Warn("fuel efficiency alert insert failed", "err", err, "cost_event_id", costEventID)
	}
}

// MarkAlertCorrectedForCostEvent marks pending alerts corrected when fuel event is reversed/adjusted.
func (d *FuelEfficiencyDetector) MarkAlertCorrectedForCostEvent(ctx context.Context, tenantID, costEventID uuid.UUID) {
	if d == nil || d.alerts == nil {
		return
	}
	if err := d.alerts.MarkCorrectedByCostEvent(ctx, tenantID, costEventID); err != nil {
		slog.Warn("fuel alert correction mark failed", "err", err, "cost_event_id", costEventID)
	}
}

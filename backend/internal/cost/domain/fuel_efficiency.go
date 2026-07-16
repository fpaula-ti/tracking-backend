package domain

import (
	"context"
	"math"
	"time"

	"github.com/google/uuid"
)

const (
	FuelBaselineMinSamples   = 3
	FuelBaselineMaxSamples   = 10
	FuelDeviationWarningPct  = 25.0
	FuelDeviationCriticalPct = 50.0
)

// FuelAlertSeverity classifies consumption anomaly severity.
type FuelAlertSeverity string

const (
	FuelAlertSeverityWarning  FuelAlertSeverity = "warning"
	FuelAlertSeverityCritical FuelAlertSeverity = "critical"
)

// FuelAlertStatus tracks alert workflow state.
type FuelAlertStatus string

const (
	FuelAlertStatusPending   FuelAlertStatus = "pending"
	FuelAlertStatusReviewed  FuelAlertStatus = "reviewed"
	FuelAlertStatusCorrected FuelAlertStatus = "corrected"
)

// FuelEfficiencyAlert is a persisted km/L anomaly tied to a fuel_supply event.
type FuelEfficiencyAlert struct {
	ID                  uuid.UUID
	TenantID            uuid.UUID
	VehicleID           uuid.UUID
	CostEventID         uuid.UUID
	KmPerLiter          float64
	BaselineKmPerLiter  float64
	DeviationPct        float64
	Severity            FuelAlertSeverity
	Status              FuelAlertStatus
	ReviewedBy          *uuid.UUID
	ReviewedAt          *time.Time
	ReviewNote          *string
	CreatedAt           time.Time
}

// FuelAlertListFilter filters fuel efficiency alerts.
type FuelAlertListFilter struct {
	VehicleID *uuid.UUID
	Status    *FuelAlertStatus
	Severity  *FuelAlertSeverity
	Page      int
	PerPage   int
}

// ComputeKmPerLiter returns km traveled per liter between two odometer readings.
func ComputeKmPerLiter(prevOdometer, currOdometer, liters float64) (float64, bool) {
	if liters <= 0 || currOdometer <= prevOdometer {
		return 0, false
	}
	return (currOdometer - prevOdometer) / liters, true
}

// AverageKmPerLiter returns the mean of samples; false if empty.
func AverageKmPerLiter(samples []float64) (float64, bool) {
	if len(samples) == 0 {
		return 0, false
	}
	var sum float64
	for _, s := range samples {
		sum += s
	}
	return sum / float64(len(samples)), true
}

// DeviationPctBelowBaseline returns how far below baseline the observed km/L is (positive = worse).
func DeviationPctBelowBaseline(observed, baseline float64) float64 {
	if baseline <= 0 || observed <= 0 {
		return 0
	}
	if observed >= baseline {
		return 0
	}
	return (baseline - observed) / baseline * 100
}

// ClassifyFuelDeviation maps deviation percentage to severity; empty if within tolerance.
func ClassifyFuelDeviation(deviationPct float64) (FuelAlertSeverity, bool) {
	if deviationPct <= 0 {
		return "", false
	}
	if deviationPct >= FuelDeviationCriticalPct {
		return FuelAlertSeverityCritical, true
	}
	if deviationPct >= FuelDeviationWarningPct {
		return FuelAlertSeverityWarning, true
	}
	return "", false
}

// EvaluateFuelEfficiency decides whether an alert should be created.
func EvaluateFuelEfficiency(prevOdometer *float64, currOdometer, liters float64, baselineSamples []float64) (*FuelEfficiencyAlertDraft, bool) {
	if prevOdometer == nil {
		return nil, false
	}
	kmPerL, ok := ComputeKmPerLiter(*prevOdometer, currOdometer, liters)
	if !ok || kmPerL <= 0 || math.IsNaN(kmPerL) || math.IsInf(kmPerL, 0) {
		return nil, false
	}
	if len(baselineSamples) < FuelBaselineMinSamples {
		return nil, false
	}
	baseline, ok := AverageKmPerLiter(baselineSamples)
	if !ok || baseline <= 0 {
		return nil, false
	}
	dev := DeviationPctBelowBaseline(kmPerL, baseline)
	sev, should := ClassifyFuelDeviation(dev)
	if !should {
		return nil, false
	}
	return &FuelEfficiencyAlertDraft{
		KmPerLiter:         kmPerL,
		BaselineKmPerLiter: baseline,
		DeviationPct:       dev,
		Severity:           sev,
	}, true
}

// FuelEfficiencyAlertDraft is input to persist an alert after fuel event insert.
type FuelEfficiencyAlertDraft struct {
	KmPerLiter         float64
	BaselineKmPerLiter float64
	DeviationPct       float64
	Severity           FuelAlertSeverity
}

// FuelAlertRepository persists fuel efficiency alerts.
type FuelAlertRepository interface {
	InsertAlert(ctx context.Context, alert FuelEfficiencyAlert) error
	ListAlerts(ctx context.Context, tenantID uuid.UUID, f FuelAlertListFilter) ([]FuelEfficiencyAlert, int64, error)
	GetAlertByID(ctx context.Context, tenantID, id uuid.UUID) (FuelEfficiencyAlert, error)
	UpdateAlertStatus(ctx context.Context, tenantID, id uuid.UUID, status FuelAlertStatus, reviewedBy *uuid.UUID, note *string) error
	MarkCorrectedByCostEvent(ctx context.Context, tenantID, costEventID uuid.UUID) error
	CountPending(ctx context.Context, tenantID uuid.UUID) (int64, error)
	ListRecentFuelKmPerLiter(ctx context.Context, tenantID, vehicleID uuid.UUID, limit int) ([]float64, error)
}

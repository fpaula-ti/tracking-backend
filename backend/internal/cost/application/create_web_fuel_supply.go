package application

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	auditdomain "github.com/FlavioVilaca/tracking/internal/audit/domain"
	costd "github.com/FlavioVilaca/tracking/internal/cost/domain"
)

// CreateWebFuelSupplyInput is validated web fuel payload.
type CreateWebFuelSupplyInput struct {
	VehicleID     uuid.UUID
	Liters        float64
	OdometerKm    float64
	OccurredAt    time.Time
	StationName   *string
	InvoiceRef    *string
	OccurrenceID  *uuid.UUID
	ClientEventID uuid.UUID
}

// CreateWebFuelSupplyUseCase records fuel from the office (web).
type CreateWebFuelSupplyUseCase struct {
	repo     costd.Repository
	audit    auditdomain.Recorder
	detector *FuelEfficiencyDetector
}

func NewCreateWebFuelSupplyUseCase(repo costd.Repository, audit auditdomain.Recorder, detector *FuelEfficiencyDetector) *CreateWebFuelSupplyUseCase {
	return &CreateWebFuelSupplyUseCase{repo: repo, audit: audit, detector: detector}
}

// Execute inserts or returns idempotent row (RN-12.1 rejects odometer regression).
func (uc *CreateWebFuelSupplyUseCase) Execute(ctx context.Context, tenantID, createdBy uuid.UUID, in CreateWebFuelSupplyInput) (costd.CostEvent, bool, error) {
	if uc == nil || uc.repo == nil {
		return costd.CostEvent{}, false, errNilUseCase
	}
	if in.Liters <= 0 || in.OdometerKm < 0 {
		return costd.CostEvent{}, false, &BusinessRuleViolation{Code: "INVALID_FUEL_INPUT", Message: "liters must be positive; odometer_km must be non-negative"}
	}

	last, err := uc.repo.GetLastFuelOdometerKm(ctx, tenantID, in.VehicleID)
	if err != nil {
		return costd.CostEvent{}, false, err
	}
	if err := validateFuelOdometerNotRegression(last, in.OdometerKm); err != nil {
		return costd.CostEvent{}, false, err
	}

	payload := map[string]any{
		"liters":      in.Liters,
		"odometer_km": in.OdometerKm,
	}
	if in.StationName != nil {
		payload["station_name"] = *in.StationName
	}
	if in.InvoiceRef != nil {
		payload["invoice_ref"] = *in.InvoiceRef
	}
	if in.OccurrenceID != nil {
		payload["occurrence_id"] = in.OccurrenceID.String()
	}
	pb, err := json.Marshal(payload)
	if err != nil {
		return costd.CostEvent{}, false, err
	}

	ev := costd.CostEvent{
		ID:            uuid.New(),
		TenantID:      tenantID,
		VehicleID:     in.VehicleID,
		EventType:     costd.EventFuelSupply,
		OccurredAt:    in.OccurredAt.UTC(),
		Amount:        "0",
		Currency:      "BRL",
		Source:        "web",
		CreatedBy:     createdBy,
		Payload:       pb,
		ClientEventID: in.ClientEventID,
	}
	out, created, err := uc.repo.InsertOrGet(ctx, ev)
	if err == nil && created {
		recordCostAudit(ctx, uc.audit, tenantID, createdBy, out.ID, string(out.EventType), map[string]any{"vehicle_id": in.VehicleID.String()})
		if uc.detector != nil {
			uc.detector.TryDetectAfterFuelSupply(ctx, tenantID, in.VehicleID, last, in.OdometerKm, in.Liters, out.ID)
		}
	}
	return out, created, err
}

package application

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/google/uuid"

	costd "github.com/FlavioVilaca/tracking/internal/cost/domain"
	auditdomain "github.com/FlavioVilaca/tracking/internal/audit/domain"
)

// CreateDriverFuelLogInput is validated driver fuel payload (no vehicle_id).
type CreateDriverFuelLogInput struct {
	Liters        float64
	OdometerKm    float64
	OccurredAt    time.Time
	StationName   *string
	InvoiceRef    *string
	ReceiptS3Key  *string
	ClientEventID uuid.UUID
}

// CreateDriverFuelLogUseCase records fuel from the driver app (RN-12.7, RN-12.10).
type CreateDriverFuelLogUseCase struct {
	repo     costd.Repository
	veh      costd.DriverFuelVehicleResolver
	audit    auditdomain.Recorder
	detector *FuelEfficiencyDetector
}

func NewCreateDriverFuelLogUseCase(repo costd.Repository, veh costd.DriverFuelVehicleResolver, audit auditdomain.Recorder, detector *FuelEfficiencyDetector) *CreateDriverFuelLogUseCase {
	return &CreateDriverFuelLogUseCase{repo: repo, veh: veh, audit: audit, detector: detector}
}

// Execute resolves vehicle_id on the server, applies RN-12.1 (reject odometer regression), inserts or returns idempotent row.
func (uc *CreateDriverFuelLogUseCase) Execute(ctx context.Context, tenantID, driverID, createdByUserID uuid.UUID, in CreateDriverFuelLogInput) (costd.CostEvent, bool, error) {
	if uc == nil || uc.repo == nil || uc.veh == nil {
		return costd.CostEvent{}, false, errNilUseCase
	}
	if in.Liters <= 0 || in.OdometerKm < 0 {
		return costd.CostEvent{}, false, &BusinessRuleViolation{Code: "INVALID_FUEL_INPUT", Message: "liters must be positive; odometer_km must be non-negative"}
	}

	vehicleID, err := uc.veh.ResolveVehicleForDriverFuelLog(ctx, tenantID, driverID)
	if err != nil {
		return costd.CostEvent{}, false, err
	}

	last, err := uc.repo.GetLastFuelOdometerKm(ctx, tenantID, vehicleID)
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
	if in.ReceiptS3Key != nil {
		payload["receipt_s3_key"] = *in.ReceiptS3Key
	}

	pb, err := json.Marshal(payload)
	if err != nil {
		return costd.CostEvent{}, false, err
	}

	ev := costd.CostEvent{
		ID:            uuid.New(),
		TenantID:      tenantID,
		VehicleID:     vehicleID,
		EventType:     costd.EventFuelSupply,
		OccurredAt:    in.OccurredAt.UTC(),
		Amount:        "0",
		Currency:      "BRL",
		Source:        "app_driver",
		CreatedBy:     createdByUserID,
		Payload:       pb,
		ClientEventID: in.ClientEventID,
	}

	out, created, err := uc.repo.InsertOrGet(ctx, ev)
	if err == nil && created {
		recordCostAudit(ctx, uc.audit, tenantID, createdByUserID, out.ID, string(out.EventType), map[string]any{"vehicle_id": vehicleID.String(), "driver_id": driverID.String()})
		if uc.detector != nil {
			uc.detector.TryDetectAfterFuelSupply(ctx, tenantID, vehicleID, last, in.OdometerKm, in.Liters, out.ID)
		}
	}
	return out, created, err
}

var errNilUseCase = errors.New("cost use case not initialized")

func formatMoney(v float64) string {
	return strconv.FormatFloat(v, 'f', 2, 64)
}

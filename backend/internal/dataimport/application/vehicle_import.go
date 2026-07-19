package application

import (
	"context"
	"strings"

	"github.com/FlavioVilaca/tracking/internal/dataimport/domain"
	vehicleapp "github.com/FlavioVilaca/tracking/internal/vehicle/application"
	"github.com/google/uuid"
)

type VehicleImportUseCase struct {
	lookup   domain.LookupReader
	createUC *vehicleapp.CreateVehicleUseCase
	updateUC *vehicleapp.UpdateVehicleUseCase
}

func NewVehicleImportUseCase(
	lookup domain.LookupReader,
	createUC *vehicleapp.CreateVehicleUseCase,
	updateUC *vehicleapp.UpdateVehicleUseCase,
) *VehicleImportUseCase {
	return &VehicleImportUseCase{lookup: lookup, createUC: createUC, updateUC: updateUC}
}

func (uc *VehicleImportUseCase) Preview(ctx context.Context, in VehicleImportInput) (*PreviewOutput, error) {
	if err := validateRowsLimit("rows", len(in.Rows)); err != nil {
		return nil, err
	}

	seen := map[string]int{}
	rows := make([]PreviewRow, 0, len(in.Rows))
	blockingCount := 0
	for i, row := range in.Rows {
		item := PreviewRow{RowIndex: i, Errors: make([]string, 0)}
		plate := strings.TrimSpace(row.LicensePlate)
		if plate == "" {
			item.Blocking = true
			item.Errors = append(item.Errors, "license_plate is required")
		}
		if row.PassengerCapacity == nil {
			item.Blocking = true
			item.Errors = append(item.Errors, "passenger_capacity is required")
		} else if *row.PassengerCapacity < 1 || *row.PassengerCapacity > 200 {
			item.Blocking = true
			item.Errors = append(item.Errors, "passenger_capacity must be between 1 and 200")
		}

		carrierDigits := duplicateKey(row.CarrierDocument)
		if carrierDigits == "" {
			item.Blocking = true
			item.Errors = append(item.Errors, "carrier_document is required")
		} else {
			carrier, err := uc.lookup.FindCarrierByDocumentDigits(ctx, in.TenantID, carrierDigits)
			if err != nil {
				return nil, err
			}
			if carrier == nil {
				item.Blocking = true
				item.Errors = append(item.Errors, "carrier not found for carrier_document")
			}
		}

		key := duplicateKeyFromString(plate)
		if key != "" {
			if prev, ok := seen[key]; ok {
				item.Blocking = true
				item.Errors = append(item.Errors, "duplicate license_plate in file")
				p := prev
				item.DuplicateOfRowIndex = &p
			} else {
				seen[key] = i
			}
		}

		if item.Blocking {
			blockingCount++
		}
		rows = append(rows, item)
	}

	return &PreviewOutput{
		Rows:      rows,
		CanCommit: blockingCount == 0,
		Summary: map[string]any{
			"total_rows":    len(in.Rows),
			"blocking_rows": blockingCount,
		},
	}, nil
}

func (uc *VehicleImportUseCase) Execute(ctx context.Context, in VehicleImportInput) (*VehicleImportExecuteOutput, error) {
	prev, err := uc.Preview(ctx, in)
	if err != nil {
		return nil, err
	}
	if !prev.CanCommit {
		return nil, domain.ErrCannotCommit
	}

	out := &VehicleImportExecuteOutput{
		CreatedVehicleIDs: make([]uuid.UUID, 0),
		UpdatedVehicleIDs: make([]uuid.UUID, 0),
	}
	for _, row := range in.Rows {
		plate := strings.TrimSpace(row.LicensePlate)
		key := duplicateKeyFromString(plate)
		carrier, err := uc.lookup.FindCarrierByDocumentDigits(ctx, in.TenantID, duplicateKey(row.CarrierDocument))
		if err != nil {
			return nil, err
		}
		if carrier == nil {
			return nil, domain.ErrCannotCommit
		}
		existing, err := uc.lookup.FindVehicleByPlateDigits(ctx, in.TenantID, key)
		if err != nil {
			return nil, err
		}
		if existing == nil {
			createOut, err := uc.createUC.Execute(ctx, vehicleapp.CreateVehicleInput{
				TenantID:          in.TenantID,
				CarrierID:         carrier.ID,
				LicensePlate:      plate,
				PassengerCapacity: *row.PassengerCapacity,
				Notes:             trimPtr(row.Description),
			})
			if err != nil {
				return nil, err
			}
			out.CreatedVehicleIDs = append(out.CreatedVehicleIDs, createOut.Vehicle.ID)
			continue
		}

		capacity := existing.PassengerCapacity
		if row.PassengerCapacity != nil {
			capacity = *row.PassengerCapacity
		}
		updateOut, err := uc.updateUC.Execute(ctx, vehicleapp.UpdateVehicleInput{
			TenantID:          in.TenantID,
			ID:                existing.ID,
			CarrierID:         existing.CarrierID,
			LicensePlate:      plate,
			PassengerCapacity: capacity,
			Notes:             trimPtr(row.Description),
		})
		if err != nil {
			return nil, err
		}
		out.UpdatedVehicleIDs = append(out.UpdatedVehicleIDs, updateOut.Vehicle.ID)
	}
	return out, nil
}

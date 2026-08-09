package application

import (
	"context"
	"strings"

	carrierapp "github.com/FlavioVilaca/tracking/internal/carrier/application"
	"github.com/FlavioVilaca/tracking/internal/dataimport/domain"
	"github.com/google/uuid"
)

type CarrierImportUseCase struct {
	lookup   domain.LookupReader
	createUC *carrierapp.CreateCarrierUseCase
	updateUC *carrierapp.UpdateCarrierUseCase
}

func NewCarrierImportUseCase(
	lookup domain.LookupReader,
	createUC *carrierapp.CreateCarrierUseCase,
	updateUC *carrierapp.UpdateCarrierUseCase,
) *CarrierImportUseCase {
	return &CarrierImportUseCase{lookup: lookup, createUC: createUC, updateUC: updateUC}
}

func (uc *CarrierImportUseCase) Preview(ctx context.Context, in CarrierImportInput) (*PreviewOutput, error) {
	if err := validateRowsLimit("rows", len(in.Rows)); err != nil {
		return nil, err
	}

	seen := map[string]int{}
	rows := make([]PreviewRow, 0, len(in.Rows))
	blockingCount := 0
	for i, row := range in.Rows {
		item := PreviewRow{RowIndex: i, Errors: make([]string, 0)}
		if strings.TrimSpace(row.Name) == "" {
			item.Blocking = true
			item.Errors = append(item.Errors, "name is required")
		}
		if strings.TrimSpace(row.LegalName) == "" {
			item.Blocking = true
			item.Errors = append(item.Errors, "legal_name is required")
		}
		if strings.TrimSpace(row.Document) == "" {
			item.Blocking = true
			item.Errors = append(item.Errors, "document is required")
		}
		if strings.TrimSpace(row.ContactName) == "" {
			item.Blocking = true
			item.Errors = append(item.Errors, "contact_name is required")
		}
		if strings.TrimSpace(row.Phone) == "" {
			item.Blocking = true
			item.Errors = append(item.Errors, "phone is required")
		}
		if row.ContractedVehicles == nil || *row.ContractedVehicles < 1 {
			item.Blocking = true
			item.Errors = append(item.Errors, "contracted_vehicles is required")
		}
		if row.SeatsPerVehicle == nil || *row.SeatsPerVehicle < 1 {
			item.Blocking = true
			item.Errors = append(item.Errors, "seats_per_vehicle is required")
		}
		if row.ContractRoutesCount == nil || *row.ContractRoutesCount < 1 {
			item.Blocking = true
			item.Errors = append(item.Errors, "contract_routes_count is required")
		}
		if strings.TrimSpace(row.ContractClosedValue) == "" {
			item.Blocking = true
			item.Errors = append(item.Errors, "contract_closed_value is required")
		}
		if strings.TrimSpace(row.BaseAddress) == "" || row.BaseLat == nil || row.BaseLng == nil {
			item.Blocking = true
			item.Errors = append(item.Errors, "base_address, base_lat and base_lng are required")
		}

		key := duplicateKeyFromString(row.Document)
		if key != "" {
			if prev, ok := seen[key]; ok {
				item.Blocking = true
				item.Errors = append(item.Errors, "duplicate document in file")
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

func (uc *CarrierImportUseCase) Execute(ctx context.Context, in CarrierImportInput) (*CarrierImportExecuteOutput, error) {
	prev, err := uc.Preview(ctx, in)
	if err != nil {
		return nil, err
	}
	if !prev.CanCommit {
		return nil, domain.ErrCannotCommit
	}

	out := &CarrierImportExecuteOutput{
		CreatedCarrierIDs: make([]uuid.UUID, 0),
		UpdatedCarrierIDs: make([]uuid.UUID, 0),
	}
	for _, row := range in.Rows {
		key := duplicateKeyFromString(row.Document)
		existing, err := uc.lookup.FindCarrierByDocumentDigits(ctx, in.TenantID, key)
		if err != nil {
			return nil, err
		}
		currency := strings.TrimSpace(valueOrEmpty(row.Currency))
		if currency == "" {
			currency = "BRL"
		}
		if existing == nil {
			createOut, err := uc.createUC.Execute(ctx, carrierapp.CreateCarrierInput{
				TenantID:            in.TenantID,
				Name:                strings.TrimSpace(row.Name),
				LegalName:           strings.TrimSpace(row.LegalName),
				Document:            strings.TrimSpace(row.Document),
				ContactName:         strings.TrimSpace(row.ContactName),
				Phone:               strings.TrimSpace(row.Phone),
				Email:               strings.TrimSpace(valueOrEmpty(row.Email)),
				ContractedVehicles:  *row.ContractedVehicles,
				SeatsPerVehicle:     *row.SeatsPerVehicle,
				ContractRoutesCount: *row.ContractRoutesCount,
				ContractClosedValue: strings.TrimSpace(row.ContractClosedValue),
				Currency:            currency,
				Notes:               trimPtr(row.Notes),
				BaseAddress:         strings.TrimSpace(row.BaseAddress),
				BaseLat:             *row.BaseLat,
				BaseLng:             *row.BaseLng,
			})
			if err != nil {
				return nil, err
			}
			out.CreatedCarrierIDs = append(out.CreatedCarrierIDs, createOut.Carrier.ID)
			continue
		}

		updateOut, err := uc.updateUC.Execute(ctx, carrierapp.UpdateCarrierInput{
			TenantID:            in.TenantID,
			ID:                  existing.ID,
			Name:                strings.TrimSpace(row.Name),
			LegalName:           strings.TrimSpace(row.LegalName),
			Document:            strings.TrimSpace(row.Document),
			ContactName:         strings.TrimSpace(row.ContactName),
			Phone:               strings.TrimSpace(row.Phone),
			Email:               strings.TrimSpace(valueOrEmpty(row.Email)),
			ContractedVehicles:  *row.ContractedVehicles,
			SeatsPerVehicle:     *row.SeatsPerVehicle,
			ContractRoutesCount: *row.ContractRoutesCount,
			ContractClosedValue: strings.TrimSpace(row.ContractClosedValue),
			Currency:            currency,
			Notes:               trimPtr(row.Notes),
			BaseAddress:         strings.TrimSpace(row.BaseAddress),
			BaseLat:             *row.BaseLat,
			BaseLng:             *row.BaseLng,
		})
		if err != nil {
			return nil, err
		}
		out.UpdatedCarrierIDs = append(out.UpdatedCarrierIDs, updateOut.Carrier.ID)
	}
	return out, nil
}

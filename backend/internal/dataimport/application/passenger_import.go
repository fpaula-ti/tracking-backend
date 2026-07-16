package application

import (
	"context"
	"strings"

	"github.com/FlavioVilaca/tracking/internal/dataimport/domain"
	passengerapp "github.com/FlavioVilaca/tracking/internal/passenger/application"
	passengerdomain "github.com/FlavioVilaca/tracking/internal/passenger/domain"
	"github.com/google/uuid"
)

type PassengerImportUseCase struct {
	lookup        domain.LookupReader
	passengerRepo passengerdomain.PassengerRepository
	createUC      *passengerapp.CreatePassengerUseCase
	updateUC      *passengerapp.UpdatePassengerUseCase
}

func NewPassengerImportUseCase(
	lookup domain.LookupReader,
	passengerRepo passengerdomain.PassengerRepository,
	createUC *passengerapp.CreatePassengerUseCase,
	updateUC *passengerapp.UpdatePassengerUseCase,
) *PassengerImportUseCase {
	return &PassengerImportUseCase{
		lookup:        lookup,
		passengerRepo: passengerRepo,
		createUC:      createUC,
		updateUC:      updateUC,
	}
}

func (uc *PassengerImportUseCase) Preview(ctx context.Context, in PassengerImportInput) (*PreviewOutput, error) {
	if err := validateRowsLimit("rows", len(in.Rows)); err != nil {
		return nil, err
	}
	if in.ClientID == uuid.Nil {
		return nil, &domain.ValidationError{Field: "client_id", Rule: "required", Message: "client_id is required"}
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
		if strings.TrimSpace(valueOrEmpty(row.ResidentialStreet)) == "" {
			item.Blocking = true
			item.Errors = append(item.Errors, "residential_street is required")
		}
		if strings.TrimSpace(valueOrEmpty(row.ResidentialCity)) == "" {
			item.Blocking = true
			item.Errors = append(item.Errors, "residential_city is required")
		}
		if strings.TrimSpace(valueOrEmpty(row.ResidentialState)) == "" {
			item.Blocking = true
			item.Errors = append(item.Errors, "residential_state is required")
		}

		rowKey := importPassengerDupKey(row.Document, row.EmployeeNumber)
		if rowKey != "" {
			if prev, ok := seen[rowKey]; ok {
				item.Blocking = true
				item.Errors = append(item.Errors, "duplicate passenger key in file")
				p := prev
				item.DuplicateOfRowIndex = &p
			} else {
				seen[rowKey] = i
			}
		}

		docKey := duplicateKey(row.Document)
		if docKey != "" {
			existing, err := uc.lookup.FindPassengerByDocumentDigits(ctx, in.TenantID, docKey)
			if err != nil {
				return nil, err
			}
			if existing != nil && existing.ClientID != in.ClientID {
				item.Blocking = true
				item.Errors = append(item.Errors, "existing passenger belongs to another client")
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

func (uc *PassengerImportUseCase) Execute(ctx context.Context, in PassengerImportInput) (*PassengerImportExecuteOutput, error) {
	prev, err := uc.Preview(ctx, in)
	if err != nil {
		return nil, err
	}
	if !prev.CanCommit {
		return nil, domain.ErrCannotCommit
	}

	out := &PassengerImportExecuteOutput{
		CreatedPassengerIDs: make([]uuid.UUID, 0),
		UpdatedPassengerIDs: make([]uuid.UUID, 0),
	}
	for _, row := range in.Rows {
		docKey := duplicateKey(row.Document)
		existing, err := uc.lookup.FindPassengerByDocumentDigits(ctx, in.TenantID, docKey)
		if err != nil {
			return nil, err
		}
		if existing == nil {
			createOut, err := uc.createUC.Execute(ctx, passengerapp.CreatePassengerInput{
				TenantID:                in.TenantID,
				Name:                    strings.TrimSpace(row.Name),
				ClientID:                in.ClientID,
				RouteID:                 nil,
				PickupPointID:           nil,
				Document:                trimPtr(row.Document),
				ResidentialStreet:       strings.TrimSpace(valueOrEmpty(row.ResidentialStreet)),
				ResidentialNumber:       trimPtr(row.ResidentialNumber),
				ResidentialNeighborhood: trimPtr(row.ResidentialNeighborhood),
				ResidentialCity:         strings.TrimSpace(valueOrEmpty(row.ResidentialCity)),
				ResidentialState:        strings.TrimSpace(valueOrEmpty(row.ResidentialState)),
				ResidentialZip:          trimPtr(row.ResidentialZip),
			})
			if err != nil {
				return nil, err
			}
			out.CreatedPassengerIDs = append(out.CreatedPassengerIDs, createOut.PassengerID)
			continue
		}

		if _, err := uc.updateUC.Execute(ctx, passengerapp.UpdatePassengerInput{
			TenantID:                in.TenantID,
			ID:                      existing.ID,
			Name:                    stringPtr(row.Name),
			Document:                trimPtr(row.Document),
			ResidentialStreet:       trimPtr(row.ResidentialStreet),
			ResidentialNumber:       trimPtr(row.ResidentialNumber),
			ResidentialNeighborhood: trimPtr(row.ResidentialNeighborhood),
			ResidentialCity:         trimPtr(row.ResidentialCity),
			ResidentialState:        trimPtr(row.ResidentialState),
			ResidentialZip:          trimPtr(row.ResidentialZip),
		}); err != nil {
			return nil, err
		}
		if err := uc.passengerRepo.UpdateRouteAndPickup(ctx, in.TenantID, existing.ID, nil, nil); err != nil {
			return nil, err
		}
		out.UpdatedPassengerIDs = append(out.UpdatedPassengerIDs, existing.ID)
	}
	return out, nil
}

func importPassengerDupKey(document, employeeNumber *string) string {
	if k := duplicateKey(document); k != "" {
		return "d:" + k
	}
	if k := duplicateKey(employeeNumber); k != "" {
		return "e:" + k
	}
	return ""
}

func valueOrEmpty(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

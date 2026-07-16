package application

import (
	"context"
	"strings"

	"github.com/FlavioVilaca/tracking/internal/dataimport/domain"
	driverapp "github.com/FlavioVilaca/tracking/internal/driver/application"
	"github.com/google/uuid"
)

type DriverImportUseCase struct {
	lookup   domain.LookupReader
	createUC *driverapp.CreateDriverUseCase
	updateUC *driverapp.UpdateDriverUseCase
}

func NewDriverImportUseCase(
	lookup domain.LookupReader,
	createUC *driverapp.CreateDriverUseCase,
	updateUC *driverapp.UpdateDriverUseCase,
) *DriverImportUseCase {
	return &DriverImportUseCase{lookup: lookup, createUC: createUC, updateUC: updateUC}
}

func (uc *DriverImportUseCase) Preview(ctx context.Context, in DriverImportInput) (*PreviewOutput, error) {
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

		key := duplicateKey(row.Document)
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

func (uc *DriverImportUseCase) Execute(ctx context.Context, in DriverImportInput) (*DriverImportExecuteOutput, error) {
	prev, err := uc.Preview(ctx, in)
	if err != nil {
		return nil, err
	}
	if !prev.CanCommit {
		return nil, domain.ErrCannotCommit
	}

	out := &DriverImportExecuteOutput{
		CreatedDriverIDs: make([]uuid.UUID, 0),
		UpdatedDriverIDs: make([]uuid.UUID, 0),
	}
	for _, row := range in.Rows {
		key := duplicateKey(row.Document)
		existing, err := uc.lookup.FindDriverByDocumentDigits(ctx, in.TenantID, key)
		if err != nil {
			return nil, err
		}
		if existing == nil {
			createOut, err := uc.createUC.Execute(ctx, driverapp.CreateDriverInput{
				TenantID:      in.TenantID,
				Name:          strings.TrimSpace(row.Name),
				Document:      trimPtr(row.Document),
				CNHNumber:     trimPtr(row.CNHNumber),
				AddressStreet: trimPtr(row.ResidentialStreet),
				AddressCity:   trimPtr(row.ResidentialCity),
				AddressState:  trimPtr(row.ResidentialState),
				Email:         trimPtr(row.Email),
			})
			if err != nil {
				return nil, err
			}
			out.CreatedDriverIDs = append(out.CreatedDriverIDs, createOut.Driver.ID)
			continue
		}

		updateOut, err := uc.updateUC.Execute(ctx, driverapp.UpdateDriverInput{
			TenantID:      in.TenantID,
			ID:            existing.ID,
			Name:          stringPtr(strings.TrimSpace(row.Name)),
			Document:      trimPtr(row.Document),
			CNHNumber:     trimPtr(row.CNHNumber),
			AddressStreet: trimPtr(row.ResidentialStreet),
			AddressCity:   trimPtr(row.ResidentialCity),
			AddressState:  trimPtr(row.ResidentialState),
			Email:         trimPtr(row.Email),
		})
		if err != nil {
			return nil, err
		}
		out.UpdatedDriverIDs = append(out.UpdatedDriverIDs, updateOut.Driver.ID)
	}
	return out, nil
}

func stringPtr(v string) *string {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	s := strings.TrimSpace(v)
	return &s
}

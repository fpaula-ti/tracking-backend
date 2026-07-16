package application

import (
	"context"
	"math"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/driver/domain"
)

// CreateMonthlyCostInput launches a new active monthly cost row.
type CreateMonthlyCostInput struct {
	TenantID  uuid.UUID
	DriverID  uuid.UUID
	CreatedBy uuid.UUID
	YearMonth string
	Amount    string
	Notes     *string
}

// CreateMonthlyCostUseCase inserts an active ledger row (RN-06.8).
type CreateMonthlyCostUseCase struct {
	drivers domain.DriverRepository
	costs   domain.DriverMonthlyCostRepository
}

func NewCreateMonthlyCostUseCase(drivers domain.DriverRepository, costs domain.DriverMonthlyCostRepository) *CreateMonthlyCostUseCase {
	return &CreateMonthlyCostUseCase{drivers: drivers, costs: costs}
}

func (uc *CreateMonthlyCostUseCase) Execute(ctx context.Context, in CreateMonthlyCostInput) (*domain.DriverMonthlyCost, error) {
	if _, err := uc.drivers.GetByID(ctx, in.TenantID, in.DriverID); err != nil {
		return nil, err
	}
	if err := ValidateYearMonthFormat(in.YearMonth); err != nil {
		return nil, err
	}
	if err := validateAmountString(in.Amount); err != nil {
		return nil, err
	}
	c := &domain.DriverMonthlyCost{
		ID:        uuid.New(),
		TenantID:  in.TenantID,
		DriverID:  in.DriverID,
		YearMonth: strings.TrimSpace(in.YearMonth),
		Amount:    strings.TrimSpace(in.Amount),
		Notes:     normalizeOptionalString(in.Notes),
		CreatedBy: in.CreatedBy,
	}
	if err := uc.costs.Create(ctx, c); err != nil {
		return nil, err
	}
	return c, nil
}

// ListMonthlyCostsUseCase lists driver monthly costs.
type ListMonthlyCostsUseCase struct {
	drivers domain.DriverRepository
	costs   domain.DriverMonthlyCostRepository
}

func NewListMonthlyCostsUseCase(drivers domain.DriverRepository, costs domain.DriverMonthlyCostRepository) *ListMonthlyCostsUseCase {
	return &ListMonthlyCostsUseCase{drivers: drivers, costs: costs}
}

func (uc *ListMonthlyCostsUseCase) Execute(ctx context.Context, tenantID, driverID uuid.UUID, year *int, includeHistory bool) ([]domain.DriverMonthlyCost, error) {
	if _, err := uc.drivers.GetByID(ctx, tenantID, driverID); err != nil {
		return nil, err
	}
	return uc.costs.ListByDriver(ctx, tenantID, driverID, year, includeHistory)
}

// GetMonthlyCostUseCase returns one cost row scoped to tenant + driver.
type GetMonthlyCostUseCase struct {
	drivers domain.DriverRepository
	costs   domain.DriverMonthlyCostRepository
}

func NewGetMonthlyCostUseCase(drivers domain.DriverRepository, costs domain.DriverMonthlyCostRepository) *GetMonthlyCostUseCase {
	return &GetMonthlyCostUseCase{drivers: drivers, costs: costs}
}

func (uc *GetMonthlyCostUseCase) Execute(ctx context.Context, tenantID, driverID, costID uuid.UUID) (*domain.DriverMonthlyCost, error) {
	if _, err := uc.drivers.GetByID(ctx, tenantID, driverID); err != nil {
		return nil, err
	}
	c, err := uc.costs.GetMonthlyCostByID(ctx, tenantID, costID)
	if err != nil {
		return nil, err
	}
	if c.DriverID != driverID {
		return nil, &domain.MonthlyCostNotFoundError{}
	}
	return c, nil
}

// CorrectMonthlyCostInput corrects an active monthly cost via ledger insert (RN-06.8).
type CorrectMonthlyCostInput struct {
	TenantID  uuid.UUID
	DriverID  uuid.UUID
	CostID    uuid.UUID
	CreatedBy uuid.UUID
	Amount    string
	Notes     *string
}

// CorrectMonthlyCostUseCase runs the supersede + insert correction flow.
type CorrectMonthlyCostUseCase struct {
	drivers domain.DriverRepository
	costs   domain.DriverMonthlyCostRepository
}

func NewCorrectMonthlyCostUseCase(drivers domain.DriverRepository, costs domain.DriverMonthlyCostRepository) *CorrectMonthlyCostUseCase {
	return &CorrectMonthlyCostUseCase{drivers: drivers, costs: costs}
}

func (uc *CorrectMonthlyCostUseCase) Execute(ctx context.Context, in CorrectMonthlyCostInput) (*domain.DriverMonthlyCost, error) {
	if _, err := uc.drivers.GetByID(ctx, in.TenantID, in.DriverID); err != nil {
		return nil, err
	}
	old, err := uc.costs.GetMonthlyCostByID(ctx, in.TenantID, in.CostID)
	if err != nil {
		return nil, err
	}
	if old.DriverID != in.DriverID {
		return nil, &domain.MonthlyCostNotFoundError{}
	}
	if old.SupersededByID != nil {
		return nil, &domain.MonthlyCostAlreadySupersededError{}
	}
	if err := validateAmountString(in.Amount); err != nil {
		return nil, err
	}
	return uc.costs.CorrectLedger(ctx, in.TenantID, in.DriverID, in.CostID, old.YearMonth, strings.TrimSpace(in.Amount), normalizeOptionalString(in.Notes), in.CreatedBy)
}

func validateAmountString(s string) error {
	t := strings.TrimSpace(s)
	if t == "" {
		return &domain.ValidationError{Field: "amount", Rule: "required", Message: "amount is required"}
	}
	v, err := strconv.ParseFloat(t, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return &domain.ValidationError{Field: "amount", Rule: "format", Message: "amount must be a decimal number"}
	}
	if v < 0 {
		return &domain.ValidationError{Field: "amount", Rule: "min", Message: "amount must be >= 0"}
	}
	return nil
}

package application

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/vehicle/domain"
)

// CreateFixedCostInput holds payload to create a fixed cost.
type CreateFixedCostInput struct {
	TenantID      uuid.UUID
	VehicleID     uuid.UUID
	UserID        uuid.UUID
	Category      domain.FixedCostCategory
	Description   *string
	Amount        string
	Periodicity   domain.FixedCostPeriodicity
	EffectiveFrom time.Time
}

// CreateFixedCostUseCase creates a vehicle fixed cost row.
type CreateFixedCostUseCase struct {
	repo domain.Repository
}

// NewCreateFixedCostUseCase constructs the use case.
func NewCreateFixedCostUseCase(repo domain.Repository) *CreateFixedCostUseCase {
	return &CreateFixedCostUseCase{repo: repo}
}

// Execute validates and inserts a fixed cost.
func (uc *CreateFixedCostUseCase) Execute(ctx context.Context, in CreateFixedCostInput) (*domain.VehicleFixedCost, error) {
	if _, err := uc.repo.GetByID(ctx, in.TenantID, in.VehicleID); err != nil {
		return nil, err
	}
	if !in.Category.Valid() {
		return nil, &domain.ValidationError{Field: "category", Rule: "invalid", Message: "invalid category"}
	}
	if !in.Periodicity.Valid() {
		return nil, &domain.ValidationError{Field: "periodicity", Rule: "invalid", Message: "invalid periodicity"}
	}
	if err := validateAmount(in.Amount); err != nil {
		return nil, err
	}
	if err := validateEffectiveFrom(in.EffectiveFrom); err != nil {
		return nil, err
	}

	fc := &domain.VehicleFixedCost{
		ID:            uuid.New(),
		TenantID:      in.TenantID,
		VehicleID:     in.VehicleID,
		Category:      in.Category,
		Description:   trimPtr(in.Description),
		Amount:        normalizeAmount(in.Amount),
		Periodicity:   in.Periodicity,
		EffectiveFrom: in.EffectiveFrom.UTC().Truncate(24 * time.Hour),
		CreatedBy:     in.UserID,
	}
	if err := uc.repo.CreateFixedCost(ctx, fc); err != nil {
		return nil, err
	}
	return fc, nil
}

// ListFixedCostsUseCase lists fixed costs for a vehicle.
type ListFixedCostsUseCase struct {
	repo domain.Repository
}

// NewListFixedCostsUseCase constructs the use case.
func NewListFixedCostsUseCase(repo domain.Repository) *ListFixedCostsUseCase {
	return &ListFixedCostsUseCase{repo: repo}
}

// Execute returns fixed costs for the vehicle.
func (uc *ListFixedCostsUseCase) Execute(ctx context.Context, tenantID, vehicleID uuid.UUID, activeOnly bool) ([]domain.VehicleFixedCost, error) {
	return uc.repo.ListFixedCostsByVehicle(ctx, tenantID, vehicleID, activeOnly)
}

// GetFixedCostUseCase loads one fixed cost by id.
type GetFixedCostUseCase struct {
	repo domain.Repository
}

// NewGetFixedCostUseCase constructs the use case.
func NewGetFixedCostUseCase(repo domain.Repository) *GetFixedCostUseCase {
	return &GetFixedCostUseCase{repo: repo}
}

// Execute returns the fixed cost scoped to tenant.
func (uc *GetFixedCostUseCase) Execute(ctx context.Context, tenantID, id uuid.UUID) (*domain.VehicleFixedCost, error) {
	fc, err := uc.repo.GetFixedCostByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	return fc, nil
}

// UpdateFixedCostInput holds mutable fixed cost fields (active rows only).
type UpdateFixedCostInput struct {
	TenantID      uuid.UUID
	ID            uuid.UUID
	Category      domain.FixedCostCategory
	Description   *string
	Amount        string
	Periodicity   domain.FixedCostPeriodicity
	EffectiveFrom time.Time
}

// UpdateFixedCostUseCase updates an active fixed cost.
type UpdateFixedCostUseCase struct {
	repo domain.Repository
}

// NewUpdateFixedCostUseCase constructs the use case.
func NewUpdateFixedCostUseCase(repo domain.Repository) *UpdateFixedCostUseCase {
	return &UpdateFixedCostUseCase{repo: repo}
}

// Execute updates fields on a non-terminated cost.
func (uc *UpdateFixedCostUseCase) Execute(ctx context.Context, in UpdateFixedCostInput) (*domain.VehicleFixedCost, error) {
	fc, err := uc.repo.GetFixedCostByID(ctx, in.TenantID, in.ID)
	if err != nil {
		return nil, err
	}
	if fc.EffectiveUntil != nil {
		return nil, &domain.FixedCostImmutableError{}
	}
	if !in.Category.Valid() {
		return nil, &domain.ValidationError{Field: "category", Rule: "invalid", Message: "invalid category"}
	}
	if !in.Periodicity.Valid() {
		return nil, &domain.ValidationError{Field: "periodicity", Rule: "invalid", Message: "invalid periodicity"}
	}
	if err := validateAmount(in.Amount); err != nil {
		return nil, err
	}
	if err := validateEffectiveFrom(in.EffectiveFrom); err != nil {
		return nil, err
	}

	fc.Category = in.Category
	fc.Description = trimPtr(in.Description)
	fc.Amount = normalizeAmount(in.Amount)
	fc.Periodicity = in.Periodicity
	fc.EffectiveFrom = in.EffectiveFrom.UTC().Truncate(24 * time.Hour)

	if err := uc.repo.UpdateFixedCost(ctx, fc); err != nil {
		return nil, err
	}
	return uc.repo.GetFixedCostByID(ctx, in.TenantID, in.ID)
}

// TerminateFixedCostUseCase sets effective_until to the given calendar day (end of lifecycle).
type TerminateFixedCostUseCase struct {
	repo domain.Repository
}

// NewTerminateFixedCostUseCase constructs the use case.
func NewTerminateFixedCostUseCase(repo domain.Repository) *TerminateFixedCostUseCase {
	return &TerminateFixedCostUseCase{repo: repo}
}

// Execute terminates an active fixed cost as of effectiveUntil (date, UTC).
func (uc *TerminateFixedCostUseCase) Execute(ctx context.Context, tenantID, id uuid.UUID, effectiveUntil time.Time) (*domain.VehicleFixedCost, error) {
	day := effectiveUntil.UTC().Truncate(24 * time.Hour)
	if err := uc.repo.TerminateFixedCost(ctx, tenantID, id, day); err != nil {
		return nil, err
	}
	return uc.repo.GetFixedCostByID(ctx, tenantID, id)
}

func validateAmount(s string) error {
	s = strings.TrimSpace(s)
	if s == "" {
		return &domain.ValidationError{Field: "amount", Rule: "required", Message: "amount is required"}
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v <= 0 {
		return &domain.ValidationError{Field: "amount", Rule: "range", Message: "amount must be a positive number"}
	}
	return nil
}

func normalizeAmount(s string) string {
	return strings.TrimSpace(s)
}

func validateEffectiveFrom(t time.Time) error {
	now := time.Now().UTC()
	startOfToday := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	tDay := t.UTC().Truncate(24 * time.Hour)
	if tDay.After(startOfToday.AddDate(1, 0, 0)) {
		return &domain.ValidationError{Field: "effective_from", Rule: "range", Message: "effective_from cannot be more than 365 days in the future"}
	}
	if tDay.Before(startOfToday.AddDate(-1, 0, 0)) {
		return &domain.ValidationError{Field: "effective_from", Rule: "range", Message: "effective_from is too far in the past"}
	}
	return nil
}

package application

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/client/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/database"
)

// ─── AppendContractValueChange ───────────────────────────────────────────────
//
// Creates a new addendum with change_type='value_change'. Coverage isn't touched.
// Enforces:
//   - contract must be active;
//   - modality MVP-supported;
//   - unit_value/global_value coherent with modality (RN-03.8/RN-03.14);
//   - effective_from strictly greater than the latest version's effective_from
//     AND ≥ contract.EffectiveFrom (RN-03.15).

type AppendContractValueChangeInput struct {
	TenantID      uuid.UUID
	ContractID    uuid.UUID
	CreatedBy     uuid.UUID
	EffectiveFrom time.Time
	UnitValue     *float64
	GlobalValue   *float64
	Notes         string
}

type AppendContractValueChangeOutput struct {
	Version *domain.RevenueContractVersion
}

type AppendContractValueChangeUseCase struct {
	contractRepo domain.RevenueContractRepository
	versionRepo  domain.RevenueContractVersionRepository
	txManager    database.TxManager
}

func NewAppendContractValueChangeUseCase(
	contractRepo domain.RevenueContractRepository,
	versionRepo domain.RevenueContractVersionRepository,
	txManager database.TxManager,
) *AppendContractValueChangeUseCase {
	return &AppendContractValueChangeUseCase{
		contractRepo: contractRepo,
		versionRepo:  versionRepo,
		txManager:    txManager,
	}
}

func (uc *AppendContractValueChangeUseCase) Execute(ctx context.Context, in AppendContractValueChangeInput) (AppendContractValueChangeOutput, error) {
	rc, err := uc.contractRepo.GetByID(ctx, in.TenantID, in.ContractID)
	if err != nil {
		return AppendContractValueChangeOutput{}, err
	}
	if !rc.IsActive() {
		return AppendContractValueChangeOutput{}, &domain.ContractAlreadyTerminatedError{}
	}
	if in.UnitValue == nil && in.GlobalValue == nil {
		return AppendContractValueChangeOutput{}, &domain.AddendumValueRequiredError{}
	}

	eff := normaliseToDay(in.EffectiveFrom, time.Now().UTC())
	if eff.Before(rc.EffectiveFrom) {
		return AppendContractValueChangeOutput{}, &domain.AddendumEffectiveFromInvalidError{Reason: "effective_from must be >= contract.effective_from"}
	}

	var out *domain.RevenueContractVersion
	txErr := uc.txManager.WithTx(ctx, func(txCtx context.Context) error {
		latest, err := uc.versionRepo.GetLatest(txCtx, in.TenantID, in.ContractID)
		if err != nil {
			return err
		}
		if latest != nil && !eff.After(latest.EffectiveFrom) {
			return &domain.AddendumEffectiveFromInvalidError{Reason: "effective_from must be strictly after the latest version"}
		}

		nextNumber, err := uc.versionRepo.NextVersionNumber(txCtx, in.TenantID, in.ContractID)
		if err != nil {
			return err
		}

		v, err := domain.NewRevenueContractVersion(
			in.TenantID, in.ContractID, in.CreatedBy,
			nextNumber, domain.ChangeTypeValueChange, eff, rc.Modality,
			in.UnitValue, in.GlobalValue, nil, strings.TrimSpace(in.Notes),
		)
		if err != nil {
			return err
		}
		if err := uc.versionRepo.Append(txCtx, v); err != nil {
			return err
		}
		out = v
		return nil
	})
	if txErr != nil {
		return AppendContractValueChangeOutput{}, txErr
	}
	return AppendContractValueChangeOutput{Version: out}, nil
}

// ─── AttachRouteToContract ───────────────────────────────────────────────────
//
// Atomically:
//  1. validates route isn't already covered by another active contract;
//  2. creates addendum change_type='route_added' with a new value;
//  3. opens a RouteCoverage row (valid_from = effective_from).
// After commit: flips route.operational_status to 'active'.

type AttachRouteInput struct {
	TenantID      uuid.UUID
	ContractID    uuid.UUID
	RouteID       uuid.UUID
	CreatedBy     uuid.UUID
	EffectiveFrom time.Time
	UnitValue     *float64
	GlobalValue   *float64
	Notes         string
}

type AttachRouteOutput struct {
	Version  *domain.RevenueContractVersion
	Coverage *domain.RouteCoverage
}

type AttachRouteUseCase struct {
	contractRepo domain.RevenueContractRepository
	versionRepo  domain.RevenueContractVersionRepository
	coverageRepo domain.RouteCoverageRepository
	opStatusPort domain.RouteOperationalStatusPort
	txManager    database.TxManager
}

func NewAttachRouteUseCase(
	contractRepo domain.RevenueContractRepository,
	versionRepo domain.RevenueContractVersionRepository,
	coverageRepo domain.RouteCoverageRepository,
	opStatusPort domain.RouteOperationalStatusPort,
	txManager database.TxManager,
) *AttachRouteUseCase {
	return &AttachRouteUseCase{
		contractRepo: contractRepo,
		versionRepo:  versionRepo,
		coverageRepo: coverageRepo,
		opStatusPort: opStatusPort,
		txManager:    txManager,
	}
}

func (uc *AttachRouteUseCase) Execute(ctx context.Context, in AttachRouteInput) (AttachRouteOutput, error) {
	rc, err := uc.contractRepo.GetByID(ctx, in.TenantID, in.ContractID)
	if err != nil {
		return AttachRouteOutput{}, err
	}
	if !rc.IsActive() {
		return AttachRouteOutput{}, &domain.ContractAlreadyTerminatedError{}
	}
	if in.RouteID == uuid.Nil {
		return AttachRouteOutput{}, &domain.ValidationError{Field: "route_id", Rule: "required", Message: "route_id is required"}
	}
	if in.UnitValue == nil && in.GlobalValue == nil {
		return AttachRouteOutput{}, &domain.AddendumValueRequiredError{}
	}

	eff := normaliseToDay(in.EffectiveFrom, time.Now().UTC())
	if eff.Before(rc.EffectiveFrom) {
		return AttachRouteOutput{}, &domain.AddendumEffectiveFromInvalidError{Reason: "effective_from must be >= contract.effective_from"}
	}

	var ver *domain.RevenueContractVersion
	var cov *domain.RouteCoverage
	txErr := uc.txManager.WithTx(ctx, func(txCtx context.Context) error {
		// Pre-check: the route must not have an active coverage elsewhere.
		existing, err := uc.coverageRepo.GetActiveForRoute(txCtx, in.TenantID, in.RouteID)
		if err != nil {
			return err
		}
		if existing != nil {
			return &domain.RouteAlreadyCoveredError{RouteID: in.RouteID}
		}

		latest, err := uc.versionRepo.GetLatest(txCtx, in.TenantID, in.ContractID)
		if err != nil {
			return err
		}
		if latest != nil && !eff.After(latest.EffectiveFrom) {
			return &domain.AddendumEffectiveFromInvalidError{Reason: "effective_from must be strictly after the latest version"}
		}

		nextNumber, err := uc.versionRepo.NextVersionNumber(txCtx, in.TenantID, in.ContractID)
		if err != nil {
			return err
		}
		routeID := in.RouteID
		ver, err = domain.NewRevenueContractVersion(
			in.TenantID, in.ContractID, in.CreatedBy,
			nextNumber, domain.ChangeTypeRouteAdded, eff, rc.Modality,
			in.UnitValue, in.GlobalValue, &routeID, strings.TrimSpace(in.Notes),
		)
		if err != nil {
			return err
		}
		if err := uc.versionRepo.Append(txCtx, ver); err != nil {
			return err
		}
		cov = domain.NewRouteCoverage(in.TenantID, in.ContractID, in.RouteID, ver.ID, eff)
		return uc.coverageRepo.Open(txCtx, cov)
	})
	if txErr != nil {
		return AttachRouteOutput{}, txErr
	}

	if err := uc.opStatusPort.SetOperationalStatus(ctx, in.TenantID, in.RouteID, domain.RouteOperationalStatusActive); err != nil {
		slog.WarnContext(ctx, "failed to activate route operational status",
			slog.String("tenant_id", in.TenantID.String()),
			slog.String("route_id", in.RouteID.String()),
			slog.String("contract_id", in.ContractID.String()),
			slog.String("error", err.Error()),
		)
	}
	return AttachRouteOutput{Version: ver, Coverage: cov}, nil
}

// ─── DetachRouteFromContract ─────────────────────────────────────────────────
//
// Atomically:
//  1. validates the route has an active coverage bound to this contract;
//  2. creates addendum change_type='route_removed' with a new value;
//  3. closes the RouteCoverage row (valid_until = effective_from).
// After commit: flips route.operational_status to 'inactive_pending'.

type DetachRouteInput struct {
	TenantID      uuid.UUID
	ContractID    uuid.UUID
	RouteID       uuid.UUID
	CreatedBy     uuid.UUID
	EffectiveFrom time.Time
	UnitValue     *float64
	GlobalValue   *float64
	Notes         string
}

type DetachRouteOutput struct {
	Version *domain.RevenueContractVersion
}

type DetachRouteUseCase struct {
	contractRepo domain.RevenueContractRepository
	versionRepo  domain.RevenueContractVersionRepository
	coverageRepo domain.RouteCoverageRepository
	opStatusPort domain.RouteOperationalStatusPort
	txManager    database.TxManager
}

func NewDetachRouteUseCase(
	contractRepo domain.RevenueContractRepository,
	versionRepo domain.RevenueContractVersionRepository,
	coverageRepo domain.RouteCoverageRepository,
	opStatusPort domain.RouteOperationalStatusPort,
	txManager database.TxManager,
) *DetachRouteUseCase {
	return &DetachRouteUseCase{
		contractRepo: contractRepo,
		versionRepo:  versionRepo,
		coverageRepo: coverageRepo,
		opStatusPort: opStatusPort,
		txManager:    txManager,
	}
}

func (uc *DetachRouteUseCase) Execute(ctx context.Context, in DetachRouteInput) (DetachRouteOutput, error) {
	rc, err := uc.contractRepo.GetByID(ctx, in.TenantID, in.ContractID)
	if err != nil {
		return DetachRouteOutput{}, err
	}
	if !rc.IsActive() {
		return DetachRouteOutput{}, &domain.ContractAlreadyTerminatedError{}
	}
	if in.RouteID == uuid.Nil {
		return DetachRouteOutput{}, &domain.ValidationError{Field: "route_id", Rule: "required", Message: "route_id is required"}
	}
	if in.UnitValue == nil && in.GlobalValue == nil {
		return DetachRouteOutput{}, &domain.AddendumValueRequiredError{}
	}

	eff := normaliseToDay(in.EffectiveFrom, time.Now().UTC())
	if eff.Before(rc.EffectiveFrom) {
		return DetachRouteOutput{}, &domain.AddendumEffectiveFromInvalidError{Reason: "effective_from must be >= contract.effective_from"}
	}

	var ver *domain.RevenueContractVersion
	txErr := uc.txManager.WithTx(ctx, func(txCtx context.Context) error {
		cov, err := uc.coverageRepo.FindActiveByContractAndRoute(txCtx, in.TenantID, in.ContractID, in.RouteID)
		if err != nil {
			return err
		}
		if cov == nil {
			return &domain.RouteNotCoveredByContractError{ContractID: in.ContractID, RouteID: in.RouteID}
		}

		latest, err := uc.versionRepo.GetLatest(txCtx, in.TenantID, in.ContractID)
		if err != nil {
			return err
		}
		if latest != nil && !eff.After(latest.EffectiveFrom) {
			return &domain.AddendumEffectiveFromInvalidError{Reason: "effective_from must be strictly after the latest version"}
		}

		nextNumber, err := uc.versionRepo.NextVersionNumber(txCtx, in.TenantID, in.ContractID)
		if err != nil {
			return err
		}
		routeID := in.RouteID
		ver, err = domain.NewRevenueContractVersion(
			in.TenantID, in.ContractID, in.CreatedBy,
			nextNumber, domain.ChangeTypeRouteRemoved, eff, rc.Modality,
			in.UnitValue, in.GlobalValue, &routeID, strings.TrimSpace(in.Notes),
		)
		if err != nil {
			return err
		}
		if err := uc.versionRepo.Append(txCtx, ver); err != nil {
			return err
		}
		return uc.coverageRepo.Close(txCtx, in.TenantID, cov.ID, ver.ID, eff)
	})
	if txErr != nil {
		return DetachRouteOutput{}, txErr
	}

	if err := uc.opStatusPort.SetOperationalStatus(ctx, in.TenantID, in.RouteID, domain.RouteOperationalStatusInactivePending); err != nil {
		slog.WarnContext(ctx, "failed to mark route as inactive_pending",
			slog.String("tenant_id", in.TenantID.String()),
			slog.String("route_id", in.RouteID.String()),
			slog.String("contract_id", in.ContractID.String()),
			slog.String("error", err.Error()),
		)
	}
	return DetachRouteOutput{Version: ver}, nil
}

// ─── Read-only listings ─────────────────────────────────────────────────────

type ListContractVersionsUseCase struct {
	repo domain.RevenueContractVersionRepository
}

func NewListContractVersionsUseCase(repo domain.RevenueContractVersionRepository) *ListContractVersionsUseCase {
	return &ListContractVersionsUseCase{repo: repo}
}

func (uc *ListContractVersionsUseCase) Execute(ctx context.Context, tenantID, contractID uuid.UUID) ([]domain.RevenueContractVersion, error) {
	return uc.repo.ListByContract(ctx, tenantID, contractID)
}

type ListContractCoverageInput struct {
	TenantID       uuid.UUID
	ContractID     uuid.UUID
	IncludeHistory bool
}

type ListContractCoverageUseCase struct {
	repo domain.RouteCoverageRepository
}

func NewListContractCoverageUseCase(repo domain.RouteCoverageRepository) *ListContractCoverageUseCase {
	return &ListContractCoverageUseCase{repo: repo}
}

func (uc *ListContractCoverageUseCase) Execute(ctx context.Context, in ListContractCoverageInput) ([]domain.RouteCoverage, error) {
	return uc.repo.ListByContract(ctx, in.TenantID, in.ContractID, in.IncludeHistory)
}

// GetContractCoverageForRouteUseCase implements GET /routes/:id/revenue-contract
// (helper for module 08 / frontend to quickly know which contract owns a route).
type GetContractCoverageForRouteUseCase struct {
	coverageRepo domain.RouteCoverageRepository
}

func NewGetContractCoverageForRouteUseCase(repo domain.RouteCoverageRepository) *GetContractCoverageForRouteUseCase {
	return &GetContractCoverageForRouteUseCase{coverageRepo: repo}
}

func (uc *GetContractCoverageForRouteUseCase) Execute(ctx context.Context, tenantID, routeID uuid.UUID) (*domain.RouteCoverage, error) {
	return uc.coverageRepo.GetActiveForRoute(ctx, tenantID, routeID)
}

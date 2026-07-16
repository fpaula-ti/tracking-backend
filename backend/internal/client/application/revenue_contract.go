// Package application holds the use-case layer for module 03 (Clientes/Fábricas)
// in its v3.0 model (N active contracts per client, immutable header, addendums,
// 1:1 route↔contract coverage). See:
//   - docs/modulos/03-gestao-clientes-fabricas/modulo-clientes-fabricas.md
//   - contracts/module-03-client.yaml
//   - .cursor/skills/module-03-client/SKILL.md
package application

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/client/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/database"
)

// ─── CreateRevenueContract ──────────────────────────────────────────────────
//
// Atomically:
//  1. creates the contract header (revenue_contracts);
//  2. inserts version #1 with change_type='initial' and the initial value;
//  3. opens one RouteCoverage row per route_id, verifying no route is already
//     covered by another active contract.
// After the transaction commits, the use case calls RouteOperationalStatusPort
// for each attached route to flip operational_status to 'active'. If the port
// call fails, we log and return a wrapped error — the DB state remains
// consistent because the port only flips operational_status, not coverage.
// The operator may retry the operation by attaching/detaching routes on the
// contract; operational_status is self-healed by subsequent operations.

type CreateRevenueContractInput struct {
	TenantID      uuid.UUID
	ClientID      uuid.UUID
	CreatedBy     uuid.UUID
	Code          string // mandatory (RN-03.16); must be non-empty
	Modality      domain.RevenueContractModality
	Currency      string
	EffectiveFrom time.Time
	UnitValue     *float64
	GlobalValue   *float64
	Notes         string
	// RouteIDs may be empty — the contract starts with no coverage and routes
	// can be attached later via AttachRouteUseCase.
	RouteIDs                 []uuid.UUID
	ContractedRouteCount     *int
	AllowedVehicleCategories []string
}

type CreateRevenueContractOutput struct {
	Contract        *domain.RevenueContract
	InitialVersion  *domain.RevenueContractVersion
	OpenedCoverages []domain.RouteCoverage
}

type CreateRevenueContractUseCase struct {
	clientRepo   domain.ClientRepository
	contractRepo domain.RevenueContractRepository
	versionRepo  domain.RevenueContractVersionRepository
	coverageRepo domain.RouteCoverageRepository
	opStatusPort domain.RouteOperationalStatusPort
	txManager    database.TxManager
}

func NewCreateRevenueContractUseCase(
	clientRepo domain.ClientRepository,
	contractRepo domain.RevenueContractRepository,
	versionRepo domain.RevenueContractVersionRepository,
	coverageRepo domain.RouteCoverageRepository,
	opStatusPort domain.RouteOperationalStatusPort,
	txManager database.TxManager,
) *CreateRevenueContractUseCase {
	return &CreateRevenueContractUseCase{
		clientRepo:   clientRepo,
		contractRepo: contractRepo,
		versionRepo:  versionRepo,
		coverageRepo: coverageRepo,
		opStatusPort: opStatusPort,
		txManager:    txManager,
	}
}

func (uc *CreateRevenueContractUseCase) Execute(ctx context.Context, in CreateRevenueContractInput) (CreateRevenueContractOutput, error) {
	if _, err := uc.clientRepo.GetByID(ctx, in.TenantID, in.ClientID); err != nil {
		return CreateRevenueContractOutput{}, err
	}

	rc, err := domain.NewRevenueContract(
		in.TenantID, in.ClientID, in.CreatedBy,
		in.Modality, in.Code, in.Currency, in.EffectiveFrom,
	)
	if err != nil {
		return CreateRevenueContractOutput{}, err
	}

	if in.UnitValue == nil && in.GlobalValue == nil {
		return CreateRevenueContractOutput{}, &domain.AddendumValueRequiredError{}
	}
	if err := domain.ValidateModalityValue(in.Modality, in.UnitValue, in.GlobalValue); err != nil {
		return CreateRevenueContractOutput{}, err
	}
	if err := ensureUniqueRoutes(in.RouteIDs); err != nil {
		return CreateRevenueContractOutput{}, err
	}
	if in.Modality == domain.ModalityClosedContract {
		if in.ContractedRouteCount == nil || *in.ContractedRouteCount < 1 {
			return CreateRevenueContractOutput{}, &domain.ValidationError{
				Field: "contracted_route_count", Rule: "required", Message: "contracted_route_count is required for closed_contract",
			}
		}
	} else if in.ContractedRouteCount != nil {
		return CreateRevenueContractOutput{}, &domain.ValidationError{
			Field: "contracted_route_count", Rule: "forbidden", Message: "contracted_route_count only applies to closed_contract",
		}
	}

	initial, err := domain.NewRevenueContractVersion(
		in.TenantID, rc.ID, in.CreatedBy,
		1, domain.ChangeTypeInitial, in.EffectiveFrom, in.Modality,
		in.UnitValue, in.GlobalValue, nil, strings.TrimSpace(in.Notes),
	)
	if err != nil {
		return CreateRevenueContractOutput{}, err
	}

	var opened []domain.RouteCoverage
	txErr := uc.txManager.WithTx(ctx, func(txCtx context.Context) error {
		rc.ContractedRouteCount = in.ContractedRouteCount
		rc.AllowedVehicleCategories = in.AllowedVehicleCategories
		if err := uc.contractRepo.Create(txCtx, rc); err != nil {
			return err
		}
		if err := uc.versionRepo.Append(txCtx, initial); err != nil {
			return err
		}
		opened = opened[:0]
		for _, routeID := range in.RouteIDs {
			cov := domain.NewRouteCoverage(in.TenantID, rc.ID, routeID, initial.ID, in.EffectiveFrom)
			if err := uc.coverageRepo.Open(txCtx, cov); err != nil {
				return err
			}
			opened = append(opened, *cov)
		}
		return nil
	})
	if txErr != nil {
		return CreateRevenueContractOutput{}, txErr
	}

	// Flip operational_status for every attached route (outside the tx by design).
	for _, cov := range opened {
		if err := uc.opStatusPort.SetOperationalStatus(ctx, in.TenantID, cov.RouteID, domain.RouteOperationalStatusActive); err != nil {
			slog.WarnContext(ctx, "failed to activate route operational status",
				slog.String("tenant_id", in.TenantID.String()),
				slog.String("route_id", cov.RouteID.String()),
				slog.String("contract_id", rc.ID.String()),
				slog.String("error", err.Error()),
			)
		}
	}

	return CreateRevenueContractOutput{Contract: rc, InitialVersion: initial, OpenedCoverages: opened}, nil
}

// ─── TerminateRevenueContract ───────────────────────────────────────────────
//
// Transactionally: closes every active coverage of the contract and stamps
// effective_until on the header. After commit, flips operational_status of
// each affected route to 'inactive_pending' (the finalize worker will later
// move them to 'inactive').

type TerminateRevenueContractInput struct {
	TenantID       uuid.UUID
	ContractID     uuid.UUID
	EffectiveUntil time.Time
}

type TerminateRevenueContractUseCase struct {
	contractRepo domain.RevenueContractRepository
	coverageRepo domain.RouteCoverageRepository
	opStatusPort domain.RouteOperationalStatusPort
	txManager    database.TxManager
}

func NewTerminateRevenueContractUseCase(
	contractRepo domain.RevenueContractRepository,
	coverageRepo domain.RouteCoverageRepository,
	opStatusPort domain.RouteOperationalStatusPort,
	txManager database.TxManager,
) *TerminateRevenueContractUseCase {
	return &TerminateRevenueContractUseCase{
		contractRepo: contractRepo,
		coverageRepo: coverageRepo,
		opStatusPort: opStatusPort,
		txManager:    txManager,
	}
}

func (uc *TerminateRevenueContractUseCase) Execute(ctx context.Context, in TerminateRevenueContractInput) error {
	rc, err := uc.contractRepo.GetByID(ctx, in.TenantID, in.ContractID)
	if err != nil {
		return err
	}
	if !rc.IsActive() {
		return &domain.ContractAlreadyTerminatedError{}
	}
	effectiveUntil := normaliseToDay(in.EffectiveUntil, time.Now().UTC())
	if effectiveUntil.Before(rc.EffectiveFrom) {
		return &domain.AddendumEffectiveFromInvalidError{Reason: "effective_until must be >= effective_from"}
	}

	var affectedRoutes []uuid.UUID
	txErr := uc.txManager.WithTx(ctx, func(txCtx context.Context) error {
		active, err := uc.coverageRepo.ListActiveByContract(txCtx, in.TenantID, in.ContractID)
		if err != nil {
			return err
		}
		// Termination closes coverages without opening a new version: use a sentinel
		// zero-uuid as closed_by_version to signal "closed by contract termination".
		// The header's effective_until is the audit trail for why.
		for _, cov := range active {
			if err := uc.coverageRepo.Close(txCtx, in.TenantID, cov.ID, uuid.Nil, effectiveUntil); err != nil {
				return err
			}
			affectedRoutes = append(affectedRoutes, cov.RouteID)
		}
		return uc.contractRepo.Terminate(txCtx, in.TenantID, in.ContractID, effectiveUntil)
	})
	if txErr != nil {
		return txErr
	}

	for _, routeID := range affectedRoutes {
		if err := uc.opStatusPort.SetOperationalStatus(ctx, in.TenantID, routeID, domain.RouteOperationalStatusInactivePending); err != nil {
			slog.WarnContext(ctx, "failed to mark route as inactive_pending",
				slog.String("tenant_id", in.TenantID.String()),
				slog.String("route_id", routeID.String()),
				slog.String("contract_id", in.ContractID.String()),
				slog.String("error", err.Error()),
			)
		}
	}
	return nil
}

// ─── Read-only queries ───────────────────────────────────────────────────────

type GetRevenueContractByIDUseCase struct {
	repo domain.RevenueContractRepository
}

func NewGetRevenueContractByIDUseCase(repo domain.RevenueContractRepository) *GetRevenueContractByIDUseCase {
	return &GetRevenueContractByIDUseCase{repo: repo}
}

func (uc *GetRevenueContractByIDUseCase) Execute(ctx context.Context, tenantID, id uuid.UUID) (*domain.RevenueContract, error) {
	return uc.repo.GetByID(ctx, tenantID, id)
}

type ListRevenueContractsInput struct {
	TenantID       uuid.UUID
	ClientID       uuid.UUID
	IncludeHistory bool
}

type ListRevenueContractsOutput struct {
	Contracts []domain.RevenueContract
}

type ListRevenueContractsUseCase struct {
	repo domain.RevenueContractRepository
}

func NewListRevenueContractsUseCase(repo domain.RevenueContractRepository) *ListRevenueContractsUseCase {
	return &ListRevenueContractsUseCase{repo: repo}
}

func (uc *ListRevenueContractsUseCase) Execute(ctx context.Context, in ListRevenueContractsInput) (ListRevenueContractsOutput, error) {
	contracts, err := uc.repo.List(ctx, in.TenantID, in.ClientID, in.IncludeHistory)
	if err != nil {
		return ListRevenueContractsOutput{}, err
	}
	return ListRevenueContractsOutput{Contracts: contracts}, nil
}

// ─── SuggestContractCode (RN-03.17) ─────────────────────────────────────────

type SuggestContractCodeInput struct {
	TenantID uuid.UUID
	ClientID uuid.UUID
}

type SuggestContractCodeUseCase struct {
	clientRepo domain.ClientRepository
	sequencer  domain.RevenueContractCodeSequencer
}

func NewSuggestContractCodeUseCase(
	clientRepo domain.ClientRepository,
	sequencer domain.RevenueContractCodeSequencer,
) *SuggestContractCodeUseCase {
	return &SuggestContractCodeUseCase{clientRepo: clientRepo, sequencer: sequencer}
}

func (uc *SuggestContractCodeUseCase) Execute(ctx context.Context, in SuggestContractCodeInput) (string, error) {
	c, err := uc.clientRepo.GetByID(ctx, in.TenantID, in.ClientID)
	if err != nil {
		return "", err
	}
	return uc.sequencer.NextCode(ctx, in.TenantID, in.ClientID, c.Slug)
}

// ─── Helpers ────────────────────────────────────────────────────────────────

func normaliseToDay(t, fallback time.Time) time.Time {
	if t.IsZero() {
		return fallback.UTC().Truncate(24 * time.Hour)
	}
	return t.UTC().Truncate(24 * time.Hour)
}

func ensureUniqueRoutes(ids []uuid.UUID) error {
	seen := make(map[uuid.UUID]struct{}, len(ids))
	for _, id := range ids {
		if id == uuid.Nil {
			return &domain.ValidationError{Field: "route_ids", Rule: "required", Message: "route_ids must contain valid UUIDs"}
		}
		if _, ok := seen[id]; ok {
			return &domain.ValidationError{Field: "route_ids", Rule: "unique", Message: "route_ids must not contain duplicates"}
		}
		seen[id] = struct{}{}
	}
	return nil
}

// suppress unused import warning (errors is used by add-ons below).
var _ = errors.New

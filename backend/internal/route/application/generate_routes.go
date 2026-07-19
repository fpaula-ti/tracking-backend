package application

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	platformmw "github.com/FlavioVilaca/tracking/internal/platform/middleware"
	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

// GenerateRoutesUseCase runs the automatic route motor and persists proposals or assignments.
type GenerateRoutesUseCase struct {
	repo       domain.RouteRepository
	store      domain.RouteGenerationStore
	engine     domain.RouteGenerationEngine
	pass       domain.PassengerReader
	tenantDest domain.TenantDestinationReader
	carrier    domain.CarrierReader
	vehicle    domain.VehicleReader
	driver     domain.DriverReader
	contract   domain.ContractMotorReader
	routes     domain.RouteMotorReader
	binder     domain.ProposalPassengerBinder
}

// NewGenerateRoutesUseCase constructs the use case.
func NewGenerateRoutesUseCase(
	repo domain.RouteRepository,
	store domain.RouteGenerationStore,
	engine domain.RouteGenerationEngine,
	pass domain.PassengerReader,
	client domain.TenantDestinationReader,
	carrier domain.CarrierReader,
	vehicle domain.VehicleReader,
	driver domain.DriverReader,
	contract domain.ContractMotorReader,
	routes domain.RouteMotorReader,
	binder domain.ProposalPassengerBinder,
) *GenerateRoutesUseCase {
	return &GenerateRoutesUseCase{
		repo: repo, store: store, engine: engine, pass: pass, tenantDest: client,
		carrier: carrier, vehicle: vehicle, driver: driver, contract: contract, routes: routes, binder: binder,
	}
}

// GenerateRoutesInput is the HTTP body for POST /routes/generate.
type GenerateRoutesInput struct {
	TenantID     uuid.UUID
	UserID       uuid.UUID
	Mode         domain.GenerateMode
	CarrierID    uuid.UUID
	PassengerIDs []uuid.UUID
	VehicleID    *uuid.UUID
}

// GenerateRoutesOutput contains the persisted execution row.
type GenerateRoutesOutput struct {
	Execution domain.RouteGenerationExecution
}

func (uc *GenerateRoutesUseCase) Execute(ctx context.Context, in GenerateRoutesInput) (GenerateRoutesOutput, error) {
	start := time.Now()
	log := slog.Default().With(
		slog.String("correlation_id", platformmw.CorrelationIDFromContext(ctx)),
		slog.String("tenant_id", in.TenantID.String()),
		slog.String("mode", string(in.Mode)),
		slog.Int("passenger_count", len(in.PassengerIDs)),
	)
	if !in.Mode.Valid() {
		return GenerateRoutesOutput{}, &domain.ValidationError{Field: "mode", Rule: "invalid", Message: "invalid mode"}
	}
	if in.CarrierID == uuid.Nil {
		return GenerateRoutesOutput{}, &domain.ValidationError{Field: "carrier_id", Rule: "required", Message: "carrier_id is required"}
	}
	if len(in.PassengerIDs) == 0 {
		return GenerateRoutesOutput{}, &domain.NoPassengersSelectedError{}
	}
	eligible, err := uc.pass.ListMotorEligiblePassengers(ctx, in.TenantID, in.PassengerIDs)
	if err != nil {
		return GenerateRoutesOutput{}, err
	}
	if len(eligible) == 0 {
		return GenerateRoutesOutput{}, &domain.NoGeocodedPassengersError{}
	}

	routeCount, err := uc.routes.CountActiveRoutesByCarrier(ctx, in.TenantID, in.CarrierID)
	if err != nil {
		return GenerateRoutesOutput{}, err
	}
	if in.Mode == domain.GenerateModeRedistribute && routeCount == 0 {
		return GenerateRoutesOutput{}, &domain.RedistributeNoRoutesError{}
	}

	vid, did, deadline, err := uc.repo.GetLatestRouteVehicleDriverDeadline(ctx, in.TenantID)
	if err != nil {
		return GenerateRoutesOutput{}, err
	}
	if in.VehicleID != nil {
		vid = *in.VehicleID
	}
	if err := validateRouteAssignments(ctx, in.TenantID, in.CarrierID, vid, did,
		uc.repo, uc.carrier, uc.vehicle, uc.driver, uc.tenantDest); err != nil {
		return GenerateRoutesOutput{}, err
	}
	lat, lng, st, err := uc.tenantDest.GetDestination(ctx, in.TenantID)
	if err != nil {
		return GenerateRoutesOutput{}, err
	}
	if strings.TrimSpace(st) != "active" {
		return GenerateRoutesOutput{}, &domain.TenantSuspendedError{}
	}

	capacity, category, _, err := uc.vehicle.GetVehicleCapacityCategoryAndStatus(ctx, in.TenantID, vid)
	if err != nil {
		return GenerateRoutesOutput{}, err
	}

	contractInfo, err := uc.contract.GetCarrierMotorInfo(ctx, in.TenantID, in.CarrierID)
	if err != nil {
		return GenerateRoutesOutput{}, err
	}
	contractInfo.ExistingRouteCount = routeCount
	contractInfo.VehicleCapacity = capacity
	contractInfo.VehicleCategory = category

	var existing []domain.MotorExistingRoute
	if in.Mode == domain.GenerateModeRedistribute {
		existing, err = uc.routes.ListRedistributeSlots(ctx, in.TenantID, in.CarrierID)
		if err != nil {
			return GenerateRoutesOutput{}, err
		}
	}

	engineIn := domain.RouteGenerationEngineInput{
		Mode:            in.Mode,
		TenantID:        in.TenantID,
		VehicleID:       vid,
		DriverID:        did,
		ArrivalDeadline: deadline,
		FactoryLat:      lat,
		FactoryLng:      lng,
		Passengers:      eligible,
		Contract:        *contractInfo,
		ExistingRoutes:  existing,
	}

	proposals, err := uc.engine.BuildProposals(ctx, engineIn)
	if err != nil {
		log.Error("route generation engine failed",
			slog.Duration("duration_ms", time.Since(start)),
			slog.String("error", err.Error()),
		)
		return GenerateRoutesOutput{}, err
	}

	exec := domain.RouteGenerationExecution{
		ID:        uuid.New(),
		TenantID:  in.TenantID,
		CreatedBy: in.UserID,
		Status:    domain.RouteGenerationExecutionPending,
	}
	if err := uc.store.InsertExecution(ctx, &exec); err != nil {
		return GenerateRoutesOutput{}, err
	}

	carrierName, _, err := uc.carrier.GetCarrierNameAndStatus(ctx, in.TenantID, in.CarrierID)
	if err != nil {
		return GenerateRoutesOutput{}, err
	}
	carrierSlug := domain.CarrierSlug(carrierName)

	for i, p := range proposals {
		if p.ExistingRouteID != nil {
			if err := uc.binder.AssignPassengersToRoute(ctx, in.TenantID, *p.ExistingRouteID, p.PickupStops); err != nil {
				return GenerateRoutesOutput{}, err
			}
			if err := uc.store.InsertLink(ctx, in.TenantID, exec.ID, *p.ExistingRouteID); err != nil {
				return GenerateRoutesOutput{}, err
			}
			continue
		}

		seq, err := uc.repo.NextInternalCodeSequence(ctx, in.TenantID, in.CarrierID)
		if err != nil {
			return GenerateRoutesOutput{}, err
		}
		internalCode := fmt.Sprintf("R-%s-%04d", carrierSlug, seq)
		codeSuffix := strings.ReplaceAll(exec.ID.String(), "-", "")
		if len(codeSuffix) > 32 {
			codeSuffix = codeSuffix[:32]
		}
		code := fmt.Sprintf("AUTO-%s-%03d", codeSuffix, i+1)
		if len(code) > 50 {
			code = code[:50]
		}
		rt := &domain.Route{
			ID:                uuid.New(),
			TenantID:          in.TenantID,
			CarrierID:         in.CarrierID,
			VehicleID:         p.VehicleID,
			DriverID:          p.DriverID,
			InternalCode:      internalCode,
			Code:              code,
			Name:              p.Name,
			ArrivalDeadline:   p.ArrivalDeadline,
			OperationalStatus: domain.OperationalInactive,
			ApprovalStatus:    domain.ApprovalAwaitingApproval,
			Status:            domain.RouteStatusDraft,
			PublishedVersion:  0,
		}
		if err := uc.repo.Create(ctx, rt); err != nil {
			return GenerateRoutesOutput{}, err
		}
		if err := uc.store.InsertLink(ctx, in.TenantID, exec.ID, rt.ID); err != nil {
			return GenerateRoutesOutput{}, err
		}
		stopSeq := 1
		for _, stop := range p.PickupStops {
			if _, err := uc.binder.CreatePickupAndAssignBagPassengers(ctx, in.TenantID, rt.ID, stopSeq, stop.Lat, stop.Lng, stop.PassengerIDs); err != nil {
				return GenerateRoutesOutput{}, err
			}
			stopSeq++
		}
		if err := uc.binder.CreateFactoryStop(ctx, in.TenantID, rt.ID, stopSeq, p.FactoryLat, p.FactoryLng); err != nil {
			return GenerateRoutesOutput{}, err
		}
	}

	log.Info("route generation completed",
		slog.Duration("duration_ms", time.Since(start)),
		slog.Int("proposal_count", len(proposals)),
		slog.String("osrm_status", "ok"),
	)
	return GenerateRoutesOutput{Execution: exec}, nil
}

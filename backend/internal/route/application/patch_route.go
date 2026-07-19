package application

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/google/uuid"

	auditdomain "github.com/FlavioVilaca/tracking/internal/audit/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

// PatchRouteUseCase applies partial updates or archives a route (PATCH).
type PatchRouteUseCase struct {
	repo      domain.RouteRepository
	carrier   domain.CarrierReader
	vehicle   domain.VehicleReader
	driver    domain.DriverReader
	client    domain.TenantDestinationReader
	passenger domain.PassengerReader
	detail    *RouteDetailBuilder
	audit     auditdomain.Recorder
}

func NewPatchRouteUseCase(
	repo domain.RouteRepository,
	carrier domain.CarrierReader,
	vehicle domain.VehicleReader,
	driver domain.DriverReader,
	client domain.TenantDestinationReader,
	passenger domain.PassengerReader,
	detail *RouteDetailBuilder,
	audit auditdomain.Recorder,
) *PatchRouteUseCase {
	return &PatchRouteUseCase{
		repo: repo, carrier: carrier, vehicle: vehicle, driver: driver, client: client, passenger: passenger, detail: detail, audit: audit,
	}
}

type PatchRouteInput struct {
	TenantID        uuid.UUID
	ID              uuid.UUID
	Name            *string
	Code            *string
	CarrierID       *uuid.UUID
	VehicleID       *uuid.UUID
	DriverID        *uuid.UUID
	ArrivalDeadline *string
	UnitCost        *float64
	Status          *domain.RouteStatus
}

func (uc *PatchRouteUseCase) Execute(ctx context.Context, in PatchRouteInput) (RouteDetail, error) {
	cur, err := uc.repo.GetByID(ctx, in.TenantID, in.ID)
	if err != nil {
		return RouteDetail{}, err
	}
	if cur.Status == domain.RouteStatusArchived {
		if in.Status != nil && *in.Status == domain.RouteStatusArchived && !patchHasNonStatusFields(in) {
			return uc.detail.Build(ctx, cur, nil)
		}
		return RouteDetail{}, &domain.RouteImmutableError{Reason: "archived route cannot be modified"}
	}

	if in.Status != nil {
		switch *in.Status {
		case domain.RouteStatusArchived:
			return uc.archive(ctx, cur)
		case domain.RouteStatusPublished:
			return RouteDetail{}, &domain.StatusTransitionNotAllowedError{
				Message: "use POST /routes/{id}/publish to set status published",
			}
		case domain.RouteStatusDraft:
			return RouteDetail{}, &domain.StatusTransitionNotAllowedError{
				Message: "status draft cannot be set via PATCH",
			}
		default:
			return RouteDetail{}, &domain.ValidationError{Field: "status", Rule: "invalid", Message: "invalid status"}
		}
	}

	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if n == "" {
			return RouteDetail{}, &domain.ValidationError{Field: "name", Rule: "required", Message: "name cannot be empty"}
		}
		cur.Name = n
	}
	if in.Code != nil {
		c := strings.TrimSpace(*in.Code)
		if c == "" {
			return RouteDetail{}, &domain.RouteCodeRequiredError{}
		}
		cur.Code = c
	}
	if in.CarrierID != nil {
		cur.CarrierID = *in.CarrierID
	}
	if in.VehicleID != nil {
		cur.VehicleID = *in.VehicleID
	}
	if in.DriverID != nil {
		cur.DriverID = *in.DriverID
	}
	if in.ArrivalDeadline != nil {
		cur.ArrivalDeadline = strings.TrimSpace(*in.ArrivalDeadline)
	}
	if in.UnitCost != nil {
		if *in.UnitCost < 0 {
			return RouteDetail{}, &domain.ValidationError{Field: "unit_cost", Rule: "min", Message: "unit_cost must be >= 0"}
		}
		v := *in.UnitCost
		cur.UnitCost = &v
	}

	if err := validateRouteAssignments(ctx, in.TenantID, cur.CarrierID, cur.VehicleID, cur.DriverID,
		uc.repo, uc.carrier, uc.vehicle, uc.driver, uc.client); err != nil {
		return RouteDetail{}, err
	}
	if err := uc.repo.Update(ctx, cur); err != nil {
		return RouteDetail{}, err
	}
	updated, err := uc.repo.GetByID(ctx, in.TenantID, in.ID)
	if err != nil {
		return RouteDetail{}, err
	}
	return uc.detail.Build(ctx, updated, nil)
}

func (uc *PatchRouteUseCase) archive(ctx context.Context, cur *domain.Route) (RouteDetail, error) {
	if cur.Status == domain.RouteStatusArchived {
		d, _ := uc.detail.Build(ctx, cur, nil)
		return d, nil
	}
	activeExec, err := uc.repo.HasActiveExecutions(ctx, cur.TenantID, cur.ID)
	if err != nil {
		return RouteDetail{}, err
	}
	if activeExec {
		return RouteDetail{}, &domain.ActiveExecutionsBlockArchiveError{}
	}
	if err := uc.repo.UpdateStatus(ctx, cur.TenantID, cur.ID, domain.RouteStatusArchived); err != nil {
		return RouteDetail{}, err
	}
	updated, err := uc.repo.GetByID(ctx, cur.TenantID, cur.ID)
	if err != nil {
		return RouteDetail{}, err
	}
	affected, err := uc.passenger.CountActivePassengersForRoute(ctx, cur.TenantID, cur.ID)
	if err != nil {
		return RouteDetail{}, err
	}
	detail, err := uc.detail.Build(ctx, updated, nil)
	if err != nil {
		return RouteDetail{}, err
	}
	detail.AffectedPassengersCount = affected
	if uc.audit != nil {
		uid := middleware.UserIDFromContext(ctx)
		role := middleware.UserRoleFromContext(ctx)
		tid := cur.TenantID
		rid := cur.ID
		diff, _ := json.Marshal(map[string]any{"status": map[string]any{"from": string(cur.Status), "to": string(domain.RouteStatusArchived)}})
		uc.audit.Record(ctx, auditdomain.Event{
			TenantID:      &tid,
			ActorUserID:   uid,
			ActorRole:     role,
			Action:        "update",
			EntityType:    "route",
			EntityID:      &rid,
			DiffJSON:      diff,
			CorrelationID: middleware.CorrelationIDFromContext(ctx),
		})
	}
	return detail, nil
}

func patchHasNonStatusFields(in PatchRouteInput) bool {
	return in.Name != nil || in.Code != nil || in.CarrierID != nil || in.VehicleID != nil ||
		in.DriverID != nil || in.ArrivalDeadline != nil || in.UnitCost != nil
}

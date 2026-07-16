package application

import (
	"context"
	"sort"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

// CreatePickupPointUseCase appends a pickup on a route and assigns passengers (passenger.manage, RN-07.21).
type CreatePickupPointUseCase struct {
	pickupRepo  domain.PickupPointRepository
	routeReader domain.RouteReader
	tenantCfg   domain.TenantConfigReader
	routeTx     PickupCreateAssigner
}

type PickupCreateAssigner interface {
	CreatePickupAndAssignPassengers(ctx context.Context, pp *domain.PickupPoint, passengerIDs []uuid.UUID) error
}

func NewCreatePickupPointUseCase(
	pickupRepo domain.PickupPointRepository,
	routeReader domain.RouteReader,
	tenantCfg domain.TenantConfigReader,
	routeTx PickupCreateAssigner,
) *CreatePickupPointUseCase {
	return &CreatePickupPointUseCase{pickupRepo: pickupRepo, routeReader: routeReader, tenantCfg: tenantCfg, routeTx: routeTx}
}

type CreatePickupPointInput struct {
	TenantID           uuid.UUID
	RouteID            uuid.UUID
	PassengerIDs       []uuid.UUID
	ReferenceName      string
	AddressDescription *string
	Lat                float64
	Lng                float64
}

func (uc *CreatePickupPointUseCase) Execute(ctx context.Context, in CreatePickupPointInput) (*domain.PickupPoint, error) {
	if len(in.PassengerIDs) == 0 {
		return nil, &domain.ValidationError{Field: "passenger_ids", Rule: "required", Message: "at least one passenger_id required"}
	}
	routeCtx, err := uc.routeReader.GetRoutePickupAnchorContext(ctx, in.TenantID, in.RouteID)
	if err != nil {
		return nil, err
	}
	ref, err := validatePickupReferenceName(in.ReferenceName)
	if err != nil {
		return nil, err
	}
	if in.Lat < -90 || in.Lat > 90 || in.Lng < -180 || in.Lng > 180 {
		return nil, &domain.ValidationError{Field: "lat", Rule: "range", Message: "invalid coordinates"}
	}
	existing, err := uc.pickupRepo.ListByRoute(ctx, in.TenantID, in.RouteID)
	if err != nil {
		return nil, err
	}
	anchors := buildRoutePickupAnchors(routeCtx, existing)
	if err := validatePickupWithinRouteArea(in.Lat, in.Lng, anchors); err != nil {
		return nil, err
	}
	minM, err := uc.tenantCfg.GetMinStopDistanceM(ctx, in.TenantID)
	if err != nil {
		return nil, err
	}
	if len(existing) > 0 {
		last := existing[len(existing)-1]
		if err := appendPickupMinDistanceToLast([]domain.PickupPoint{last}, in.Lat, in.Lng, minM); err != nil {
			return nil, err
		}
	}
	maxSeq, err := uc.pickupRepo.MaxSequenceOrder(ctx, in.TenantID, in.RouteID)
	if err != nil {
		return nil, err
	}
	pp := &domain.PickupPoint{
		ID:                 uuid.New(),
		TenantID:           in.TenantID,
		RouteID:            in.RouteID,
		SequenceOrder:      maxSeq + 1,
		ReferenceName:      ref,
		AddressDescription: in.AddressDescription,
		Lat:                in.Lat,
		Lng:                in.Lng,
	}
	if err := uc.routeTx.CreatePickupAndAssignPassengers(ctx, pp, in.PassengerIDs); err != nil {
		return nil, err
	}
	return uc.pickupRepo.GetByID(ctx, in.TenantID, pp.ID)
}

// ListPickupPointsByRouteUseCase lists pickups (route.read).
type ListPickupPointsByRouteUseCase struct {
	repo        domain.PickupPointRepository
	routeReader domain.RouteReader
}

func NewListPickupPointsByRouteUseCase(repo domain.PickupPointRepository, rr domain.RouteReader) *ListPickupPointsByRouteUseCase {
	return &ListPickupPointsByRouteUseCase{repo: repo, routeReader: rr}
}

func (uc *ListPickupPointsByRouteUseCase) Execute(ctx context.Context, tenantID, routeID uuid.UUID) ([]domain.PickupPoint, error) {
	if _, _, err := uc.routeReader.GetRouteForPassengerValidation(ctx, tenantID, routeID); err != nil {
		return nil, err
	}
	return uc.repo.ListByRoute(ctx, tenantID, routeID)
}

// GetPickupPointUseCase returns one pickup (route.read).
type GetPickupPointUseCase struct {
	repo        domain.PickupPointRepository
	routeReader domain.RouteReader
}

func NewGetPickupPointUseCase(repo domain.PickupPointRepository, rr domain.RouteReader) *GetPickupPointUseCase {
	return &GetPickupPointUseCase{repo: repo, routeReader: rr}
}

func (uc *GetPickupPointUseCase) Execute(ctx context.Context, tenantID, routeID, pickupID uuid.UUID) (*domain.PickupPoint, error) {
	if _, _, err := uc.routeReader.GetRouteForPassengerValidation(ctx, tenantID, routeID); err != nil {
		return nil, err
	}
	pp, err := uc.repo.GetByID(ctx, tenantID, pickupID)
	if err != nil {
		return nil, err
	}
	if pp.RouteID != routeID {
		return nil, &domain.PickupPointNotFoundError{}
	}
	return pp, nil
}

// UpdatePickupPointUseCase replaces pickup fields (passenger.manage).
type UpdatePickupPointUseCase struct {
	repo        domain.PickupPointRepository
	routeReader domain.RouteReader
	tenantCfg   domain.TenantConfigReader
}

func NewUpdatePickupPointUseCase(repo domain.PickupPointRepository, rr domain.RouteReader, tc domain.TenantConfigReader) *UpdatePickupPointUseCase {
	return &UpdatePickupPointUseCase{repo: repo, routeReader: rr, tenantCfg: tc}
}

type UpdatePickupPointInput struct {
	TenantID           uuid.UUID
	RouteID            uuid.UUID
	PickupID           uuid.UUID
	ReferenceName      *string
	AddressDescription *string
	Lat                *float64
	Lng                *float64
	SequenceOrder      *int
}

func (uc *UpdatePickupPointUseCase) Execute(ctx context.Context, in UpdatePickupPointInput) (*domain.PickupPoint, error) {
	if _, _, err := uc.routeReader.GetRouteForPassengerValidation(ctx, in.TenantID, in.RouteID); err != nil {
		return nil, err
	}
	pp, err := uc.repo.GetByID(ctx, in.TenantID, in.PickupID)
	if err != nil {
		return nil, err
	}
	if pp.RouteID != in.RouteID {
		return nil, &domain.PickupPointNotFoundError{}
	}
	if in.ReferenceName != nil {
		s, err := validatePickupReferenceName(*in.ReferenceName)
		if err != nil {
			return nil, err
		}
		pp.ReferenceName = s
	}
	if in.AddressDescription != nil {
		pp.AddressDescription = in.AddressDescription
	}
	if in.Lat != nil {
		pp.Lat = *in.Lat
	}
	if in.Lng != nil {
		pp.Lng = *in.Lng
	}
	if in.Lat != nil || in.Lng != nil {
		routeCtx, err := uc.routeReader.GetRoutePickupAnchorContext(ctx, in.TenantID, in.RouteID)
		if err != nil {
			return nil, err
		}
		all, err := uc.repo.ListByRoute(ctx, in.TenantID, in.RouteID)
		if err != nil {
			return nil, err
		}
		others := make([]domain.PickupPoint, 0, len(all))
		for _, x := range all {
			if x.ID != pp.ID {
				others = append(others, x)
			}
		}
		anchors := buildRoutePickupAnchors(routeCtx, others)
		if err := validatePickupWithinRouteArea(pp.Lat, pp.Lng, anchors); err != nil {
			return nil, err
		}
	}
	if in.SequenceOrder != nil {
		if *in.SequenceOrder < 1 {
			return nil, &domain.ValidationError{Field: "sequence_order", Rule: "range", Message: "sequence_order must be >= 1"}
		}
		pp.SequenceOrder = *in.SequenceOrder
	}
	if pp.Lat < -90 || pp.Lat > 90 || pp.Lng < -180 || pp.Lng > 180 {
		return nil, &domain.ValidationError{Field: "lat", Rule: "range", Message: "invalid coordinates"}
	}
	minM, err := uc.tenantCfg.GetMinStopDistanceM(ctx, in.TenantID)
	if err != nil {
		return nil, err
	}
	all, err := uc.repo.ListByRoute(ctx, in.TenantID, in.RouteID)
	if err != nil {
		return nil, err
	}
	ordered := make([]domain.PickupPoint, 0, len(all))
	for _, x := range all {
		if x.ID == pp.ID {
			ordered = append(ordered, *pp)
			continue
		}
		ordered = append(ordered, x)
	}
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].SequenceOrder == ordered[j].SequenceOrder {
			return ordered[i].ID.String() < ordered[j].ID.String()
		}
		return ordered[i].SequenceOrder < ordered[j].SequenceOrder
	})
	if err := validatePickupSequenceMinDistance(ordered, minM); err != nil {
		return nil, err
	}
	if err := uc.repo.Update(ctx, pp); err != nil {
		return nil, err
	}
	return uc.repo.GetByID(ctx, in.TenantID, in.PickupID)
}

// DeletePickupPointUseCase removes a pickup when no active passengers linked (passenger.manage, RN-07.10).
type DeletePickupPointUseCase struct {
	repo        domain.PickupPointRepository
	passenger   domain.PassengerRepository
	routeReader domain.RouteReader
}

func NewDeletePickupPointUseCase(repo domain.PickupPointRepository, pr domain.PassengerRepository, rr domain.RouteReader) *DeletePickupPointUseCase {
	return &DeletePickupPointUseCase{repo: repo, passenger: pr, routeReader: rr}
}

func (uc *DeletePickupPointUseCase) Execute(ctx context.Context, tenantID, routeID, pickupID uuid.UUID) error {
	if _, _, err := uc.routeReader.GetRouteForPassengerValidation(ctx, tenantID, routeID); err != nil {
		return err
	}
	pp, err := uc.repo.GetByID(ctx, tenantID, pickupID)
	if err != nil {
		return err
	}
	if pp.RouteID != routeID {
		return &domain.PickupPointNotFoundError{}
	}
	n, err := uc.passenger.CountActiveAtPickupPoint(ctx, tenantID, pickupID)
	if err != nil {
		return err
	}
	if n > 0 {
		return &domain.PickupHasActivePassengersError{}
	}
	return uc.repo.Delete(ctx, tenantID, pickupID)
}

// ReorderPickupPointsUseCase sets full order from pickup_point_ids (passenger.manage, RN-07.6).
type ReorderPickupPointsUseCase struct {
	repo        domain.PickupPointRepository
	routeReader domain.RouteReader
	tenantCfg   domain.TenantConfigReader
}

func NewReorderPickupPointsUseCase(repo domain.PickupPointRepository, rr domain.RouteReader, tc domain.TenantConfigReader) *ReorderPickupPointsUseCase {
	return &ReorderPickupPointsUseCase{repo: repo, routeReader: rr, tenantCfg: tc}
}

func (uc *ReorderPickupPointsUseCase) Execute(ctx context.Context, tenantID, routeID uuid.UUID, orderedIDs []uuid.UUID) ([]domain.PickupPoint, error) {
	if _, _, err := uc.routeReader.GetRouteForPassengerValidation(ctx, tenantID, routeID); err != nil {
		return nil, err
	}
	all, err := uc.repo.ListByRoute(ctx, tenantID, routeID)
	if err != nil {
		return nil, err
	}
	if len(orderedIDs) != len(all) {
		return nil, &domain.ValidationError{Field: "pickup_point_ids", Rule: "length", Message: "pickup_point_ids must list every pickup on the route"}
	}
	byID := make(map[uuid.UUID]domain.PickupPoint, len(all))
	for _, p := range all {
		byID[p.ID] = p
	}
	ordered := make([]domain.PickupPoint, 0, len(orderedIDs))
	for _, id := range orderedIDs {
		p, ok := byID[id]
		if !ok {
			return nil, &domain.ValidationError{Field: "pickup_point_ids", Rule: "unknown", Message: "unknown pickup id for this route"}
		}
		ordered = append(ordered, p)
	}
	minM, err := uc.tenantCfg.GetMinStopDistanceM(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if err := validatePickupSequenceMinDistance(ordered, minM); err != nil {
		return nil, err
	}
	updates := make([]domain.SequenceOrderUpdate, len(ordered))
	for i, p := range ordered {
		updates[i] = domain.SequenceOrderUpdate{ID: p.ID, SequenceOrder: i + 1, TenantID: tenantID, RouteID: routeID}
	}
	if err := uc.repo.BulkUpdateSequenceOrder(ctx, updates); err != nil {
		return nil, err
	}
	return uc.repo.ListByRoute(ctx, tenantID, routeID)
}

package application

import (
	"context"
	"sort"

	"github.com/google/uuid"

	passengerdomain "github.com/FlavioVilaca/tracking/internal/passenger/domain"
	routedomain "github.com/FlavioVilaca/tracking/internal/route/domain"
	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

// RouteExecutionDriverGetter loads a route execution with driver ownership checks.
type RouteExecutionDriverGetter interface {
	Execute(ctx context.Context, tenantID, userID, executionID uuid.UUID) (*rexecd.RouteExecution, error)
}

// GetDriverRouteOperationalViewUseCase returns execution context + route geometry + stops + active passengers for the driver UI (M17 / RN-17.11).
type GetDriverRouteOperationalViewUseCase struct {
	getExec    RouteExecutionDriverGetter
	routes     routedomain.RouteRepository
	pickups    passengerdomain.PickupPointRepository
	passengers passengerdomain.PassengerRepository
	events     rexecd.ExecutionEventRepository
}

// NewGetDriverRouteOperationalViewUseCase wires read-side dependencies (no HTTP).
func NewGetDriverRouteOperationalViewUseCase(
	getExec RouteExecutionDriverGetter,
	routes routedomain.RouteRepository,
	pickups passengerdomain.PickupPointRepository,
	passengers passengerdomain.PassengerRepository,
	events rexecd.ExecutionEventRepository,
) *GetDriverRouteOperationalViewUseCase {
	return &GetDriverRouteOperationalViewUseCase{
		getExec:    getExec,
		routes:     routes,
		pickups:    pickups,
		passengers: passengers,
		events:     events,
	}
}

// OperationalPickupStop is one ordered pickup for map / coleta UI.
type OperationalPickupStop struct {
	ID            uuid.UUID
	SequenceOrder int
	ReferenceName string
	Lat           float64
	Lng           float64
}

// OperationalPassengerRow is a minimal passenger projection for boarding lists.
type OperationalPassengerRow struct {
	ID            uuid.UUID
	Name          string
	PickupPointID *uuid.UUID
	PhotoURL      *string
}

// DriverRouteOperationalView aggregates read models for the driver operational screen.
type DriverRouteOperationalView struct {
	Execution                *rexecd.RouteExecution
	RouteName                string
	RouteCode                string
	EncodedPolyline          *string
	RoutePublishedVersionNow int
	RouteVersionMismatch     bool
	PickupStops              []OperationalPickupStop
	Passengers               []OperationalPassengerRow
}

// Execute loads the execution (ownership-checked), route row, active pickups and active passengers on that route.
func (uc *GetDriverRouteOperationalViewUseCase) Execute(ctx context.Context, tenantID, userID, executionID uuid.UUID) (*DriverRouteOperationalView, error) {
	ex, err := uc.getExec.Execute(ctx, tenantID, userID, executionID)
	if err != nil {
		return nil, err
	}
	rt, err := uc.routes.GetByID(ctx, tenantID, ex.RouteID)
	if err != nil {
		return nil, err
	}
	if rt == nil {
		return nil, rexecd.RouteExecutionNotFoundError()
	}
	pps, err := uc.pickups.ListByRoute(ctx, tenantID, ex.RouteID)
	if err != nil {
		return nil, err
	}
	stops := make([]OperationalPickupStop, 0, len(pps))
	for _, pp := range pps {
		stops = append(stops, OperationalPickupStop{
			ID:            pp.ID,
			SequenceOrder: pp.SequenceOrder,
			ReferenceName: pp.ReferenceName,
			Lat:           pp.Lat,
			Lng:           pp.Lng,
		})
	}
	sort.Slice(stops, func(i, j int) bool {
		if stops[i].SequenceOrder == stops[j].SequenceOrder {
			return stops[i].ID.String() < stops[j].ID.String()
		}
		return stops[i].SequenceOrder < stops[j].SequenceOrder
	})
	rid := ex.RouteID
	st := passengerdomain.PassengerStatusActive
	passRows, _, err := uc.passengers.List(ctx, passengerdomain.PassengerFilter{
		TenantID: tenantID,
		RouteID:  &rid,
		Status:   &st,
		Page:     1,
		Limit:    500,
	})
	if err != nil {
		return nil, err
	}
	exclude := map[uuid.UUID]struct{}{}
	if ex.ContingenciaRef != nil {
		resolved, err := uc.events.ListPassengerIDsBoardingResolvedForExecution(ctx, tenantID, *ex.ContingenciaRef)
		if err != nil {
			return nil, err
		}
		for _, pid := range resolved {
			exclude[pid] = struct{}{}
		}
	}
	pax := operationalPassengerRowsFromList(passRows, exclude)
	mismatch := false
	if ex.RoutePublishedVersion != nil && *ex.RoutePublishedVersion != rt.PublishedVersion {
		mismatch = true
	}
	return &DriverRouteOperationalView{
		Execution:                ex,
		RouteName:                rt.Name,
		RouteCode:                rt.Code,
		EncodedPolyline:          rt.EncodedPolyline,
		RoutePublishedVersionNow: rt.PublishedVersion,
		RouteVersionMismatch:     mismatch,
		PickupStops:              stops,
		Passengers:               pax,
	}, nil
}

// operationalPassengerRowsFromList builds boarding rows, omitting passengers already boarded/absent
// on a prior execution (used when ex.ContingenciaRef is set — RN-17.18).
func operationalPassengerRowsFromList(passRows []passengerdomain.Passenger, exclude map[uuid.UUID]struct{}) []OperationalPassengerRow {
	out := make([]OperationalPassengerRow, 0, len(passRows))
	for _, p := range passRows {
		if exclude != nil {
			if _, skip := exclude[p.ID]; skip {
				continue
			}
		}
		out = append(out, OperationalPassengerRow{
			ID:            p.ID,
			Name:          p.Name,
			PickupPointID: p.PickupPointID,
			PhotoURL:      p.PhotoURL,
		})
	}
	return out
}

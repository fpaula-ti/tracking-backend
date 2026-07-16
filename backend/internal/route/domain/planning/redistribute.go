package planning

import (
	"sort"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

// RedistributePassengers assigns each passenger to the route with most remaining capacity (greedy).
func RedistributePassengers(
	passengers []PassengerPoint,
	slots []ExistingRouteSlot,
	mergeRadiusM float64,
) ([]RedistributeAssignment, error) {
	totalCap := 0
	for _, s := range slots {
		totalCap += s.RemainingCapacity()
	}
	if len(passengers) > totalCap {
		return nil, &domain.CapacityExceededClosedContractError{
			Requested: len(passengers),
			Available: totalCap,
		}
	}
	byRoute := make(map[uuid.UUID][]PassengerPoint)
	order := append([]ExistingRouteSlot(nil), slots...)
	sort.Slice(order, func(i, j int) bool {
		return order[i].RemainingCapacity() > order[j].RemainingCapacity()
	})
	idx := 0
	for _, p := range passengers {
		placed := false
		for attempt := 0; attempt < len(order); attempt++ {
			slot := order[(idx+attempt)%len(order)]
			if len(byRoute[slot.RouteID]) >= slot.RemainingCapacity() {
				continue
			}
			byRoute[slot.RouteID] = append(byRoute[slot.RouteID], p)
			idx = (idx + attempt + 1) % len(order)
			placed = true
			break
		}
		if !placed {
			return nil, &domain.CapacityExceededClosedContractError{
				Requested: len(passengers),
				Available: totalCap,
			}
		}
	}
	var out []RedistributeAssignment
	for _, slot := range slots {
		pts := byRoute[slot.RouteID]
		if len(pts) == 0 {
			continue
		}
		out = append(out, RedistributeAssignment{
			RouteID:           slot.RouteID,
			PassengerIDs:      passengerIDs(pts),
			NewPickupGroups:   GroupByCoordinates(pts, mergeRadiusM),
		})
	}
	return out, nil
}

func passengerIDs(pts []PassengerPoint) []uuid.UUID {
	ids := make([]uuid.UUID, len(pts))
	for i, p := range pts {
		ids[i] = p.ID
	}
	return ids
}

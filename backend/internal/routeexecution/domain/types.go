package domain

import "strings"

// JourneyStatus persisted in driver_journeys.status.
type JourneyStatus string

const (
	JourneyActive JourneyStatus = "active"
	JourneyClosed JourneyStatus = "closed"
)

func (s JourneyStatus) Valid() bool {
	switch s {
	case JourneyActive, JourneyClosed:
		return true
	default:
		return false
	}
}

// RouteExecutionDirection is routes.direction for an execution row.
type RouteExecutionDirection string

const (
	DirectionOutbound RouteExecutionDirection = "outbound"
	DirectionInbound  RouteExecutionDirection = "inbound"
)

func (d RouteExecutionDirection) Valid() bool {
	switch d {
	case DirectionOutbound, DirectionInbound:
		return true
	default:
		return false
	}
}

// RouteExecutionStatus is route_executions.status.
type RouteExecutionStatus string

const (
	ExecPlanned                RouteExecutionStatus = "planned"
	ExecInProgress             RouteExecutionStatus = "in_progress"
	ExecCompleted              RouteExecutionStatus = "completed"
	ExecInterruptedContingency RouteExecutionStatus = "interrupted_contingency"
	ExecAwaitingDriver         RouteExecutionStatus = "awaiting_driver"
	ExecCancelled              RouteExecutionStatus = "cancelled"
)

func (s RouteExecutionStatus) Valid() bool {
	switch s {
	case ExecPlanned, ExecInProgress, ExecCompleted,
		ExecInterruptedContingency, ExecAwaitingDriver, ExecCancelled:
		return true
	default:
		return false
	}
}

// ExecutionEventType is execution_events.event_type.
type ExecutionEventType string

const (
	EventJourneyStart     ExecutionEventType = "journey_start"
	EventJourneyEnd       ExecutionEventType = "journey_end"
	EventRouteStart       ExecutionEventType = "route_start"
	EventRouteEnd         ExecutionEventType = "route_end"
	EventPassengerBoarded ExecutionEventType = "passenger_boarded"
	EventPassengerAbsent  ExecutionEventType = "passenger_absent"
	EventStopCompleted    ExecutionEventType = "stop_completed"
	EventNote             ExecutionEventType = "note"
	EventVehicleBreakdown ExecutionEventType = "vehicle_breakdown"
)

func (e ExecutionEventType) Valid() bool {
	switch e {
	case EventJourneyStart, EventJourneyEnd, EventRouteStart, EventRouteEnd,
		EventPassengerBoarded, EventPassengerAbsent, EventStopCompleted, EventNote, EventVehicleBreakdown:
		return true
	default:
		return false
	}
}

func (e ExecutionEventType) Normalize() ExecutionEventType {
	return ExecutionEventType(strings.TrimSpace(string(e)))
}

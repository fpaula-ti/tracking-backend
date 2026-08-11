// Package routeoptimization owns the asynchronous, spatial route study workflow.
package routeoptimization

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type Status string

const (
	StatusQueued    Status = "queued"
	StatusRunning   Status = "running"
	StatusCompleted Status = "completed"
	StatusPartial   Status = "partial"
	StatusFailed    Status = "failed"
	StatusCancelled Status = "cancelled"
	StatusApproved  Status = "approved"
)

type Study struct {
	ID              uuid.UUID  `json:"id"`
	TenantID        uuid.UUID  `json:"tenant_id"`
	RequestedBy     uuid.UUID  `json:"requested_by"`
	Name            string     `json:"name"`
	ArrivalDeadline string     `json:"arrival_deadline"`
	Status          Status     `json:"status"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	CompletedAt     *time.Time `json:"completed_at,omitempty"`
}

type ResultSummary struct {
	VehicleCount    int   `json:"vehicle_count"`
	DistanceMeters  int64 `json:"distance_meters"`
	DurationSeconds int64 `json:"duration_seconds"`
}

// BaselineSummary is the immutable operational state captured when the study is requested.
// It intentionally contains route data only, never passenger identity or address data.
type BaselineSummary struct {
	Metrics ResultSummary          `json:"metrics"`
	Routes  []BaselineRouteSummary `json:"routes"`
}

type BaselineRouteSummary struct {
	RouteID         uuid.UUID `json:"route_id"`
	Code            string    `json:"code"`
	Name            string    `json:"name"`
	VehicleID       uuid.UUID `json:"vehicle_id"`
	PassengerCount  int       `json:"passenger_count"`
	DistanceMeters  int64     `json:"distance_meters"`
	DurationSeconds int64     `json:"duration_seconds"`
	EncodedPolyline *string   `json:"encoded_polyline,omitempty"`
}

type ProposedRouteSummary struct {
	ID              uuid.UUID `json:"id"`
	VehicleID       uuid.UUID `json:"vehicle_id"`
	CarrierID       uuid.UUID `json:"carrier_id"`
	RouteOrder      int       `json:"route_order"`
	PassengerCount  int       `json:"passenger_count"`
	DistanceMeters  int64     `json:"distance_meters"`
	DurationSeconds int64     `json:"duration_seconds"`
	EncodedPolyline *string   `json:"encoded_polyline,omitempty"`
}

type UnassignedPassenger struct {
	PassengerID uuid.UUID `json:"passenger_id"`
	ReasonCode  string    `json:"reason_code"`
	Detail      *string   `json:"detail,omitempty"`
}

type StudyDetail struct {
	Study
	Baseline   BaselineSummary        `json:"baseline"`
	Result     *ResultSummary         `json:"result,omitempty"`
	Routes     []ProposedRouteSummary `json:"routes"`
	Unassigned []UnassignedPassenger  `json:"unassigned"`
}

type Profile struct {
	MaxWalkingMeters  int `json:"max_walking_meters"`
	StopServiceSecond int `json:"stop_service_seconds"`
	MaxRouteSeconds   int `json:"max_route_seconds"`
}

type Point struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
}

type Vehicle struct {
	ID        uuid.UUID `json:"id"`
	CarrierID uuid.UUID `json:"carrier_id"`
	Capacity  int       `json:"capacity"`
	Start     Point     `json:"start"`
}

type Stop struct {
	ID           int         `json:"id"`
	Location     Point       `json:"location"`
	PassengerIDs []uuid.UUID `json:"passenger_ids"`
}

type Problem struct {
	StudyID         uuid.UUID
	TenantID        uuid.UUID
	DeadlineSeconds int
	Destination     Point
	Profile         Profile
	Vehicles        []Vehicle
	Stops           []Stop
	Unassigned      map[uuid.UUID]string
}

type SolverRoute struct {
	VehicleID       uuid.UUID
	CarrierID       uuid.UUID
	DistanceMeters  int64
	DurationSeconds int64
	StopIDs         []int
	EncodedPolyline string
}

type SolverResult struct {
	Routes          []SolverRoute
	UnassignedStops map[int]string
	Raw             []byte
}

type Solver interface {
	Solve(context.Context, Problem) (SolverResult, error)
}

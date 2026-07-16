package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// SimulationFilter lists simulations for a tenant.
type SimulationFilter struct {
	ClientID *uuid.UUID
	Status   *Status
	Limit    int
	Offset   int
}

// StatusTransition applies a validated lifecycle change.
type StatusTransition struct {
	To                   Status
	RejectionReason      *string
	DiscardReason        *string
	FactoryApprovalNotes *string
	ScheduledImplementOn *time.Time
}

// RouteInput is read-model data for an input route (M08).
type RouteInput struct {
	ID               uuid.UUID
	ClientID         uuid.UUID
	VehicleID        uuid.UUID
	ArrivalDeadline  time.Time
	MaxDurationMin   int
	TotalKm          float64
	DepotLat         float64
	DepotLng         float64
	UpdatedAt        time.Time
}

// PassengerInput is read-model data for simulation clustering (M07).
type PassengerInput struct {
	ID            uuid.UUID
	RouteID       uuid.UUID
	PickupPointID *uuid.UUID
	Lat           float64
	Lng           float64
	UpdatedAt     time.Time
}

// SimulationRepository persists simulation lifecycle and results.
type SimulationRepository interface {
	Create(ctx context.Context, sim *RouteSimulation) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*RouteSimulation, error)
	List(ctx context.Context, tenantID uuid.UUID, f SimulationFilter) ([]RouteSimulation, int64, error)
	UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, t StatusTransition) error
	SaveResult(ctx context.Context, result *SimulationResult) error
	GetResult(ctx context.Context, tenantID, simID uuid.UUID) (*SimulationResult, error)
	SetProposalPdfKeys(ctx context.Context, tenantID, simID uuid.UUID, internalKey, factoryKey string) error
	SaveInputSnapshots(ctx context.Context, snapshots []InputSnapshot) error
	GetInputSnapshots(ctx context.Context, simID uuid.UUID) ([]InputSnapshot, error)
	GetScheduledDue(ctx context.Context, today time.Time) ([]RouteSimulation, error)
	MarkImplemented(ctx context.Context, tenantID, id, implementedBy uuid.UUID, at time.Time) error
}

// RoutingEngine computes route geometry from ordered coordinates (M08 adapter).
type RoutingEngine interface {
	RouteGeometry(ctx context.Context, ordered []LatLng) (polyline string, km, durationMin float64, err error)
}

// RouteReader loads routes scoped to a client (M08).
type RouteReader interface {
	GetRoutesForSimulation(ctx context.Context, tenantID, clientID uuid.UUID, ids []uuid.UUID) ([]RouteInput, error)
}

// PassengerReader loads active passengers for routes (M07).
type PassengerReader interface {
	GetActivePassengersByRoute(ctx context.Context, tenantID uuid.UUID, routeIDs []uuid.UUID) ([]PassengerInput, error)
}

// VehicleReader loads vehicle capacities (M05).
type VehicleReader interface {
	GetCapacities(ctx context.Context, tenantID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]int, error)
}

// FinancialBaselineReader reads latest cost/km baseline (M13).
type FinancialBaselineReader interface {
	LatestCostPerKm(ctx context.Context, tenantID, routeID uuid.UUID) (decimal.Decimal, bool, error)
}

// StaleDataDetector compares snapshots against live entity timestamps.
type StaleDataDetector interface {
	HasStaleEntities(ctx context.Context, snaps []InputSnapshot) (bool, []uuid.UUID, error)
}

// PushDispatcher sends FCM notifications on implementation (RN-14.12).
type PushDispatcher interface {
	NotifyImplementation(ctx context.Context, tenantID uuid.UUID, sim RouteSimulation, result SimulationResult) error
}

// ProposalPDFRenderer renders internal and factory PDF variants (RN-14.13).
type ProposalPDFRenderer interface {
	RenderInternal(ctx context.Context, sim RouteSimulation, res SimulationResult) ([]byte, error)
	RenderFactory(ctx context.Context, sim RouteSimulation, res SimulationResult) ([]byte, error)
}

// ObjectStorage stores PDF objects and presigns GET URLs.
type ObjectStorage interface {
	Put(ctx context.Context, key string, body []byte, contentType string) error
	PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error)
}

// ProductionApplier applies proposed routes to production (stub in v1).
type ProductionApplier interface {
	Apply(ctx context.Context, sim RouteSimulation, res SimulationResult) error
}

// JobPublisher enqueues async simulation generation (in-process runner in v1).
type JobPublisher interface {
	EnqueueGeneration(ctx context.Context, tenantID, simulationID uuid.UUID) error
}

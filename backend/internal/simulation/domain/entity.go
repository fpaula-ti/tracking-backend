package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

const AlgorithmVersionV1 = "sim-v1-kmeans-nn-osrm"

type SimulationType string

const (
	SimTypeReorganization    SimulationType = "reorganization"
	SimTypeMerge             SimulationType = "merge"
	SimTypeSplit               SimulationType = "split"
	SimTypeVehicleChange       SimulationType = "vehicle_change"
	SimTypeFuelPriceScenario   SimulationType = "fuel_price_scenario"
)

type Status string

const (
	StatusGenerated              Status = "generated"
	StatusProposed               Status = "proposed"
	StatusPendingFactoryApproval Status = "pending_factory_approval"
	StatusApproved               Status = "approved"
	StatusScheduled              Status = "scheduled"
	StatusImplemented            Status = "implemented"
	StatusRejected               Status = "rejected"
	StatusDiscarded              Status = "discarded"
)

type EntityType string

const (
	EntityTypeRoute       EntityType = "route"
	EntityTypePassenger   EntityType = "passenger"
	EntityTypeVehicle     EntityType = "vehicle"
	EntityTypePickupPoint EntityType = "pickup_point"
)

// RouteSimulation is the lifecycle header for a route simulation (RN-14.2).
type RouteSimulation struct {
	ID                   uuid.UUID
	TenantID             uuid.UUID
	ClientID             uuid.UUID
	Name                 string
	Description          string
	SimulationType       SimulationType
	InputRouteIDs        []uuid.UUID
	Parameters           json.RawMessage
	Status               Status
	AlgorithmVersion     string
	CreatedBy            uuid.UUID
	CreatedAt            time.Time
	UpdatedAt            time.Time
	ScheduledImplementOn *time.Time
	ImplementedAt        *time.Time
	ImplementedBy        *uuid.UUID
	NotificationsSentAt  *time.Time
	RejectionReason      *string
	DiscardReason        *string
	FactoryApprovalNotes *string
}

// SimulationResult holds algorithm output for a simulation.
type SimulationResult struct {
	ID                       uuid.UUID
	TenantID                 uuid.UUID
	SimulationID             uuid.UUID
	KmBefore                 *float64
	KmAfter                  *float64
	EstimatedCostBefore      *float64
	EstimatedCostAfter       *float64
	EstimatedSavings         *float64
	ConfidenceIntervalPct    *float64
	ProposedRoutes           ProposedRoutes
	MapComparativeData       json.RawMessage
	Disclaimers              []string
	ProposalPDFInternalS3Key *string
	ProposalPDFFactoryS3Key  *string
	CreatedAt                time.Time
}

// InputSnapshot captures entity updated_at at generation time (RN-14.10).
type InputSnapshot struct {
	ID                       uuid.UUID
	TenantID                 uuid.UUID
	SimulationID             uuid.UUID
	EntityType               EntityType
	EntityID                 uuid.UUID
	CapturedEntityUpdatedAt  time.Time
	CreatedAt                time.Time
}

// ProposedRouteStop is one ordered stop in a proposed route.
type ProposedRouteStop struct {
	SequenceOrder int       `json:"sequence_order"`
	PickupPointID uuid.UUID `json:"pickup_point_id,omitempty"`
	PassengerIDs  []uuid.UUID `json:"passenger_ids,omitempty"`
	Lat           float64   `json:"lat"`
	Lng           float64   `json:"lng"`
}

// ProposedRoute is one route in the simulation output.
type ProposedRoute struct {
	RouteID           uuid.UUID           `json:"route_id,omitempty"`
	SuggestedVehicleID uuid.UUID          `json:"suggested_vehicle_id,omitempty"`
	Polyline          string              `json:"polyline,omitempty"`
	Km                float64             `json:"km"`
	DurationMin       float64             `json:"duration_min"`
	Stops             []ProposedRouteStop `json:"stops"`
}

// ProposedRoutes is the JSONB value stored in route_simulation_results.
type ProposedRoutes struct {
	Routes []ProposedRoute `json:"routes"`
}

// DefaultDisclaimers returns mandatory estimate disclaimers (RN-14.1).
func DefaultDisclaimers() []string {
	return []string{
		"Resultado é estimativa; trânsito e comportamento real podem alterar custos e tempos.",
		"Intervalo de confiança típico: ±15–25% sobre a economia estimada.",
		"Dados de entrada refletem o momento da geração; alterações posteriores exigem revisão.",
	}
}

func ValidSimulationTypes() []SimulationType {
	return []SimulationType{
		SimTypeReorganization,
		SimTypeMerge,
		SimTypeSplit,
		SimTypeVehicleChange,
		SimTypeFuelPriceScenario,
	}
}

func IsValidSimulationType(t SimulationType) bool {
	for _, v := range ValidSimulationTypes() {
		if t == v {
			return true
		}
	}
	return false
}

// NewRouteSimulation validates and constructs a simulation in generated status.
func NewRouteSimulation(
	tenantID, clientID uuid.UUID,
	name, description string,
	simulationType SimulationType,
	inputRouteIDs []uuid.UUID,
	parameters json.RawMessage,
	createdBy uuid.UUID,
) (*RouteSimulation, error) {
	if name == "" {
		return nil, ErrInvalidSimulationName
	}
	if len(inputRouteIDs) < 1 {
		return nil, ErrEmptyInputRoutes
	}
	if !IsValidSimulationType(simulationType) {
		return nil, ErrInvalidSimulationType
	}
	if parameters == nil {
		parameters = json.RawMessage(`{}`)
	}
	now := time.Now().UTC()
	return &RouteSimulation{
		ID:               uuid.New(),
		TenantID:         tenantID,
		ClientID:         clientID,
		Name:             name,
		Description:      description,
		SimulationType:   simulationType,
		InputRouteIDs:    append([]uuid.UUID(nil), inputRouteIDs...),
		Parameters:       parameters,
		Status:           StatusGenerated,
		AlgorithmVersion: AlgorithmVersionV1,
		CreatedBy:        createdBy,
		CreatedAt:        now,
		UpdatedAt:        now,
	}, nil
}

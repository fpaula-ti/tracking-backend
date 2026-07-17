package domain

// EventType is persisted in operational_cost_events.event_type.
// Fork scope: only fuel_supply (liters + odometer).
type EventType string

const (
	EventFuelSupply EventType = "fuel_supply"
)

func (e EventType) Valid() bool {
	return e == EventFuelSupply
}

func (e EventType) String() string { return string(e) }

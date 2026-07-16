package domain

// EventType is persisted in operational_cost_events.event_type.
type EventType string

const (
	EventFuelSupply   EventType = "fuel_supply"
	EventMaintenance  EventType = "maintenance"
	EventFixedCharge  EventType = "fixed_charge"
	EventReversal     EventType = "reversal"
	EventAdjustment   EventType = "adjustment"
)

func (e EventType) Valid() bool {
	switch e {
	case EventFuelSupply, EventMaintenance, EventFixedCharge, EventReversal, EventAdjustment:
		return true
	default:
		return false
	}
}

func (e EventType) String() string { return string(e) }

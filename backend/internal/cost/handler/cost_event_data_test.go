package handler

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	costd "github.com/FlavioVilaca/tracking/internal/cost/domain"
)

func TestCostEventData_emptyPayload(t *testing.T) {
	t.Parallel()
	id := uuid.MustParse("660e8400-e29b-41d4-a716-446655440001")
	ev := costd.CostEvent{
		ID:            id,
		TenantID:      id,
		VehicleID:     id,
		EventType:     costd.EventFuelSupply,
		OccurredAt:    time.Date(2024, 1, 2, 15, 4, 5, 0, time.UTC),
		Amount:        "12.34",
		Currency:      "BRL",
		Source:        "web",
		CreatedBy:     id,
		CreatedAt:     time.Date(2024, 1, 3, 0, 0, 0, 0, time.UTC),
		Payload:       nil,
		ClientEventID: id,
	}
	m := costEventData(ev)
	attr := m["attributes"].(map[string]any)
	if attr["payload"] == nil {
		t.Fatal("expected payload map")
	}
}

func TestCostEventData_withRefersAndReason(t *testing.T) {
	t.Parallel()
	id := uuid.MustParse("770e8400-e29b-41d4-a716-446655440002")
	ref := uuid.MustParse("880e8400-e29b-41d4-a716-446655440003")
	reason := "x"
	raw, err := json.Marshal(map[string]any{"a": 1})
	if err != nil {
		t.Fatal(err)
	}
	ev := costd.CostEvent{
		ID:                id,
		TenantID:        id,
		VehicleID:       id,
		EventType:       costd.EventFuelSupply,
		OccurredAt:      time.Now().UTC(),
		Amount:          "-10.00",
		Currency:        "BRL",
		Source:          "web",
		CreatedBy:       id,
		CreatedAt:       time.Now().UTC(),
		RefersToEventID: &ref,
		Reason:          &reason,
		Payload:         raw,
		ClientEventID:   id,
	}
	m := costEventData(ev)
	attr := m["attributes"].(map[string]any)
	if attr["refers_to_event_id"] != ref.String() || attr["reason"] != "x" {
		t.Fatalf("attrs: %#v", attr)
	}
}

func TestMustParseFloat(t *testing.T) {
	t.Parallel()
	if mustParseFloat("1.5") != 1.5 {
		t.Fatal("parse 1.5")
	}
	if mustParseFloat("nope") != 0 {
		t.Fatal("invalid should be 0")
	}
}

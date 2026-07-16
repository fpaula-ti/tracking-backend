package handler

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

func TestJourneyToJSON_roundTrip(t *testing.T) {
	t.Parallel()
	j := rexecd.DriverJourney{
		ID:              uuid.New(),
		TenantID:        uuid.New(),
		DriverID:        uuid.New(),
		OperationalDate: time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC),
		Status:          rexecd.JourneyActive,
		StartedAt:       time.Now().UTC(),
		StartLat:        ptrF(1.5),
		StartLng:        ptrF(-2.25),
		CreatedAt:       time.Now().UTC(),
		UpdatedAt:       time.Now().UTC(),
	}
	m := journeyToJSON(&j, nil, nil)
	b, err := json.Marshal(m)
	require.NoError(t, err)
	require.Contains(t, string(b), `"status":"active"`)
	require.Contains(t, string(b), `"driver_base_lat":null`)
}

func TestJourneyToJSON_driverBaseCoords(t *testing.T) {
	t.Parallel()
	j := rexecd.DriverJourney{
		ID:              uuid.New(),
		TenantID:        uuid.New(),
		DriverID:        uuid.New(),
		OperationalDate: time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC),
		Status:          rexecd.JourneyActive,
		StartedAt:       time.Now().UTC(),
		CreatedAt:       time.Now().UTC(),
		UpdatedAt:       time.Now().UTC(),
	}
	lat, lng := -23.55, -46.63
	m := journeyToJSON(&j, &lat, &lng)
	require.InDelta(t, lat, m["driver_base_lat"], 1e-9)
	require.InDelta(t, lng, m["driver_base_lng"], 1e-9)
}

func TestRouteExecutionToJSON_nullables(t *testing.T) {
	t.Parallel()
	ref := uuid.New()
	ref2 := uuid.New()
	x := rexecd.RouteExecution{
		ID:                    uuid.New(),
		TenantID:              uuid.New(),
		JourneyID:             uuid.New(),
		RouteID:               uuid.New(),
		OperationalDate:       time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC),
		Direction:             rexecd.DirectionInbound,
		EffectiveVehicleID:    uuid.New(),
		EffectiveDriverID:     uuid.New(),
		Status:                rexecd.ExecCompleted,
		RoutePublishedVersion: ptrIntJSON(9),
		ContingenciaRef:       &ref,
		CreatedAt:             time.Now().UTC(),
		UpdatedAt:             time.Now().UTC(),
	}
	x.StartedAt = ptrTime(time.Now().UTC())
	x.EndedAt = ptrTime(time.Now().UTC())
	m := routeExecutionToJSON(&x)
	require.Equal(t, ref.String(), m["contingencia_ref"])
	require.NotNil(t, m["started_at"])
	// overwrite contingency with another uuid still renders
	x.ContingenciaRef = &ref2
	m2 := routeExecutionToJSON(&x)
	require.Equal(t, ref2.String(), m2["contingencia_ref"])
}

func TestExecutionEventToJSON(t *testing.T) {
	t.Parallel()
	j := uuid.New()
	re := uuid.New()
	ev := rexecd.ExecutionEvent{
		ID:               uuid.New(),
		TenantID:         uuid.New(),
		JourneyID:        &j,
		RouteExecutionID: &re,
		EventType:        rexecd.EventRouteEnd,
		ClientEventID:    uuid.New(),
		DeviceOccurredAt: time.Now().UTC(),
		ReceivedAt:       time.Now().UTC(),
	}
	m := executionEventToJSON(&ev)
	require.Equal(t, re.String(), m["route_execution_id"])
}

func ptrF(v float64) *float64        { return &v }
func ptrTime(t time.Time) *time.Time { return &t }
func ptrIntJSON(v int) *int          { return &v }

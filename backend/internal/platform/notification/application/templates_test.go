package application

import (
	"testing"
	"time"

	"github.com/google/uuid"

	notifdomain "github.com/FlavioVilaca/tracking/internal/platform/notification/domain"
)

func TestBuildRouteChangeDriverMessage(t *testing.T) {
	t.Parallel()
	msg := BuildRouteChangeDriverMessage(notifdomain.RouteChangeParams{
		EffectiveDate: time.Date(2026, 4, 14, 0, 0, 0, 0, time.UTC),
		RouteName:     "Centro",
	})
	want := "A partir de 14/04/2026, sua rota Centro foi atualizada. Abra o app para ver o novo percurso."
	if msg != want {
		t.Fatalf("got %q want %q", msg, want)
	}
}

func TestBuildRouteChangeDriverMessage_emptyRouteName(t *testing.T) {
	t.Parallel()
	msg := BuildRouteChangeDriverMessage(notifdomain.RouteChangeParams{
		EffectiveDate: time.Date(2026, 4, 14, 0, 0, 0, 0, time.UTC),
		RouteName:     "   ",
	})
	if msg == "" || msg == "Centro" {
		t.Fatalf("expected fallback route name, got %q", msg)
	}
}

func TestBuildRouteChangePassengerMessage_withETA(t *testing.T) {
	t.Parallel()
	eta := time.Date(2026, 4, 14, 7, 35, 0, 0, time.UTC)
	msg := BuildRouteChangePassengerMessage(notifdomain.RouteChangeParams{
		EffectiveDate: time.Date(2026, 4, 14, 0, 0, 0, 0, time.UTC),
		RouteName:     "Centro",
		ETATime:       &eta,
	})
	want := "A partir de 14/04/2026, seu transporte será pela Rota Centro. Horário previsto de chegada no seu ponto: ~07:35."
	if msg != want {
		t.Fatalf("got %q want %q", msg, want)
	}
}

func TestBuildRouteChangePassengerMessage_withoutETA(t *testing.T) {
	t.Parallel()
	msg := BuildRouteChangePassengerMessage(notifdomain.RouteChangeParams{
		EffectiveDate: time.Date(2026, 4, 14, 0, 0, 0, 0, time.UTC),
		RouteName:     "Centro",
	})
	want := "A partir de 14/04/2026, seu transporte será pela Rota Centro."
	if msg != want {
		t.Fatalf("got %q want %q", msg, want)
	}
}

func TestBuildRouteChangePassengerMessage_emptyRouteName(t *testing.T) {
	t.Parallel()
	msg := BuildRouteChangePassengerMessage(notifdomain.RouteChangeParams{
		EffectiveDate: time.Date(2026, 4, 14, 0, 0, 0, 0, time.UTC),
	})
	if msg == "" {
		t.Fatal("expected non-empty message")
	}
}

func TestBuildRouteAssignDriverMessage(t *testing.T) {
	t.Parallel()
	if BuildRouteAssignDriverMessage() == "" {
		t.Fatal("expected non-empty assign message")
	}
}

func TestRouteChangeDataPayload_withoutExecutionID(t *testing.T) {
	t.Parallel()
	data := RouteChangeDataPayload("hello", nil)
	if data["route_update_message"] != "hello" {
		t.Fatalf("unexpected message %q", data["route_update_message"])
	}
	if _, ok := data["route_execution_id"]; ok {
		t.Fatal("execution id should be omitted")
	}
}

func TestRouteChangeDataPayload_withExecutionID(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	data := RouteChangeDataPayload("hello", &id)
	if data["route_execution_id"] != id.String() {
		t.Fatalf("got %q", data["route_execution_id"])
	}
}

func TestRouteChangeDataPayload_nilUUIDExecutionID(t *testing.T) {
	t.Parallel()
	id := uuid.Nil
	data := RouteChangeDataPayload("hello", &id)
	if _, ok := data["route_execution_id"]; ok {
		t.Fatal("nil execution id should be omitted")
	}
}

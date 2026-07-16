package infrastructure

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

func TestRouteMotorEngine_BuildProposals_Create(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/table/v1/driving/") {
			_, _ = w.Write([]byte(`{"code":"Ok","durations":[[0,60],[70,0]]}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	osrm := NewOSRMTableClient(srv.URL, srv.Client())
	engine := NewRouteMotorEngine(osrm)
	vid := uuid.New()
	out, err := engine.BuildProposals(context.Background(), domain.RouteGenerationEngineInput{
		Mode: domain.GenerateModeCreate,
		Passengers: []domain.MotorPassenger{
			{ID: uuid.New(), Lat: -23.55, Lng: -46.63},
			{ID: uuid.New(), Lat: -23.56, Lng: -46.64},
		},
		FactoryLat: -23.5,
		FactoryLng: -46.6,
		VehicleID:  vid,
		Contract: domain.MotorContractInfo{
			Modality:        "open",
			VehicleCapacity: 50,
			VehicleCategory: "bus",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 {
		t.Fatalf("expected 1 proposal, got %d", len(out))
	}
	if len(out[0].PickupStops) == 0 {
		t.Fatal("expected pickup stops")
	}
}

func TestRouteMotorEngine_BuildProposals_Create_OSRMUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	osrm := NewOSRMTableClient(srv.URL, srv.Client())
	engine := NewRouteMotorEngine(osrm)
	_, err := engine.BuildProposals(context.Background(), domain.RouteGenerationEngineInput{
		Mode: domain.GenerateModeCreate,
		Passengers: []domain.MotorPassenger{
			{ID: uuid.New(), Lat: -23.55, Lng: -46.63},
			{ID: uuid.New(), Lat: -23.56, Lng: -46.64},
		},
		FactoryLat: -23.5,
		FactoryLng: -46.6,
		VehicleID:  uuid.New(),
		Contract: domain.MotorContractInfo{
			Modality:        "open",
			VehicleCapacity: 50,
			VehicleCategory: "bus",
		},
	})
	if err == nil {
		t.Fatal("expected error")
	}
	var ru *domain.RoutingUnavailableError
	if !errors.As(err, &ru) {
		t.Fatalf("expected RoutingUnavailableError, got %T: %v", err, err)
	}
}

func TestRouteMotorEngine_BuildProposals_ContractFull(t *testing.T) {
	engine := NewRouteMotorEngine(NewOSRMTableClient("", nil))
	_, err := engine.BuildProposals(context.Background(), domain.RouteGenerationEngineInput{
		Mode: domain.GenerateModeCreate,
		Passengers: []domain.MotorPassenger{
			{ID: uuid.New(), Lat: -23.55, Lng: -46.63},
		},
		Contract: domain.MotorContractInfo{
			Modality:             "closed_contract",
			ContractedRouteCount: 10,
			ExistingRouteCount:   10,
			VehicleCapacity:      50,
		},
	})
	if err == nil {
		t.Fatal("expected error")
	}
	var cdf *domain.CreateDisabledContractFullError
	if !errors.As(err, &cdf) {
		t.Fatalf("got %T", err)
	}
}

func TestRouteMotorEngine_BuildProposals_VehicleNotAllowed(t *testing.T) {
	engine := NewRouteMotorEngine(NewOSRMTableClient("", nil))
	_, err := engine.BuildProposals(context.Background(), domain.RouteGenerationEngineInput{
		Mode: domain.GenerateModeCreate,
		Passengers: []domain.MotorPassenger{
			{ID: uuid.New(), Lat: -23.55, Lng: -46.63},
		},
		Contract: domain.MotorContractInfo{
			Modality:                 "open",
			VehicleCapacity:          50,
			VehicleCategory:          "bus",
			AllowedVehicleCategories: []string{"van"},
		},
	})
	if err == nil {
		t.Fatal("expected error")
	}
	var vna *domain.VehicleTypeNotAllowedError
	if !errors.As(err, &vna) {
		t.Fatalf("got %T", err)
	}
}

func TestRouteMotorEngine_BuildProposals_130Passengers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/table/v1/driving/") {
			path := strings.TrimPrefix(r.URL.Path, "/table/v1/driving/")
			path = strings.Split(path, "?")[0]
			n := len(strings.Split(path, ";"))
			durs := make([][]float64, n)
			for i := range durs {
				durs[i] = make([]float64, n)
			}
			_, _ = w.Write([]byte(`{"code":"Ok","durations":` + matrixJSON(n) + `}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	osrm := NewOSRMTableClient(srv.URL, srv.Client())
	engine := NewRouteMotorEngine(osrm)
	passengers := make([]domain.MotorPassenger, 130)
	for i := range passengers {
		passengers[i] = domain.MotorPassenger{ID: uuid.New(), Lat: -23.55 + float64(i)*0.001, Lng: -46.63}
	}
	out, err := engine.BuildProposals(context.Background(), domain.RouteGenerationEngineInput{
		Mode:       domain.GenerateModeCreate,
		Passengers: passengers,
		FactoryLat: -23.5,
		FactoryLng: -46.6,
		VehicleID:  uuid.New(),
		Contract: domain.MotorContractInfo{
			Modality:        "open",
			VehicleCapacity: 50,
			VehicleCategory: "bus",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 3 {
		t.Fatalf("got %d proposals, want 3", len(out))
	}
}

func matrixJSON(n int) string {
	rows := make([]string, n)
	for i := 0; i < n; i++ {
		cols := make([]string, n)
		for j := 0; j < n; j++ {
			if i == j {
				cols[j] = "0"
			} else {
				cols[j] = "100"
			}
		}
		rows[i] = "[" + strings.Join(cols, ",") + "]"
	}
	return "[" + strings.Join(rows, ",") + "]"
}

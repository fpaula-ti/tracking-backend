package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestCreateWebFuelSupply_InvalidInput(t *testing.T) {
	t.Parallel()
	uc := NewCreateWebFuelSupplyUseCase(newMemRepo(), nil, nil)
	tenant := uuid.MustParse("660e8400-e29b-41d4-a716-446655440001")
	user := uuid.MustParse("770e8400-e29b-41d4-a716-446655440002")
	vid := uuid.MustParse("880e8400-e29b-41d4-a716-446655440003")
	_, _, err := uc.Execute(context.Background(), tenant, user, CreateWebFuelSupplyInput{
		VehicleID:     vid,
		Liters:        0,
		Amount:        10,
		OdometerKm:    100,
		OccurredAt:    time.Now().UTC(),
		ClientEventID: uuid.New(),
	})
	var br *BusinessRuleViolation
	if err == nil {
		t.Fatal("expected error")
	}
	if !errors.As(err, &br) || br.Code != "INVALID_FUEL_INPUT" {
		t.Fatalf("unexpected err: %v", err)
	}
}

func TestCreateWebFuelSupply_Idempotent(t *testing.T) {
	t.Parallel()
	repo := newMemRepo()
	uc := NewCreateWebFuelSupplyUseCase(repo, nil, nil)
	tenant := uuid.MustParse("660e8400-e29b-41d4-a716-446655440001")
	user := uuid.MustParse("770e8400-e29b-41d4-a716-446655440002")
	vid := uuid.MustParse("880e8400-e29b-41d4-a716-446655440003")
	cid := uuid.MustParse("990e8400-e29b-41d4-a716-446655440004")
	in := CreateWebFuelSupplyInput{
		VehicleID:     vid,
		Liters:        40,
		Amount:        200,
		OdometerKm:    6000,
		OccurredAt:    time.Now().UTC(),
		ClientEventID: cid,
	}
	ev1, c1, err := uc.Execute(context.Background(), tenant, user, in)
	if err != nil || !c1 {
		t.Fatalf("first: err=%v created=%v", err, c1)
	}
	ev2, c2, err := uc.Execute(context.Background(), tenant, user, in)
	if err != nil || c2 {
		t.Fatalf("second: err=%v created=%v", err, c2)
	}
	if ev1.ID != ev2.ID {
		t.Fatalf("expected same id %v vs %v", ev1.ID, ev2.ID)
	}
}

func TestCreateWebFuelSupply_OdometerRegression(t *testing.T) {
	t.Parallel()
	repo := newMemRepo()
	repo.lastOdo[uuid.MustParse("880e8400-e29b-41d4-a716-446655440003")] = 5000
	uc := NewCreateWebFuelSupplyUseCase(repo, nil, nil)
	tenant := uuid.MustParse("660e8400-e29b-41d4-a716-446655440001")
	user := uuid.MustParse("770e8400-e29b-41d4-a716-446655440002")
	vid := uuid.MustParse("880e8400-e29b-41d4-a716-446655440003")
	var br *BusinessRuleViolation
	_, _, err := uc.Execute(context.Background(), tenant, user, CreateWebFuelSupplyInput{
		VehicleID:     vid,
		Liters:        40,
		Amount:        200,
		OdometerKm:    4999,
		OccurredAt:    time.Now().UTC(),
		ClientEventID: uuid.New(),
	})
	if err == nil || !errors.As(err, &br) || br.Code != "ODOMETER_REGRESSION" {
		t.Fatalf("expected ODOMETER_REGRESSION, got %v", err)
	}
}

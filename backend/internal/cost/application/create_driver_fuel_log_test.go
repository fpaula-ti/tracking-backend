package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	costd "github.com/FlavioVilaca/tracking/internal/cost/domain"
)

type stubVehicleResolver struct {
	vid uuid.UUID
	err error
}

func (s stubVehicleResolver) ResolveVehicleForDriverFuelLog(context.Context, uuid.UUID, uuid.UUID) (uuid.UUID, error) {
	return s.vid, s.err
}

func TestCreateDriverFuelLog_NoActiveJourney(t *testing.T) {
	t.Parallel()
	uc := NewCreateDriverFuelLogUseCase(newMemRepo(), stubVehicleResolver{err: costd.ErrNoActiveJourney}, nil, nil)
	tenant := uuid.MustParse("660e8400-e29b-41d4-a716-446655440001")
	drv := uuid.MustParse("770e8400-e29b-41d4-a716-446655440002")
	uid := uuid.MustParse("880e8400-e29b-41d4-a716-446655440003")
	_, _, err := uc.Execute(context.Background(), tenant, drv, uid, CreateDriverFuelLogInput{
		Liters:        10,
		Amount:        50,
		OdometerKm:    1000,
		OccurredAt:    time.Now().UTC(),
		ClientEventID: uuid.New(),
	})
	if !errors.Is(err, costd.ErrNoActiveJourney) {
		t.Fatalf("expected ErrNoActiveJourney, got %v", err)
	}
}

func TestCreateDriverFuelLog_Inserts(t *testing.T) {
	t.Parallel()
	repo := newMemRepo()
	vid := uuid.MustParse("aa0e8400-e29b-41d4-a716-446655440001")
	uc := NewCreateDriverFuelLogUseCase(repo, stubVehicleResolver{vid: vid}, nil, nil)
	tenant := uuid.MustParse("660e8400-e29b-41d4-a716-446655440001")
	drv := uuid.MustParse("770e8400-e29b-41d4-a716-446655440002")
	uid := uuid.MustParse("880e8400-e29b-41d4-a716-446655440003")
	ev, created, err := uc.Execute(context.Background(), tenant, drv, uid, CreateDriverFuelLogInput{
		Liters:        10,
		Amount:        50,
		OdometerKm:    1000,
		OccurredAt:    time.Now().UTC(),
		ClientEventID: uuid.New(),
	})
	if err != nil || !created || ev.VehicleID != vid {
		t.Fatalf("unexpected: err=%v created=%v vid=%v", err, created, ev.VehicleID)
	}
}

func TestCreateDriverFuelLog_Invalid(t *testing.T) {
	t.Parallel()
	uc := NewCreateDriverFuelLogUseCase(newMemRepo(), stubVehicleResolver{vid: uuid.New()}, nil, nil)
	tenant := uuid.MustParse("660e8400-e29b-41d4-a716-446655440001")
	var br *BusinessRuleViolation
	_, _, err := uc.Execute(context.Background(), tenant, uuid.New(), uuid.New(), CreateDriverFuelLogInput{
		Liters:        -1,
		Amount:        50,
		OdometerKm:    1000,
		OccurredAt:    time.Now().UTC(),
		ClientEventID: uuid.New(),
	})
	if err == nil || !errors.As(err, &br) {
		t.Fatalf("expected BusinessRuleViolation, got %v", err)
	}
}

func TestCreateDriverFuelLog_NoOperationalVehicle(t *testing.T) {
	t.Parallel()
	uc := NewCreateDriverFuelLogUseCase(newMemRepo(), stubVehicleResolver{err: costd.ErrNoOperationalVehicle}, nil, nil)
	_, _, err := uc.Execute(context.Background(), uuid.New(), uuid.New(), uuid.New(), CreateDriverFuelLogInput{
		Liters: 10, Amount: 50, OdometerKm: 1000, OccurredAt: time.Now().UTC(), ClientEventID: uuid.New(),
	})
	if !errors.Is(err, costd.ErrNoOperationalVehicle) {
		t.Fatalf("expected ErrNoOperationalVehicle, got %v", err)
	}
}

func TestCreateDriverFuelLog_OdometerRegression(t *testing.T) {
	t.Parallel()
	repo := newMemRepo()
	vid := uuid.New()
	repo.lastOdo[vid] = 8000
	uc := NewCreateDriverFuelLogUseCase(repo, stubVehicleResolver{vid: vid}, nil, nil)
	var br *BusinessRuleViolation
	_, _, err := uc.Execute(context.Background(), uuid.New(), uuid.New(), uuid.New(), CreateDriverFuelLogInput{
		Liters: 10, Amount: 50, OdometerKm: 7990, OccurredAt: time.Now().UTC(), ClientEventID: uuid.New(),
	})
	if err == nil || !errors.As(err, &br) || br.Code != "ODOMETER_REGRESSION" {
		t.Fatalf("expected ODOMETER_REGRESSION, got %v", err)
	}
}

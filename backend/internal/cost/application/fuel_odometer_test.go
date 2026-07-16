package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestValidateFuelOdometerNotRegression(t *testing.T) {
	t.Parallel()
	last := 5000.0
	err := validateFuelOdometerNotRegression(&last, 4000)
	var br *BusinessRuleViolation
	if err == nil || !errors.As(err, &br) || br.Code != ODOMETER_REGRESSION {
		t.Fatalf("expected ODOMETER_REGRESSION, got %v", err)
	}
	if err := validateFuelOdometerNotRegression(&last, 5000); err != nil {
		t.Fatalf("equal odometer should pass: %v", err)
	}
	if err := validateFuelOdometerNotRegression(nil, 100); err != nil {
		t.Fatalf("first fuel should pass: %v", err)
	}
}

func TestCreateWebFuelSupply_OdometerRegressionRejected(t *testing.T) {
	t.Parallel()
	repo := newMemRepo()
	vid := uuid.MustParse("880e8400-e29b-41d4-a716-446655440003")
	repo.lastOdo[vid] = 5000
	uc := NewCreateWebFuelSupplyUseCase(repo, nil, nil)
	tenant := uuid.MustParse("660e8400-e29b-41d4-a716-446655440001")
	user := uuid.MustParse("770e8400-e29b-41d4-a716-446655440002")
	_, _, err := uc.Execute(context.Background(), tenant, user, CreateWebFuelSupplyInput{
		VehicleID:     vid,
		Liters:        40,
		Amount:        200,
		OdometerKm:    4000,
		OccurredAt:    time.Now().UTC(),
		ClientEventID: uuid.New(),
	})
	var br *BusinessRuleViolation
	if err == nil || !errors.As(err, &br) || br.Code != ODOMETER_REGRESSION {
		t.Fatalf("expected ODOMETER_REGRESSION, got %v", err)
	}
}

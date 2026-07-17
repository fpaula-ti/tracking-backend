package application

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	costd "github.com/FlavioVilaca/tracking/internal/cost/domain"
)

func TestUseCases_NilReceiver(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tid := uuid.New()
	uid := uuid.New()

	var web *CreateWebFuelSupplyUseCase
	_, _, err := web.Execute(ctx, tid, uid, CreateWebFuelSupplyInput{})
	if err == nil {
		t.Fatal("expected err")
	}

	var drv *CreateDriverFuelLogUseCase
	_, _, err = drv.Execute(ctx, tid, uuid.New(), uid, CreateDriverFuelLogInput{})
	if err == nil {
		t.Fatal("expected err")
	}

	var list *ListFuelAlertsUseCase
	_, err = list.Execute(ctx, tid, costd.FuelAlertListFilter{})
	if err == nil {
		t.Fatal("expected err")
	}

	var review *ReviewFuelAlertUseCase
	_, err = review.Execute(ctx, tid, uuid.New(), uid, nil)
	if err == nil {
		t.Fatal("expected err")
	}
}

func TestListFuelAlerts_NilRepo(t *testing.T) {
	t.Parallel()
	uc := NewListFuelAlertsUseCase(nil)
	_, err := uc.Execute(context.Background(), uuid.New(), costd.FuelAlertListFilter{Page: 1, PerPage: 10})
	if err == nil {
		t.Fatal("expected err")
	}
}

func TestCreateWebFuelSupply_NilRepo(t *testing.T) {
	t.Parallel()
	uc := NewCreateWebFuelSupplyUseCase(nil, nil, nil)
	_, _, err := uc.Execute(context.Background(), uuid.New(), uuid.New(), CreateWebFuelSupplyInput{
		VehicleID:     uuid.New(),
		Liters:        10,
		OdometerKm:    100,
		OccurredAt:    time.Now().UTC(),
		ClientEventID: uuid.New(),
	})
	if err == nil {
		t.Fatal("expected err")
	}
}

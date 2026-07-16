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

	var maint *CreateMaintenanceUseCase
	_, _, err = maint.Execute(ctx, tid, uid, CreateMaintenanceInput{})
	if err == nil {
		t.Fatal("expected err")
	}

	var fixed *CreateFixedChargeUseCase
	_, _, err = fixed.Execute(ctx, tid, uid, CreateFixedChargeInput{})
	if err == nil {
		t.Fatal("expected err")
	}

	var rev *CreateReversalUseCase
	_, _, err = rev.Execute(ctx, tid, uid, CreateReversalInput{})
	if err == nil {
		t.Fatal("expected err")
	}

	var adj *CreateAdjustmentUseCase
	_, _, err = adj.Execute(ctx, tid, uid, CreateAdjustmentInput{})
	if err == nil {
		t.Fatal("expected err")
	}
}

func TestListCostEvents_WithData(t *testing.T) {
	t.Parallel()
	repo := newMemRepo()
	tenant := uuid.MustParse("660e8400-e29b-41d4-a716-446655440001")
	vid := uuid.MustParse("880e8400-e29b-41d4-a716-446655440003")
	now := time.Now().UTC()
	repo.events = append(repo.events,
		costd.CostEvent{
			ID: uuid.New(), TenantID: tenant, VehicleID: vid, EventType: costd.EventFuelSupply,
			OccurredAt: now, Amount: "10.00", Currency: "BRL", Source: "web",
			CreatedBy: uuid.New(), CreatedAt: now, Payload: []byte(`{}`), ClientEventID: uuid.New(),
		},
		costd.CostEvent{
			ID: uuid.New(), TenantID: tenant, VehicleID: vid, EventType: costd.EventMaintenance,
			OccurredAt: now, Amount: "20.00", Currency: "BRL", Source: "web",
			CreatedBy: uuid.New(), CreatedAt: now, Payload: []byte(`{}`), ClientEventID: uuid.New(),
		},
	)
	uc := NewListCostEventsUseCase(repo)
	out, total, err := uc.Execute(context.Background(), tenant, costd.ListFilter{Page: 1, PerPage: 10})
	if err != nil || total != 2 || len(out) != 2 {
		t.Fatalf("list: err=%v total=%d n=%d", err, total, len(out))
	}
}

func TestCreateMaintenance_OK(t *testing.T) {
	t.Parallel()
	uc := NewCreateMaintenanceUseCase(newMemRepo(), nil)
	tenant := uuid.MustParse("660e8400-e29b-41d4-a716-446655440001")
	user := uuid.MustParse("770e8400-e29b-41d4-a716-446655440002")
	vid := uuid.MustParse("880e8400-e29b-41d4-a716-446655440003")
	_, created, err := uc.Execute(context.Background(), tenant, user, CreateMaintenanceInput{
		VehicleID:     vid,
		Kind:          "corrective",
		Description:   "brake pads",
		Amount:        350,
		OccurredAt:    time.Now().UTC(),
		ClientEventID: uuid.New(),
	})
	if err != nil || !created {
		t.Fatalf("Execute: err=%v created=%v", err, created)
	}
}

func TestCreateFixedCharge_OK(t *testing.T) {
	t.Parallel()
	uc := NewCreateFixedChargeUseCase(newMemRepo(), nil)
	tenant := uuid.MustParse("660e8400-e29b-41d4-a716-446655440001")
	user := uuid.MustParse("770e8400-e29b-41d4-a716-446655440002")
	vid := uuid.MustParse("880e8400-e29b-41d4-a716-446655440003")
	_, created, err := uc.Execute(context.Background(), tenant, user, CreateFixedChargeInput{
		VehicleID:     vid,
		Category:      "other",
		Amount:        42,
		OccurredAt:    time.Now().UTC(),
		ClientEventID: uuid.New(),
	})
	if err != nil || !created {
		t.Fatalf("Execute: err=%v created=%v", err, created)
	}
}

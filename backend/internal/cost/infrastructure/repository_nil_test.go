package infrastructure

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	costd "github.com/FlavioVilaca/tracking/internal/cost/domain"
)

func TestRepository_NilPool(t *testing.T) {
	t.Parallel()
	r := NewRepository(nil)
	ctx := context.Background()
	ev := costd.CostEvent{
		ID: uuid.New(), TenantID: uuid.New(), VehicleID: uuid.New(),
		EventType: costd.EventFuelSupply, OccurredAt: time.Now().UTC(),
		Amount: "1.00", Currency: "BRL", Source: "web", CreatedBy: uuid.New(),
		Payload: []byte(`{}`), ClientEventID: uuid.New(),
	}
	_, err := r.Insert(ctx, ev)
	if err == nil {
		t.Fatal("expected error")
	}
	_, _, err = r.InsertOrGet(ctx, ev)
	if err == nil {
		t.Fatal("expected error")
	}
}

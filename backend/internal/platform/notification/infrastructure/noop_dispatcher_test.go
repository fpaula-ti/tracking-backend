package infrastructure

import (
	"context"
	"testing"

	"github.com/google/uuid"

	notifdomain "github.com/FlavioVilaca/tracking/internal/platform/notification/domain"
)

func TestNoOpPushDispatcher_allMethods(t *testing.T) {
	t.Parallel()
	var n NoOpPushDispatcher
	ctx := context.Background()
	tid := uuid.New()
	if err := n.SendRouteChangeToDrivers(ctx, tid, nil, notifdomain.RouteChangeParams{}); err != nil {
		t.Fatal(err)
	}
	if err := n.SendRouteChangeToPassengers(ctx, tid, nil, notifdomain.RouteChangeParams{}); err != nil {
		t.Fatal(err)
	}
	if err := n.SendRouteAssignToDriver(ctx, tid, uuid.New(), uuid.New()); err != nil {
		t.Fatal(err)
	}
}

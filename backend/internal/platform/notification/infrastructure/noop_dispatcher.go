package infrastructure

import (
	"context"

	"github.com/google/uuid"

	notifdomain "github.com/FlavioVilaca/tracking/internal/platform/notification/domain"
)

// NoOpPushDispatcher discards all push requests (Firebase disabled or tests).
type NoOpPushDispatcher struct{}

func (NoOpPushDispatcher) SendRouteChangeToDrivers(_ context.Context, _ uuid.UUID, _ []uuid.UUID, _ notifdomain.RouteChangeParams) error {
	return nil
}

func (NoOpPushDispatcher) SendRouteChangeToPassengers(_ context.Context, _ uuid.UUID, _ []uuid.UUID, _ notifdomain.RouteChangeParams) error {
	return nil
}

func (NoOpPushDispatcher) SendRouteAssignToDriver(_ context.Context, _, _ uuid.UUID, _ uuid.UUID) error {
	return nil
}

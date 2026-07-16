package application

import (
	"context"

	"github.com/google/uuid"

	notifdomain "github.com/FlavioVilaca/tracking/internal/platform/notification/domain"
)

// DriverUserLookup resolves a driver id to the auth user id for FCM token lookup.
type DriverUserLookup interface {
	DriverUserID(ctx context.Context, tenantID, driverID uuid.UUID) (uuid.UUID, error)
}

// PushDispatcher sends FCM data messages to mobile apps (driver and passenger).
type PushDispatcher interface {
	SendRouteChangeToDrivers(ctx context.Context, tenantID uuid.UUID, userIDs []uuid.UUID, p notifdomain.RouteChangeParams) error
	SendRouteChangeToPassengers(ctx context.Context, tenantID uuid.UUID, userIDs []uuid.UUID, p notifdomain.RouteChangeParams) error
	SendRouteAssignToDriver(ctx context.Context, tenantID, driverID, routeExecutionID uuid.UUID) error
}

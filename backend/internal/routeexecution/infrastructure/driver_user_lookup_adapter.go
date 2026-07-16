package infrastructure

import (
	"context"

	"github.com/google/uuid"

	notifapp "github.com/FlavioVilaca/tracking/internal/platform/notification/application"
	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

// DriverUserLookupAdapter resolves driver ids via route execution DriverReader.
type DriverUserLookupAdapter struct {
	Reader rexecd.DriverReader
}

func (a *DriverUserLookupAdapter) DriverUserID(ctx context.Context, tenantID, driverID uuid.UUID) (uuid.UUID, error) {
	if a == nil || a.Reader == nil {
		return uuid.Nil, nil
	}
	br, err := a.Reader.GetByID(ctx, tenantID, driverID)
	if err != nil {
		return uuid.Nil, err
	}
	if br == nil {
		return uuid.Nil, nil
	}
	return br.UserID, nil
}

var _ notifapp.DriverUserLookup = (*DriverUserLookupAdapter)(nil)

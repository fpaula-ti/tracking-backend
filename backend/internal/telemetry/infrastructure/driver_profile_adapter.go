package infrastructure

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
	tdomain "github.com/FlavioVilaca/tracking/internal/telemetry/domain"
)

type DriverProfileAdapter struct {
	inner rexecd.DriverReader
}

var _ tdomain.DriverProfileReader = (*DriverProfileAdapter)(nil)

func NewDriverProfileAdapter(inner rexecd.DriverReader) *DriverProfileAdapter {
	return &DriverProfileAdapter{inner: inner}
}

func (a *DriverProfileAdapter) GetByUserID(ctx context.Context, tenantID, userID uuid.UUID) (*tdomain.DriverProfile, error) {
	if a == nil || a.inner == nil {
		return nil, tdomain.ErrDriverProfileNotLinked
	}
	driver, err := a.inner.GetByUserID(ctx, tenantID, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, tdomain.ErrDriverProfileNotLinked
	}
	if err != nil {
		return nil, err
	}
	if driver == nil {
		return nil, tdomain.ErrDriverProfileNotLinked
	}
	return &tdomain.DriverProfile{ID: driver.ID}, nil
}

package application

import (
	"context"

	"github.com/google/uuid"

	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

// GetActiveJourneyUseCase resolves the driver's active envelope.
type GetActiveJourneyUseCase struct {
	jr rexecd.JourneyRepository
}

func NewGetActiveJourneyUseCase(jr rexecd.JourneyRepository) *GetActiveJourneyUseCase {
	return &GetActiveJourneyUseCase{jr: jr}
}

func (uc *GetActiveJourneyUseCase) Execute(ctx context.Context, tenantID, driverID uuid.UUID) (*rexecd.DriverJourney, error) {
	return uc.jr.GetActiveForDriver(ctx, tenantID, driverID)
}

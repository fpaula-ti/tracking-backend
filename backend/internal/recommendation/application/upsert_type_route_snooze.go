package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/recommendation/domain"
)

type UpsertTypeRouteSnoozeUseCase struct {
	repo  domain.InsightRepository
	clock domain.Clock
}

func NewUpsertTypeRouteSnoozeUseCase(repo domain.InsightRepository, clock domain.Clock) *UpsertTypeRouteSnoozeUseCase {
	return &UpsertTypeRouteSnoozeUseCase{repo: repo, clock: clock}
}

type UpsertTypeRouteSnoozeInput struct {
	TenantID    uuid.UUID
	InsightType domain.InsightType
	RouteID     uuid.UUID
	SnoozeUntil time.Time
	UserID      uuid.UUID
}

func (uc *UpsertTypeRouteSnoozeUseCase) Execute(ctx context.Context, in UpsertTypeRouteSnoozeInput) error {
	if uc.repo == nil {
		return domain.ErrRouteIDRequired
	}
	if in.RouteID == uuid.Nil {
		return domain.ErrRouteIDRequired
	}
	if !domain.IsValidInsightType(in.InsightType) {
		return domain.ErrInvalidInsightType
	}
	now := time.Now().UTC()
	if uc.clock != nil {
		now = uc.clock.Now().UTC()
	}
	if !in.SnoozeUntil.After(now) {
		return domain.ErrSnoozeInPast
	}
	return uc.repo.UpsertTypeRouteSnooze(ctx, domain.TypeRouteSnooze{
		ID:          uuid.New(),
		TenantID:    in.TenantID,
		InsightType: in.InsightType,
		RouteID:     in.RouteID,
		SnoozeUntil: in.SnoozeUntil.UTC(),
		CreatedBy:   in.UserID,
	})
}

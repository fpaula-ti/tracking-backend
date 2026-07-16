package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/recommendation/domain"
)

type SnoozeInsightUseCase struct {
	repo  domain.InsightRepository
	clock domain.Clock
}

func NewSnoozeInsightUseCase(repo domain.InsightRepository, clock domain.Clock) *SnoozeInsightUseCase {
	return &SnoozeInsightUseCase{repo: repo, clock: clock}
}

type SnoozeInsightInput struct {
	TenantID    uuid.UUID
	InsightID   uuid.UUID
	UserID      uuid.UUID
	SnoozeUntil time.Time
}

func (uc *SnoozeInsightUseCase) Execute(ctx context.Context, in SnoozeInsightInput) (domain.Insight, error) {
	if uc.repo == nil {
		return domain.Insight{}, domain.ErrInsightNotFound
	}
	now := time.Now().UTC()
	if uc.clock != nil {
		now = uc.clock.Now().UTC()
	}
	if !in.SnoozeUntil.After(now) {
		return domain.Insight{}, domain.ErrSnoozeInPast
	}
	return uc.repo.Snooze(ctx, in.TenantID, in.InsightID, in.SnoozeUntil.UTC(), in.UserID)
}

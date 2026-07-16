package application

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/occurrence/domain"
)

type CloseOccurrenceUseCase struct {
	repo domain.Repository
}

func NewCloseOccurrenceUseCase(repo domain.Repository) *CloseOccurrenceUseCase {
	return &CloseOccurrenceUseCase{repo: repo}
}

func (uc *CloseOccurrenceUseCase) Execute(ctx context.Context, tenantID, userID, id uuid.UUID, finalReport string) (*domain.Occurrence, error) {
	if strings.TrimSpace(finalReport) == "" {
		return nil, domain.ErrFinalReportRequired
	}
	return uc.repo.Close(ctx, tenantID, id, finalReport, userID, time.Now().UTC())
}

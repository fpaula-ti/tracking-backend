package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/occurrence/domain"
)

type AddEvidenceInput struct {
	TenantID     uuid.UUID
	UserID       uuid.UUID
	OccurrenceID uuid.UUID
	Kind         string
	Title        string
	Description  *string
	S3Key        *string
	URL          *string
}

type EvidenceUseCase struct {
	repo domain.Repository
}

func NewEvidenceUseCase(repo domain.Repository) *EvidenceUseCase {
	return &EvidenceUseCase{repo: repo}
}

func (uc *EvidenceUseCase) Add(ctx context.Context, in AddEvidenceInput) (*domain.OccurrenceEvidence, error) {
	e := &domain.OccurrenceEvidence{
		ID:           uuid.New(),
		TenantID:     in.TenantID,
		OccurrenceID: in.OccurrenceID,
		Kind:         in.Kind,
		Title:        in.Title,
		Description:  in.Description,
		S3Key:        in.S3Key,
		URL:          in.URL,
		UploadedBy:   in.UserID,
		CreatedAt:    time.Now().UTC(),
	}
	if err := uc.repo.AddEvidence(ctx, e); err != nil {
		return nil, err
	}
	return e, nil
}

func (uc *EvidenceUseCase) List(ctx context.Context, tenantID, occurrenceID uuid.UUID) ([]domain.OccurrenceEvidence, error) {
	return uc.repo.ListEvidences(ctx, tenantID, occurrenceID)
}

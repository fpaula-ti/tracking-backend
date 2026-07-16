package application

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/simulation/domain"
)

const pdfPresignTTL = 15 * time.Minute

// GenerateProposalPDFUseCase renders internal and factory PDFs and stores S3 keys (RN-14.13).
type GenerateProposalPDFUseCase struct {
	repo     domain.SimulationRepository
	renderer domain.ProposalPDFRenderer
	storage  domain.ObjectStorage
}

func NewGenerateProposalPDFUseCase(
	repo domain.SimulationRepository,
	renderer domain.ProposalPDFRenderer,
	storage domain.ObjectStorage,
) *GenerateProposalPDFUseCase {
	return &GenerateProposalPDFUseCase{repo: repo, renderer: renderer, storage: storage}
}

type GenerateProposalPDFOutput struct {
	InternalPDFURL string
	FactoryPDFURL  string
}

func (uc *GenerateProposalPDFUseCase) Execute(ctx context.Context, tenantID, simulationID uuid.UUID) (*GenerateProposalPDFOutput, error) {
	sim, err := uc.repo.GetByID(ctx, tenantID, simulationID)
	if err != nil {
		return nil, err
	}
	result, err := uc.repo.GetResult(ctx, tenantID, simulationID)
	if err != nil {
		return nil, err
	}
	internalBody, err := uc.renderer.RenderInternal(ctx, *sim, *result)
	if err != nil {
		return nil, err
	}
	factoryBody, err := uc.renderer.RenderFactory(ctx, *sim, *result)
	if err != nil {
		return nil, err
	}
	internalKey := fmt.Sprintf("simulations/%s/%s/internal.pdf", tenantID, simulationID)
	factoryKey := fmt.Sprintf("simulations/%s/%s/factory.pdf", tenantID, simulationID)
	if err := uc.storage.Put(ctx, internalKey, internalBody, "application/pdf"); err != nil {
		return nil, err
	}
	if err := uc.storage.Put(ctx, factoryKey, factoryBody, "application/pdf"); err != nil {
		return nil, err
	}
	if err := uc.repo.SetProposalPdfKeys(ctx, tenantID, simulationID, internalKey, factoryKey); err != nil {
		return nil, err
	}
	internalURL, err := uc.storage.PresignGet(ctx, internalKey, pdfPresignTTL)
	if err != nil {
		return nil, err
	}
	factoryURL, err := uc.storage.PresignGet(ctx, factoryKey, pdfPresignTTL)
	if err != nil {
		return nil, err
	}
	return &GenerateProposalPDFOutput{InternalPDFURL: internalURL, FactoryPDFURL: factoryURL}, nil
}

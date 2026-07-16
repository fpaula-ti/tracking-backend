package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/client/domain"
)

type GetClientUseCase struct {
	repo domain.ClientRepository
}

func NewGetClientUseCase(repo domain.ClientRepository) *GetClientUseCase {
	return &GetClientUseCase{repo: repo}
}

func (uc *GetClientUseCase) Execute(ctx context.Context, tenantID, id uuid.UUID) (*domain.Client, error) {
	return uc.repo.GetByID(ctx, tenantID, id)
}

type ListClientsInput struct {
	TenantID uuid.UUID
	Status   *domain.ClientStatus
	Page     int
	Limit    int
	Picklist bool
}

type ListClientsOutput struct {
	Clients []domain.Client
	Total   int
}

type ListClientsUseCase struct {
	repo domain.ClientRepository
}

func NewListClientsUseCase(repo domain.ClientRepository) *ListClientsUseCase {
	return &ListClientsUseCase{repo: repo}
}

func (uc *ListClientsUseCase) Execute(ctx context.Context, in ListClientsInput) (ListClientsOutput, error) {
	clients, total, err := uc.repo.List(ctx, domain.ClientFilter{
		TenantID: in.TenantID,
		Status:   in.Status,
		Page:     in.Page,
		Limit:    in.Limit,
		Picklist: in.Picklist,
	})
	if err != nil {
		return ListClientsOutput{}, err
	}
	return ListClientsOutput{Clients: clients, Total: total}, nil
}

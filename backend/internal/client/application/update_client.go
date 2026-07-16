package application

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/client/domain"
)

type UpdateClientInput struct {
	TenantID            uuid.UUID
	ID                  uuid.UUID
	Name                string
	LegalName           string
	Document            string
	AddressStreet       string
	AddressNumber       string
	AddressComplement   string
	AddressNeighborhood string
	AddressCity         string
	AddressState        string
	AddressZip          string
	Lat                 float64
	Lng                 float64
	Notes               string
	Phone               string
}

type UpdateClientUseCase struct {
	repo domain.ClientRepository
}

func NewUpdateClientUseCase(repo domain.ClientRepository) *UpdateClientUseCase {
	return &UpdateClientUseCase{repo: repo}
}

func (uc *UpdateClientUseCase) Execute(ctx context.Context, in UpdateClientInput) (*domain.Client, error) {
	c, err := uc.repo.GetByID(ctx, in.TenantID, in.ID)
	if err != nil {
		return nil, err
	}
	if c.Status == domain.ClientStatusInactive {
		return nil, &domain.ClientInactiveCadastroLockedError{}
	}

	// Identificação imutável após o cadastro: ignorar name, legal_name e document do pedido.
	name := strings.TrimSpace(c.Name)
	legalName := strings.TrimSpace(c.LegalName)
	document := strings.TrimSpace(c.Document)
	addressStreet := strings.TrimSpace(in.AddressStreet)
	addressNumber := strings.TrimSpace(in.AddressNumber)
	addressComplement := strings.TrimSpace(in.AddressComplement)
	addressNeighborhood := strings.TrimSpace(in.AddressNeighborhood)
	addressCity := strings.TrimSpace(in.AddressCity)
	addressState := strings.ToUpper(strings.TrimSpace(in.AddressState))
	addressZip := strings.TrimSpace(in.AddressZip)

	doc, zip, err := domain.ValidateMandatoryClientFields(
		name,
		legalName,
		document,
		addressStreet,
		addressNumber,
		addressNeighborhood,
		addressCity,
		addressState,
		addressZip,
		in.Lat,
		in.Lng,
	)
	if err != nil {
		return nil, err
	}

	c.Name = name
	c.LegalName = legalName
	c.Document = doc
	c.AddressStreet = addressStreet
	c.AddressNumber = addressNumber
	c.AddressComplement = addressComplement
	c.AddressNeighborhood = addressNeighborhood
	c.AddressCity = addressCity
	c.AddressState = addressState
	c.AddressZip = zip
	c.Lat = in.Lat
	c.Lng = in.Lng
	c.Notes = strings.TrimSpace(in.Notes)

	phoneNorm, err := domain.ParseRequiredBrazilPhone(in.Phone)
	if err != nil {
		return nil, err
	}
	c.Phone = phoneNorm

	if err := uc.repo.Update(ctx, c); err != nil {
		return nil, err
	}
	return c, nil
}

type PatchClientStatusInput struct {
	TenantID uuid.UUID
	ID       uuid.UUID
	Status   domain.ClientStatus
}

type PatchClientStatusUseCase struct {
	clientRepo domain.ClientRepository
}

func NewPatchClientStatusUseCase(clientRepo domain.ClientRepository) *PatchClientStatusUseCase {
	return &PatchClientStatusUseCase{clientRepo: clientRepo}
}

func (uc *PatchClientStatusUseCase) Execute(ctx context.Context, in PatchClientStatusInput) (*domain.Client, error) {
	return uc.clientRepo.UpdateStatus(ctx, in.TenantID, in.ID, in.Status)
}

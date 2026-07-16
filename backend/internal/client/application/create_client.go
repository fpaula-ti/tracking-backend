package application

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/client/domain"
)

type CreateClientInput struct {
	TenantID            uuid.UUID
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

type CreateClientOutput struct {
	Client *domain.Client
}

type CreateClientUseCase struct {
	repo domain.ClientRepository
}

func NewCreateClientUseCase(repo domain.ClientRepository) *CreateClientUseCase {
	return &CreateClientUseCase{repo: repo}
}

func (uc *CreateClientUseCase) Execute(ctx context.Context, in CreateClientInput) (CreateClientOutput, error) {
	slug, err := uc.allocateUniqueSlug(ctx, in.TenantID, strings.TrimSpace(in.Name), strings.TrimSpace(in.Document))
	if err != nil {
		return CreateClientOutput{}, err
	}

	c, err := domain.NewClient(
		in.TenantID,
		strings.TrimSpace(in.Name),
		strings.TrimSpace(in.LegalName),
		strings.TrimSpace(in.Document),
		slug,
		strings.TrimSpace(in.AddressStreet),
		strings.TrimSpace(in.AddressNumber),
		strings.TrimSpace(in.AddressComplement),
		strings.TrimSpace(in.AddressNeighborhood),
		strings.TrimSpace(in.AddressCity),
		strings.ToUpper(strings.TrimSpace(in.AddressState)),
		strings.TrimSpace(in.AddressZip),
		in.Lat,
		in.Lng,
		strings.TrimSpace(in.Notes),
		in.Phone,
	)
	if err != nil {
		return CreateClientOutput{}, err
	}

	if err := uc.repo.Create(ctx, c); err != nil {
		return CreateClientOutput{}, err
	}
	return CreateClientOutput{Client: c}, nil
}

func (uc *CreateClientUseCase) allocateUniqueSlug(ctx context.Context, tenantID uuid.UUID, name, document string) (string, error) {
	max := domain.MaxClientSlugCharsForSuggestedContractCode()
	base := domain.SlugBaseFromClientName(name, max)
	if len(base) < 2 {
		base = domain.SlugBaseFromDocumentCNPJ(document, max)
	}
	normalized, err := domain.ValidateClientSlug(base)
	if err != nil {
		normalized, err = domain.ValidateClientSlug("client")
		if err != nil {
			return "", err
		}
	}
	base = normalized

	candidate := base
	for n := 0; n < 10_000; n++ {
		_, err := uc.repo.GetBySlug(ctx, tenantID, candidate)
		if err != nil {
			var nf *domain.ClientNotFoundError
			if errors.As(err, &nf) {
				return candidate, nil
			}
			return "", err
		}
		suffix := strconv.Itoa(n + 2)
		maxBase := domain.MaxSlugLength - 1 - len(suffix)
		if maxBase < 2 {
			return "", fmt.Errorf("unable to allocate unique client slug")
		}
		trimmed := base
		if len(trimmed) > maxBase {
			trimmed = strings.TrimRight(trimmed[:maxBase], "-")
		}
		if len(trimmed) < 2 {
			trimmed = "c"
		}
		candidate = trimmed + "-" + suffix
		if len(candidate) > domain.MaxSlugLength {
			candidate = strings.TrimRight(candidate[:domain.MaxSlugLength], "-")
		}
	}
	return "", fmt.Errorf("unable to allocate unique client slug after many attempts")
}

package application

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"

	auditdomain "github.com/FlavioVilaca/tracking/internal/audit/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
	"github.com/FlavioVilaca/tracking/internal/tenant/domain"
)

// CreateTenantInput holds the data required to onboard a new tenant.
type CreateTenantInput struct {
	Name                string
	LegalName           string
	Document            string // 14-digit CNPJ, validated here
	Email               string
	Phone               string
	Slug                string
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
	Timezone            string // IANA timezone (Brazil allowlist)
	IbgeMunicipioID     int    // FK ibge_municipios.codigo_ibge
}

// CreateTenantOutput is returned on successful creation.
type CreateTenantOutput struct {
	Tenant *domain.Tenant
	Config *domain.TenantConfig
}

// CreateTenantUseCase onboards a new factory/industry onto the platform.
type CreateTenantUseCase struct {
	repo  domain.TenantRepository
	ibge  domain.IbgeMunicipioRepository
	audit auditdomain.Recorder
}

func NewCreateTenantUseCase(repo domain.TenantRepository, ibge domain.IbgeMunicipioRepository, audit auditdomain.Recorder) *CreateTenantUseCase {
	return &CreateTenantUseCase{repo: repo, ibge: ibge, audit: audit}
}

// Execute validates input, builds domain objects, and persists them atomically (RN-01.6).
func (uc *CreateTenantUseCase) Execute(ctx context.Context, in CreateTenantInput) (CreateTenantOutput, error) {
	doc, zip, err := domain.ValidateMandatoryTenantFactoryFields(
		strings.TrimSpace(in.Name),
		strings.TrimSpace(in.LegalName),
		strings.TrimSpace(in.Document),
		strings.TrimSpace(in.AddressStreet),
		strings.TrimSpace(in.AddressNumber),
		strings.TrimSpace(in.AddressNeighborhood),
		strings.TrimSpace(in.AddressCity),
		strings.ToUpper(strings.TrimSpace(in.AddressState)),
		strings.TrimSpace(in.AddressZip),
		in.Lat, in.Lng,
	)
	if err != nil {
		return CreateTenantOutput{}, err
	}

	slug, err := domain.ValidateTenantSlug(in.Slug)
	if err != nil {
		return CreateTenantOutput{}, err
	}

	if !domain.IsAllowedBrazilTimezone(in.Timezone) {
		return CreateTenantOutput{}, &domain.InvalidTimezoneError{Value: in.Timezone}
	}
	if _, err := time.LoadLocation(in.Timezone); err != nil {
		return CreateTenantOutput{}, &domain.InvalidTimezoneError{Value: in.Timezone}
	}

	ok, err := uc.ibge.Exists(ctx, in.IbgeMunicipioID)
	if err != nil {
		return CreateTenantOutput{}, err
	}
	if !ok {
		return CreateTenantOutput{}, &domain.UnknownIbgeMunicipioError{Codigo: in.IbgeMunicipioID}
	}

	if taken, err := uc.repo.IsSlugTaken(ctx, slug, nil); err != nil {
		return CreateTenantOutput{}, err
	} else if taken {
		return CreateTenantOutput{}, &domain.DuplicateSlugError{Slug: slug}
	}

	tenantID := uuid.New()
	t := &domain.Tenant{
		ID:                  tenantID,
		Name:                strings.TrimSpace(in.Name),
		LegalName:           strings.TrimSpace(in.LegalName),
		Document:            doc,
		Email:               in.Email,
		Phone:               in.Phone,
		Slug:                slug,
		AddressStreet:       strings.TrimSpace(in.AddressStreet),
		AddressNumber:       strings.TrimSpace(in.AddressNumber),
		AddressComplement:   strings.TrimSpace(in.AddressComplement),
		AddressNeighborhood: strings.TrimSpace(in.AddressNeighborhood),
		AddressCity:         strings.TrimSpace(in.AddressCity),
		AddressState:        strings.ToUpper(strings.TrimSpace(in.AddressState)),
		AddressZip:          zip,
		Lat:                 in.Lat,
		Lng:                 in.Lng,
		Notes:               strings.TrimSpace(in.Notes),
		Status:              domain.TenantStatusActive,
		Timezone:            in.Timezone,
		IbgeMunicipioID:     in.IbgeMunicipioID,
	}

	cfg := domain.DefaultTenantConfig(tenantID)

	if taken, err := uc.repo.IsNormalizedNameTaken(ctx, in.Name, nil); err != nil {
		return CreateTenantOutput{}, err
	} else if taken {
		return CreateTenantOutput{}, &domain.DuplicateTenantNameError{Name: strings.TrimSpace(in.Name)}
	}
	if taken, err := uc.repo.IsNormalizedLegalNameTaken(ctx, in.LegalName, nil); err != nil {
		return CreateTenantOutput{}, err
	} else if taken {
		return CreateTenantOutput{}, &domain.DuplicateTenantLegalNameError{LegalName: strings.TrimSpace(in.LegalName)}
	}

	if err := uc.repo.Create(ctx, t, &cfg); err != nil {
		return CreateTenantOutput{}, err
	}

	if uc.audit != nil {
		uid := middleware.UserIDFromContext(ctx)
		role := middleware.UserRoleFromContext(ctx)
		tid := t.ID
		diff, _ := json.Marshal(map[string]any{"name": in.Name, "document": doc, "slug": slug})
		uc.audit.Record(ctx, auditdomain.Event{
			TenantID:      &tid,
			ActorUserID:   uid,
			ActorRole:     role,
			Action:        "create",
			EntityType:    "tenant",
			EntityID:      &tid,
			DiffJSON:      diff,
			CorrelationID: middleware.CorrelationIDFromContext(ctx),
		})
	}

	return CreateTenantOutput{Tenant: t, Config: &cfg}, nil
}

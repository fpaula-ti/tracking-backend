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
	Name            string
	LegalName       string
	Document        string // 14-digit CNPJ, validated here
	Email           string
	Phone           string
	Timezone        string // IANA timezone (Brazil allowlist)
	IbgeMunicipioID int    // FK ibge_municipios.codigo_ibge
}

// CreateTenantOutput is returned on successful creation.
type CreateTenantOutput struct {
	Tenant *domain.Tenant
	Config *domain.TenantConfig
}

// CreateTenantUseCase onboards a new transportation company onto the platform.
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
	// Validate CNPJ format and check-digit (RN-01.2).
	if err := domain.ValidateCNPJ(in.Document); err != nil {
		return CreateTenantOutput{}, err
	}

	// Validate IANA timezone — Brazil allowlist only (RN-01.8 + product).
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

	tenantID := uuid.New()
	t := &domain.Tenant{
		ID:              tenantID,
		Name:            in.Name,
		LegalName:       in.LegalName,
		Document:        in.Document,
		Email:           in.Email,
		Phone:           in.Phone,
		Status:          domain.TenantStatusActive,
		Timezone:        in.Timezone,
		IbgeMunicipioID: in.IbgeMunicipioID,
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

	// Persist atomically — repo wraps both INSERTs in a transaction (RN-01.6).
	if err := uc.repo.Create(ctx, t, &cfg); err != nil {
		return CreateTenantOutput{}, err
	}

	if uc.audit != nil {
		uid := middleware.UserIDFromContext(ctx)
		role := middleware.UserRoleFromContext(ctx)
		tid := t.ID
		diff, _ := json.Marshal(map[string]any{"name": in.Name, "document": in.Document})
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

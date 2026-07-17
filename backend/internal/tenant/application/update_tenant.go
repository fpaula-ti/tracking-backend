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

// UpdateTenantInput holds the fields that may be updated on a tenant.
// Slug is immutable and ignored even if sent.
type UpdateTenantInput struct {
	ID                  uuid.UUID
	Name                string
	LegalName           string
	Email               string
	Phone               string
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
	Timezone            string
	IbgeMunicipioID     int
}

// UpdateTenantUseCase persists changes to tenant editable fields.
type UpdateTenantUseCase struct {
	repo  domain.TenantRepository
	ibge  domain.IbgeMunicipioRepository
	audit auditdomain.Recorder
}

func NewUpdateTenantUseCase(repo domain.TenantRepository, ibge domain.IbgeMunicipioRepository, audit auditdomain.Recorder) *UpdateTenantUseCase {
	return &UpdateTenantUseCase{repo: repo, ibge: ibge, audit: audit}
}

func (uc *UpdateTenantUseCase) Execute(ctx context.Context, in UpdateTenantInput) (*domain.Tenant, error) {
	zip, err := domain.ValidateTenantFactoryAddressUpdate(
		strings.TrimSpace(in.Name),
		strings.TrimSpace(in.LegalName),
		strings.TrimSpace(in.AddressStreet),
		strings.TrimSpace(in.AddressNumber),
		strings.TrimSpace(in.AddressNeighborhood),
		strings.TrimSpace(in.AddressCity),
		strings.ToUpper(strings.TrimSpace(in.AddressState)),
		strings.TrimSpace(in.AddressZip),
		in.Lat, in.Lng,
	)
	if err != nil {
		return nil, err
	}

	if in.Timezone != "" {
		if !domain.IsAllowedBrazilTimezone(in.Timezone) {
			return nil, &domain.InvalidTimezoneError{Value: in.Timezone}
		}
		if _, err := time.LoadLocation(in.Timezone); err != nil {
			return nil, &domain.InvalidTimezoneError{Value: in.Timezone}
		}
	}

	ok, err := uc.ibge.Exists(ctx, in.IbgeMunicipioID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, &domain.UnknownIbgeMunicipioError{Codigo: in.IbgeMunicipioID}
	}

	existing, err := uc.repo.GetByID(ctx, in.ID)
	if err != nil {
		return nil, err
	}

	prevName := existing.Name
	prevLegal := existing.LegalName
	excl := &in.ID
	norm := func(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

	if norm(in.Name) != norm(prevName) {
		if taken, err := uc.repo.IsNormalizedNameTaken(ctx, in.Name, excl); err != nil {
			return nil, err
		} else if taken {
			return nil, &domain.DuplicateTenantNameError{Name: strings.TrimSpace(in.Name)}
		}
	}
	if norm(in.LegalName) != norm(prevLegal) {
		if taken, err := uc.repo.IsNormalizedLegalNameTaken(ctx, in.LegalName, excl); err != nil {
			return nil, err
		} else if taken {
			return nil, &domain.DuplicateTenantLegalNameError{LegalName: strings.TrimSpace(in.LegalName)}
		}
	}

	existing.Name = strings.TrimSpace(in.Name)
	existing.LegalName = strings.TrimSpace(in.LegalName)
	existing.Email = in.Email
	existing.Phone = in.Phone
	existing.AddressStreet = strings.TrimSpace(in.AddressStreet)
	existing.AddressNumber = strings.TrimSpace(in.AddressNumber)
	existing.AddressComplement = strings.TrimSpace(in.AddressComplement)
	existing.AddressNeighborhood = strings.TrimSpace(in.AddressNeighborhood)
	existing.AddressCity = strings.TrimSpace(in.AddressCity)
	existing.AddressState = strings.ToUpper(strings.TrimSpace(in.AddressState))
	existing.AddressZip = zip
	existing.Lat = in.Lat
	existing.Lng = in.Lng
	existing.Notes = strings.TrimSpace(in.Notes)
	if in.Timezone != "" {
		existing.Timezone = in.Timezone
	}
	existing.IbgeMunicipioID = in.IbgeMunicipioID

	if err := uc.repo.Update(ctx, existing); err != nil {
		return nil, err
	}

	if uc.audit != nil {
		uid := middleware.UserIDFromContext(ctx)
		role := middleware.UserRoleFromContext(ctx)
		tid := existing.ID
		diff, _ := json.Marshal(map[string]any{
			"name":       map[string]any{"from": prevName, "to": existing.Name},
			"legal_name": map[string]any{"from": prevLegal, "to": existing.LegalName},
		})
		uc.audit.Record(ctx, auditdomain.Event{
			TenantID:      &tid,
			ActorUserID:   uid,
			ActorRole:     role,
			Action:        "update",
			EntityType:    "tenant",
			EntityID:      &tid,
			DiffJSON:      diff,
			CorrelationID: middleware.CorrelationIDFromContext(ctx),
		})
	}

	return existing, nil
}

// UpdateTenantStatusInput holds the target status transition.
type UpdateTenantStatusInput struct {
	ID     uuid.UUID
	Status domain.TenantStatus
}

// UpdateTenantStatusUseCase transitions a tenant between active and suspended (RN-01.3, RN-01.7).
type UpdateTenantStatusUseCase struct {
	repo  domain.TenantRepository
	audit auditdomain.Recorder
}

func NewUpdateTenantStatusUseCase(repo domain.TenantRepository, audit auditdomain.Recorder) *UpdateTenantStatusUseCase {
	return &UpdateTenantStatusUseCase{repo: repo, audit: audit}
}

func (uc *UpdateTenantStatusUseCase) Execute(ctx context.Context, in UpdateTenantStatusInput) (*domain.Tenant, error) {
	if !in.Status.Valid() {
		return nil, &domain.InvalidTenantStatusError{
			Received: string(in.Status),
			Allowed:  domain.AllowedTenantStatuses(),
		}
	}

	if _, err := uc.repo.GetByID(ctx, in.ID); err != nil {
		return nil, err
	}

	out, err := uc.repo.UpdateStatus(ctx, in.ID, in.Status)
	if err != nil {
		return nil, err
	}
	if uc.audit != nil {
		uid := middleware.UserIDFromContext(ctx)
		role := middleware.UserRoleFromContext(ctx)
		tid := in.ID
		diff, _ := json.Marshal(map[string]any{"status": string(in.Status)})
		uc.audit.Record(ctx, auditdomain.Event{
			TenantID:      &tid,
			ActorUserID:   uid,
			ActorRole:     role,
			Action:        "update",
			EntityType:    "tenant",
			EntityID:      &tid,
			DiffJSON:      diff,
			CorrelationID: middleware.CorrelationIDFromContext(ctx),
		})
	}
	return out, nil
}

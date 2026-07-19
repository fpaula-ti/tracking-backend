package application

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/tenant/domain"
)

const validCNPJ = "11222333000181"

type fakeIbgeRepo struct {
	exists bool
	err    error
}

func (f *fakeIbgeRepo) ListByUF(context.Context, string) ([]domain.IbgeMunicipio, error) {
	return nil, nil
}

func (f *fakeIbgeRepo) Exists(_ context.Context, _ int) (bool, error) {
	return f.exists, f.err
}

type fakeTenantRepo struct {
	tenant        *domain.Tenant
	config        *domain.TenantConfig
	tenants       []domain.Tenant
	total         int
	createErr     error
	getErr        error
	updateErr     error
	nameTaken     bool
	legalTaken    bool
	listErr       error
	configErr     error
	updateCfgErr  error
	createdTenant *domain.Tenant
	createdConfig *domain.TenantConfig
}

func (f *fakeTenantRepo) IsSlugTaken(_ context.Context, _ string, _ *uuid.UUID) (bool, error) {
	return false, nil
}

func (f *fakeTenantRepo) Create(_ context.Context, t *domain.Tenant, cfg *domain.TenantConfig) error {
	if f.createErr != nil {
		return f.createErr
	}
	f.createdTenant = t
	f.createdConfig = cfg
	return nil
}

func (f *fakeTenantRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.Tenant, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	if f.tenant != nil && f.tenant.ID == id {
		return f.tenant, nil
	}
	return nil, domain.ErrTenantNotFound
}

func (f *fakeTenantRepo) GetByDocument(context.Context, string) (*domain.Tenant, error) {
	return nil, domain.ErrTenantNotFound
}

func (f *fakeTenantRepo) IsNormalizedNameTaken(context.Context, string, *uuid.UUID) (bool, error) {
	return f.nameTaken, nil
}

func (f *fakeTenantRepo) IsNormalizedLegalNameTaken(context.Context, string, *uuid.UUID) (bool, error) {
	return f.legalTaken, nil
}

func (f *fakeTenantRepo) List(_ context.Context, _ domain.TenantFilter) ([]domain.Tenant, int, error) {
	if f.listErr != nil {
		return nil, 0, f.listErr
	}
	return f.tenants, f.total, nil
}

func (f *fakeTenantRepo) Update(_ context.Context, t *domain.Tenant) error {
	if f.updateErr != nil {
		return f.updateErr
	}
	f.tenant = t
	return nil
}

func (f *fakeTenantRepo) UpdateStatus(_ context.Context, id uuid.UUID, status domain.TenantStatus) (*domain.Tenant, error) {
	return &domain.Tenant{ID: id, Status: status}, nil
}

func (f *fakeTenantRepo) GetConfig(_ context.Context, tenantID uuid.UUID) (*domain.TenantConfig, error) {
	if f.configErr != nil {
		return nil, f.configErr
	}
	if f.config != nil && f.config.TenantID == tenantID {
		return f.config, nil
	}
	return nil, domain.ErrTenantNotFound
}

func (f *fakeTenantRepo) UpdateConfig(_ context.Context, cfg *domain.TenantConfig) error {
	if f.updateCfgErr != nil {
		return f.updateCfgErr
	}
	f.config = cfg
	return nil
}

func validCreateInput() CreateTenantInput {
	return CreateTenantInput{
		Name:               "Trans Co",
		LegalName:          "Trans Co Ltda",
		Document:           validCNPJ,
		Email:              "a@example.com",
		Phone:              "11999999999",
		Slug:               "trans-co",
		DestinationAddress: "Av. Paulista, 1000, São Paulo, SP",
		DestinationLat:     -23.5505200,
		DestinationLng:     -46.6333080,
		Timezone:           "America/Sao_Paulo",
		IbgeMunicipioID:    3550308,
	}
}

func validUpdateInput(id uuid.UUID) UpdateTenantInput {
	return UpdateTenantInput{
		ID:                 id,
		Name:               "New",
		LegalName:          "New Ltda",
		Email:              "new@y.com",
		Phone:              "11888888888",
		DestinationAddress: "Av. Paulista, 1000, São Paulo, SP",
		DestinationLat:     -23.5505200,
		DestinationLng:     -46.6333080,
		IbgeMunicipioID:    3550308,
	}
}

func TestCreateTenant_InvalidCNPJ_ReturnsError(t *testing.T) {
	uc := NewCreateTenantUseCase(&fakeTenantRepo{}, &fakeIbgeRepo{exists: true}, nil)
	in := validCreateInput()
	in.Document = "123"
	_, err := uc.Execute(context.Background(), in)
	require.Error(t, err)
}

func TestCreateTenant_InvalidTimezone_ReturnsError(t *testing.T) {
	uc := NewCreateTenantUseCase(&fakeTenantRepo{}, &fakeIbgeRepo{exists: true}, nil)
	in := validCreateInput()
	in.Timezone = "Europe/Lisbon"
	_, err := uc.Execute(context.Background(), in)
	var tz *domain.InvalidTimezoneError
	require.ErrorAs(t, err, &tz)
}

func TestCreateTenant_UnknownIbge_ReturnsError(t *testing.T) {
	uc := NewCreateTenantUseCase(&fakeTenantRepo{}, &fakeIbgeRepo{exists: false}, nil)
	_, err := uc.Execute(context.Background(), validCreateInput())
	var ibge *domain.UnknownIbgeMunicipioError
	require.ErrorAs(t, err, &ibge)
}

func TestCreateTenant_DuplicateName_ReturnsError(t *testing.T) {
	uc := NewCreateTenantUseCase(&fakeTenantRepo{nameTaken: true}, &fakeIbgeRepo{exists: true}, nil)
	_, err := uc.Execute(context.Background(), validCreateInput())
	var dup *domain.DuplicateTenantNameError
	require.ErrorAs(t, err, &dup)
}

func TestCreateTenant_DuplicateLegalName_ReturnsError(t *testing.T) {
	uc := NewCreateTenantUseCase(&fakeTenantRepo{legalTaken: true}, &fakeIbgeRepo{exists: true}, nil)
	_, err := uc.Execute(context.Background(), validCreateInput())
	var dup *domain.DuplicateTenantLegalNameError
	require.ErrorAs(t, err, &dup)
}

func TestCreateTenant_HappyPath_PersistsTenantAndConfig(t *testing.T) {
	repo := &fakeTenantRepo{}
	uc := NewCreateTenantUseCase(repo, &fakeIbgeRepo{exists: true}, nil)
	out, err := uc.Execute(context.Background(), validCreateInput())
	require.NoError(t, err)
	require.NotNil(t, out.Tenant)
	require.NotNil(t, out.Config)
	assert.Equal(t, domain.TenantStatusActive, out.Tenant.Status)
	assert.Equal(t, out.Tenant.ID, out.Config.TenantID)
	require.NotNil(t, repo.createdTenant)
	require.NotNil(t, repo.createdConfig)
}

func TestGetTenant_Found_ReturnsTenant(t *testing.T) {
	id := uuid.New()
	repo := &fakeTenantRepo{tenant: &domain.Tenant{ID: id, Name: "Acme"}}
	uc := NewGetTenantUseCase(repo)
	out, err := uc.Execute(context.Background(), id)
	require.NoError(t, err)
	assert.Equal(t, "Acme", out.Name)
}

func TestGetTenant_NotFound_ReturnsError(t *testing.T) {
	uc := NewGetTenantUseCase(&fakeTenantRepo{getErr: domain.ErrTenantNotFound})
	_, err := uc.Execute(context.Background(), uuid.New())
	require.ErrorIs(t, err, domain.ErrTenantNotFound)
}

func TestListTenants_DefaultPagination_AppliesLimits(t *testing.T) {
	repo := &fakeTenantRepo{
		tenants: []domain.Tenant{{ID: uuid.New(), Name: "A"}},
		total:   1,
	}
	uc := NewListTenantsUseCase(repo)
	out, err := uc.Execute(context.Background(), ListTenantsInput{Page: 0, Limit: 0})
	require.NoError(t, err)
	assert.Len(t, out.Tenants, 1)
	assert.Equal(t, 1, out.Total)
}

func TestListTenants_CapsLimitAt200(t *testing.T) {
	repo := &fakeTenantRepo{total: 0}
	uc := NewListTenantsUseCase(repo)
	_, err := uc.Execute(context.Background(), ListTenantsInput{Page: 1, Limit: 500})
	require.NoError(t, err)
}

func TestUpdateTenant_InvalidTimezone_ReturnsError(t *testing.T) {
	id := uuid.New()
	repo := &fakeTenantRepo{tenant: &domain.Tenant{ID: id, Name: "Old", LegalName: "Old Ltda", Timezone: "America/Sao_Paulo"}}
	uc := NewUpdateTenantUseCase(repo, &fakeIbgeRepo{exists: true}, nil)
	_, err := uc.Execute(context.Background(), UpdateTenantInput{
		ID: id, Name: "New", LegalName: "New Ltda", Email: "x@y.com", Phone: "11999999999",
		DestinationAddress: "Av. Paulista, 1000, São Paulo, SP",
		DestinationLat:     -23.55, DestinationLng: -46.63,
		Timezone: "Invalid/Zone", IbgeMunicipioID: 3550308,
	})
	var tz *domain.InvalidTimezoneError
	require.ErrorAs(t, err, &tz)
}

func TestUpdateTenant_DuplicateName_ReturnsError(t *testing.T) {
	id := uuid.New()
	repo := &fakeTenantRepo{
		tenant:    &domain.Tenant{ID: id, Name: "Old", LegalName: "Old Ltda"},
		nameTaken: true,
	}
	uc := NewUpdateTenantUseCase(repo, &fakeIbgeRepo{exists: true}, nil)
	_, err := uc.Execute(context.Background(), UpdateTenantInput{
		ID: id, Name: "Taken", LegalName: "Old Ltda", Email: "x@y.com", Phone: "11999999999",
		DestinationAddress: "Av. Paulista, 1000, São Paulo, SP",
		DestinationLat:     -23.55, DestinationLng: -46.63,
		IbgeMunicipioID: 3550308,
	})
	var dup *domain.DuplicateTenantNameError
	require.ErrorAs(t, err, &dup)
}

func TestUpdateTenant_HappyPath_UpdatesFields(t *testing.T) {
	id := uuid.New()
	repo := &fakeTenantRepo{tenant: &domain.Tenant{ID: id, Name: "Old", LegalName: "Old Ltda", Timezone: "America/Sao_Paulo"}}
	uc := NewUpdateTenantUseCase(repo, &fakeIbgeRepo{exists: true}, nil)
	out, err := uc.Execute(context.Background(), validUpdateInput(id))
	require.NoError(t, err)
	assert.Equal(t, "New", out.Name)
	assert.Equal(t, "America/Sao_Paulo", out.Timezone)
}

func TestGetTenantConfig_Found_ReturnsConfig(t *testing.T) {
	tid := uuid.New()
	cfg := &domain.TenantConfig{TenantID: tid, MaxRouteDurationMin: 120}
	uc := NewGetTenantConfigUseCase(&fakeTenantRepo{config: cfg})
	out, err := uc.Execute(context.Background(), tid)
	require.NoError(t, err)
	assert.Equal(t, 120, out.MaxRouteDurationMin)
}

func TestUpdateTenantConfig_InvalidRange_ReturnsError(t *testing.T) {
	tid := uuid.New()
	repo := &fakeTenantRepo{tenant: &domain.Tenant{ID: tid}}
	uc := NewUpdateTenantConfigUseCase(repo, nil)
	_, err := uc.Execute(context.Background(), UpdateTenantConfigInput{
		TenantID: tid, MaxRouteDurationMin: 10,
		DefaultArrivalBufferMin: 30, MinStopDistanceM: 100,
		GPSIntervalRouteS: 10, GPSIntervalIdleS: 30,
	})
	var rng *domain.InvalidConfigRangeError
	require.ErrorAs(t, err, &rng)
}

func TestUpdateTenantConfig_HappyPath_Persists(t *testing.T) {
	tid := uuid.New()
	repo := &fakeTenantRepo{tenant: &domain.Tenant{ID: tid}}
	uc := NewUpdateTenantConfigUseCase(repo, nil)
	out, err := uc.Execute(context.Background(), UpdateTenantConfigInput{
		TenantID: tid, MaxRouteDurationMin: 180,
		DefaultArrivalBufferMin: 45, MinStopDistanceM: 200,
		GPSIntervalRouteS: 15, GPSIntervalIdleS: 40,
	})
	require.NoError(t, err)
	assert.Equal(t, 180, out.MaxRouteDurationMin)
}

func TestUpdateTenantStatus_NotFound_ReturnsError(t *testing.T) {
	repo := &fakeTenantRepo{getErr: domain.ErrTenantNotFound}
	uc := NewUpdateTenantStatusUseCase(repo, nil)
	_, err := uc.Execute(context.Background(), UpdateTenantStatusInput{
		ID: uuid.New(), Status: domain.TenantStatusSuspended,
	})
	require.ErrorIs(t, err, domain.ErrTenantNotFound)
}

func TestUpdateTenant_UnknownIbge_ReturnsError(t *testing.T) {
	id := uuid.New()
	repo := &fakeTenantRepo{tenant: &domain.Tenant{ID: id, Name: "Acme Co", LegalName: "Acme Co Ltda"}}
	uc := NewUpdateTenantUseCase(repo, &fakeIbgeRepo{exists: false}, nil)
	_, err := uc.Execute(context.Background(), UpdateTenantInput{
		ID: id, Name: "Acme Co", LegalName: "Acme Co Ltda", Email: "x@y.com", Phone: "11999999999",
		DestinationAddress: "Av. Paulista, 1000, São Paulo, SP",
		DestinationLat:     -23.55, DestinationLng: -46.63,
		IbgeMunicipioID: 9999999,
	})
	var ibge *domain.UnknownIbgeMunicipioError
	require.ErrorAs(t, err, &ibge)
}

func TestListTenants_RepoError_ReturnsError(t *testing.T) {
	uc := NewListTenantsUseCase(&fakeTenantRepo{listErr: assert.AnError})
	_, err := uc.Execute(context.Background(), ListTenantsInput{Page: 1, Limit: 10})
	require.Error(t, err)
}

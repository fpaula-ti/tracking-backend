package application_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/client/application"
	"github.com/FlavioVilaca/tracking/internal/client/domain"
)

const (
	testClientCNPJ  = "11222333000181"
	testClientCNPJ2 = "11444777000161"
)

type fakeClientRepo struct {
	byID   map[uuid.UUID]*domain.Client
	bySlug map[string]*domain.Client

	createErr  error
	getByIDErr error
	listErr    error
	updateErr  error

	listClients []domain.Client
	listTotal   int
}

func newFakeClientRepo() *fakeClientRepo {
	return &fakeClientRepo{
		byID:   make(map[uuid.UUID]*domain.Client),
		bySlug: make(map[string]*domain.Client),
	}
}

func (f *fakeClientRepo) seed(c *domain.Client) {
	f.byID[c.ID] = c
	f.bySlug[c.Slug] = c
}

func (f *fakeClientRepo) Create(_ context.Context, c *domain.Client) error {
	if f.createErr != nil {
		return f.createErr
	}
	f.byID[c.ID] = c
	f.bySlug[c.Slug] = c
	return nil
}

func (f *fakeClientRepo) GetByID(_ context.Context, tenantID, id uuid.UUID) (*domain.Client, error) {
	if f.getByIDErr != nil {
		return nil, f.getByIDErr
	}
	c, ok := f.byID[id]
	if !ok || c.TenantID != tenantID {
		return nil, &domain.ClientNotFoundError{}
	}
	return c, nil
}

func (f *fakeClientRepo) GetBySlug(_ context.Context, tenantID uuid.UUID, slug string) (*domain.Client, error) {
	c, ok := f.bySlug[slug]
	if !ok || c.TenantID != tenantID {
		return nil, &domain.ClientNotFoundError{}
	}
	return c, nil
}

func (f *fakeClientRepo) List(_ context.Context, filter domain.ClientFilter) ([]domain.Client, int, error) {
	if f.listErr != nil {
		return nil, 0, f.listErr
	}
	if len(f.listClients) > 0 {
		return f.listClients, f.listTotal, nil
	}
	out := make([]domain.Client, 0, len(f.byID))
	for _, c := range f.byID {
		if c.TenantID != filter.TenantID {
			continue
		}
		if filter.Status != nil && c.Status != *filter.Status {
			continue
		}
		out = append(out, *c)
	}
	return out, len(out), nil
}

func (f *fakeClientRepo) Update(_ context.Context, c *domain.Client) error {
	if f.updateErr != nil {
		return f.updateErr
	}
	f.byID[c.ID] = c
	f.bySlug[c.Slug] = c
	return nil
}

func (f *fakeClientRepo) UpdateStatus(_ context.Context, tenantID, id uuid.UUID, status domain.ClientStatus) (*domain.Client, error) {
	c, err := f.GetByID(context.Background(), tenantID, id)
	if err != nil {
		return nil, err
	}
	c.Status = status
	return c, nil
}

func (f *fakeClientRepo) HasActiveRoutes(_ context.Context, _, _ uuid.UUID) (bool, error) {
	return false, nil
}

func (f *fakeClientRepo) CountPublishedRoutesForClient(_ context.Context, _, _ uuid.UUID) (int, error) {
	return 0, nil
}

func tenantID() uuid.UUID {
	return uuid.MustParse("00000000-0000-0000-0000-000000000001")
}

func validCreateInput(tid uuid.UUID, name, document string) application.CreateClientInput {
	return application.CreateClientInput{
		TenantID:            tid,
		Name:                name,
		LegalName:           name + " LTDA",
		Document:            document,
		AddressStreet:       "Rua Industrial",
		AddressNumber:       "100",
		AddressNeighborhood: "Distrito Industrial",
		AddressCity:         "São Paulo",
		AddressState:        "SP",
		AddressZip:          "01310100",
		Lat:                 -23.5505,
		Lng:                 -46.6333,
		Phone:               "11972346639",
	}
}

func validUpdateInput(tid, id uuid.UUID, phone string) application.UpdateClientInput {
	in := validCreateInput(tid, "Fábrica Alpha", testClientCNPJ)
	return application.UpdateClientInput{
		TenantID:            tid,
		ID:                  id,
		Name:                "Ignored Name",
		LegalName:           "Ignored Legal",
		Document:            "99999999999999",
		AddressStreet:       in.AddressStreet,
		AddressNumber:       in.AddressNumber,
		AddressComplement:   in.AddressComplement,
		AddressNeighborhood: in.AddressNeighborhood,
		AddressCity:         in.AddressCity,
		AddressState:        in.AddressState,
		AddressZip:          in.AddressZip,
		Lat:                 in.Lat,
		Lng:                 in.Lng,
		Phone:               phone,
	}
}

func seedActiveClient(t *testing.T, repo *fakeClientRepo, tid uuid.UUID, slug, document string) *domain.Client {
	t.Helper()
	c, err := domain.NewClient(
		tid,
		"Fábrica "+slug,
		"Fábrica "+slug+" LTDA",
		document,
		"fabrica-"+slug,
		"Rua Industrial", "100", "", "Distrito Industrial",
		"São Paulo", "SP", "01310100",
		-23.5505, -46.6333,
		"", "11972346639",
	)
	require.NoError(t, err)
	repo.seed(c)
	return c
}

func TestGetClientUseCase_ReturnsClient(t *testing.T) {
	repo := newFakeClientRepo()
	tid := tenantID()
	c := seedActiveClient(t, repo, tid, "alpha", testClientCNPJ)

	uc := application.NewGetClientUseCase(repo)
	got, err := uc.Execute(context.Background(), tid, c.ID)
	require.NoError(t, err)
	assert.Equal(t, c.ID, got.ID)
	assert.Equal(t, c.Slug, got.Slug)
}

func TestGetClientUseCase_NotFound(t *testing.T) {
	repo := newFakeClientRepo()
	uc := application.NewGetClientUseCase(repo)
	_, err := uc.Execute(context.Background(), tenantID(), uuid.New())
	require.Error(t, err)
	var nf *domain.ClientNotFoundError
	require.ErrorAs(t, err, &nf)
}

func TestListClientsUseCase_ReturnsPaginatedOutput(t *testing.T) {
	tid := tenantID()
	repo := newFakeClientRepo()
	repo.listClients = []domain.Client{
		{ID: uuid.New(), TenantID: tid, Name: "A", Status: domain.ClientStatusActive},
		{ID: uuid.New(), TenantID: tid, Name: "B", Status: domain.ClientStatusActive},
	}
	repo.listTotal = 2

	uc := application.NewListClientsUseCase(repo)
	out, err := uc.Execute(context.Background(), application.ListClientsInput{
		TenantID: tid,
		Page:     1,
		Limit:    10,
	})
	require.NoError(t, err)
	assert.Len(t, out.Clients, 2)
	assert.Equal(t, 2, out.Total)
}

func TestListClientsUseCase_RepoError(t *testing.T) {
	repo := newFakeClientRepo()
	repo.listErr = errors.New("db down")
	uc := application.NewListClientsUseCase(repo)
	_, err := uc.Execute(context.Background(), application.ListClientsInput{TenantID: tenantID()})
	require.Error(t, err)
}

func TestCreateClientUseCase_AllocatesSlugFromName(t *testing.T) {
	repo := newFakeClientRepo()
	uc := application.NewCreateClientUseCase(repo)
	out, err := uc.Execute(context.Background(), validCreateInput(tenantID(), "Fábrica Alpha", testClientCNPJ))
	require.NoError(t, err)
	assert.Equal(t, "fabrica-alpha", out.Client.Slug)
	assert.Equal(t, domain.ClientStatusActive, out.Client.Status)
}

func TestCreateClientUseCase_SlugCollision_AppendsSuffix(t *testing.T) {
	repo := newFakeClientRepo()
	tid := tenantID()
	seedActiveClient(t, repo, tid, "alpha", testClientCNPJ)

	uc := application.NewCreateClientUseCase(repo)
	out, err := uc.Execute(context.Background(), validCreateInput(tid, "Fábrica Alpha", testClientCNPJ2))
	require.NoError(t, err)
	assert.Equal(t, "fabrica-alpha-2", out.Client.Slug)
}

func TestCreateClientUseCase_NameWithoutSlugBase_UsesDocumentForSlug(t *testing.T) {
	repo := newFakeClientRepo()
	uc := application.NewCreateClientUseCase(repo)
	in := validCreateInput(tenantID(), "A!", testClientCNPJ)
	out, err := uc.Execute(context.Background(), in)
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(out.Client.Slug, "c"), "slug %q", out.Client.Slug)
}

func TestCreateClientUseCase_CreateRepoError(t *testing.T) {
	repo := newFakeClientRepo()
	repo.createErr = fmt.Errorf("insert failed")
	uc := application.NewCreateClientUseCase(repo)
	_, err := uc.Execute(context.Background(), validCreateInput(tenantID(), "Fábrica Alpha", testClientCNPJ))
	require.Error(t, err)
}

func TestUpdateClientUseCase_InactiveClientLocked(t *testing.T) {
	repo := newFakeClientRepo()
	tid := tenantID()
	c := seedActiveClient(t, repo, tid, "alpha", testClientCNPJ)
	c.Status = domain.ClientStatusInactive
	repo.seed(c)

	uc := application.NewUpdateClientUseCase(repo)
	_, err := uc.Execute(context.Background(), validUpdateInput(tid, c.ID, "11972346639"))
	require.Error(t, err)
	var locked *domain.ClientInactiveCadastroLockedError
	require.ErrorAs(t, err, &locked)
}

func TestUpdateClientUseCase_IgnoresIdentityFieldsAndUpdatesAddress(t *testing.T) {
	repo := newFakeClientRepo()
	tid := tenantID()
	c := seedActiveClient(t, repo, tid, "alpha", testClientCNPJ)
	originalName := c.Name
	originalSlug := c.Slug

	in := validUpdateInput(tid, c.ID, "11972346639")
	in.AddressStreet = "Rua Nova"

	uc := application.NewUpdateClientUseCase(repo)
	updated, err := uc.Execute(context.Background(), in)
	require.NoError(t, err)
	assert.Equal(t, originalName, updated.Name)
	assert.Equal(t, originalSlug, updated.Slug)
	assert.Equal(t, testClientCNPJ, updated.Document)
	assert.Equal(t, "Rua Nova", updated.AddressStreet)
}

func TestUpdateClientUseCase_InvalidPhone(t *testing.T) {
	repo := newFakeClientRepo()
	tid := tenantID()
	c := seedActiveClient(t, repo, tid, "alpha", testClientCNPJ)

	uc := application.NewUpdateClientUseCase(repo)
	_, err := uc.Execute(context.Background(), validUpdateInput(tid, c.ID, "invalid"))
	require.Error(t, err)
}

func TestUpdateClientUseCase_NotFound(t *testing.T) {
	repo := newFakeClientRepo()
	uc := application.NewUpdateClientUseCase(repo)
	_, err := uc.Execute(context.Background(), validUpdateInput(tenantID(), uuid.New(), "11972346639"))
	require.Error(t, err)
	var nf *domain.ClientNotFoundError
	require.ErrorAs(t, err, &nf)
}

func TestPatchClientStatusUseCase_UpdatesStatus(t *testing.T) {
	repo := newFakeClientRepo()
	tid := tenantID()
	c := seedActiveClient(t, repo, tid, "alpha", testClientCNPJ)

	uc := application.NewPatchClientStatusUseCase(repo)
	updated, err := uc.Execute(context.Background(), application.PatchClientStatusInput{
		TenantID: tid,
		ID:       c.ID,
		Status:   domain.ClientStatusInactive,
	})
	require.NoError(t, err)
	assert.Equal(t, domain.ClientStatusInactive, updated.Status)
}

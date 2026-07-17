package application

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/tenant/domain"
)

type fakeTenantRepoForStatus struct {
	getTenant *domain.Tenant
	getErr    error
	updated   *domain.Tenant
	updateErr error
}

func (f *fakeTenantRepoForStatus) IsSlugTaken(context.Context, string, *uuid.UUID) (bool, error) {
	return false, nil
}

func (f *fakeTenantRepoForStatus) Create(context.Context, *domain.Tenant, *domain.TenantConfig) error {
	panic("not implemented")
}

func (f *fakeTenantRepoForStatus) GetByID(_ context.Context, _ uuid.UUID) (*domain.Tenant, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	return f.getTenant, nil
}

func (f *fakeTenantRepoForStatus) GetByDocument(context.Context, string) (*domain.Tenant, error) {
	panic("not implemented")
}

func (f *fakeTenantRepoForStatus) IsNormalizedNameTaken(context.Context, string, *uuid.UUID) (bool, error) {
	return false, nil
}

func (f *fakeTenantRepoForStatus) IsNormalizedLegalNameTaken(context.Context, string, *uuid.UUID) (bool, error) {
	return false, nil
}

func (f *fakeTenantRepoForStatus) List(context.Context, domain.TenantFilter) ([]domain.Tenant, int, error) {
	panic("not implemented")
}

func (f *fakeTenantRepoForStatus) Update(context.Context, *domain.Tenant) error {
	panic("not implemented")
}

func (f *fakeTenantRepoForStatus) UpdateStatus(_ context.Context, id uuid.UUID, status domain.TenantStatus) (*domain.Tenant, error) {
	if f.updateErr != nil {
		return nil, f.updateErr
	}
	if f.updated != nil {
		return f.updated, nil
	}
	return &domain.Tenant{ID: id, Status: status}, nil
}

func (f *fakeTenantRepoForStatus) GetConfig(context.Context, uuid.UUID) (*domain.TenantConfig, error) {
	panic("not implemented")
}

func (f *fakeTenantRepoForStatus) UpdateConfig(context.Context, *domain.TenantConfig) error {
	panic("not implemented")
}

func TestUpdateTenantStatusUseCase_InvalidStatus(t *testing.T) {
	ctx := context.Background()
	uc := NewUpdateTenantStatusUseCase(nil, nil)

	_, err := uc.Execute(ctx, UpdateTenantStatusInput{
		ID:     uuid.New(),
		Status: domain.TenantStatus("bogus"),
	})
	require.Error(t, err)
	var inv *domain.InvalidTenantStatusError
	require.ErrorAs(t, err, &inv)
	assert.Equal(t, "bogus", inv.Received)
	assert.Equal(t, domain.AllowedTenantStatuses(), inv.Allowed)
}

func TestUpdateTenantStatusUseCase_ValidStatuses(t *testing.T) {
	ctx := context.Background()
	id := uuid.New()

	for _, st := range []domain.TenantStatus{domain.TenantStatusActive, domain.TenantStatusSuspended} {
		repo := &fakeTenantRepoForStatus{
			getTenant: &domain.Tenant{ID: id, Status: domain.TenantStatusActive},
			updated:   &domain.Tenant{ID: id, Status: st},
		}
		uc := NewUpdateTenantStatusUseCase(repo, nil)
		out, err := uc.Execute(ctx, UpdateTenantStatusInput{ID: id, Status: st})
		require.NoError(t, err, "status=%s", st)
		assert.Equal(t, st, out.Status)
	}
}

func TestUpdateTenantStatusUseCase_NoopSameStatus(t *testing.T) {
	ctx := context.Background()
	id := uuid.New()
	repo := &fakeTenantRepoForStatus{
		getTenant: &domain.Tenant{ID: id, Status: domain.TenantStatusSuspended},
		updated:   &domain.Tenant{ID: id, Status: domain.TenantStatusSuspended},
	}
	uc := NewUpdateTenantStatusUseCase(repo, nil)
	out, err := uc.Execute(ctx, UpdateTenantStatusInput{ID: id, Status: domain.TenantStatusSuspended})
	require.NoError(t, err)
	assert.Equal(t, domain.TenantStatusSuspended, out.Status)
}

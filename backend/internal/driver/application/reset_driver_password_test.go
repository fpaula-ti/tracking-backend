package application_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/driver/application"
	"github.com/FlavioVilaca/tracking/internal/driver/domain"
	identityapp "github.com/FlavioVilaca/tracking/internal/identity/application"
	identitydomain "github.com/FlavioVilaca/tracking/internal/identity/domain"
)

func TestResetDriverPasswordUseCase_NotFound(t *testing.T) {
	repo := &stubRepo{getErr: &domain.DriverNotFoundError{}}
	reset := identityapp.NewAdminDriverResetPasswordUseCase(&stubCredRepo{}, &stubRefreshRepo{})
	uc := application.NewResetDriverPasswordUseCase(repo, reset)
	_, err := uc.Execute(context.Background(), uuid.New(), uuid.New())
	require.Error(t, err)
}

func TestResetDriverPasswordUseCase_Success(t *testing.T) {
	tid := uuid.New()
	did := uuid.New()
	d := sampleDriver(tid, did)
	repo := &stubRepo{getDriver: d}
	credRepo := &stubCredRepo{
		cred: &identitydomain.DriverCredentials{
			ID: uuid.New(), UserID: d.UserID, TenantID: tid,
		},
	}
	reset := identityapp.NewAdminDriverResetPasswordUseCase(credRepo, &stubRefreshRepo{})
	uc := application.NewResetDriverPasswordUseCase(repo, reset)

	pw, err := uc.Execute(context.Background(), tid, did)
	require.NoError(t, err)
	assert.Len(t, pw, 12)
}

type stubRefreshRepo struct{}

func (s *stubRefreshRepo) Create(context.Context, *identitydomain.RefreshToken) error { return nil }
func (s *stubRefreshRepo) GetByHash(context.Context, string) (*identitydomain.RefreshToken, error) {
	return nil, nil
}
func (s *stubRefreshRepo) RevokeAllForUser(context.Context, uuid.UUID) error { return nil }
func (s *stubRefreshRepo) Revoke(context.Context, uuid.UUID) error           { return nil }

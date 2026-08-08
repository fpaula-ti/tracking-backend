package application_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"github.com/FlavioVilaca/tracking/internal/identity/application"
	"github.com/FlavioVilaca/tracking/internal/identity/domain"
)

type fakeDriverCredRepo struct {
	cred        *domain.DriverCredentials
	getErr      error
	incAttempts int
	lockedUntil *time.Time
	updatedHash string
	tempFlag    bool
}

func (f *fakeDriverCredRepo) Create(context.Context, *domain.DriverCredentials) error { return nil }
func (f *fakeDriverCredRepo) GetByLogin(_ context.Context, _, _ string) (*domain.DriverCredentials, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	return f.cred, nil
}
func (f *fakeDriverCredRepo) GetByUserID(_ context.Context, id uuid.UUID) (*domain.DriverCredentials, error) {
	if f.cred != nil && f.cred.UserID == id {
		return f.cred, nil
	}
	return nil, domain.ErrInvalidCredentials
}
func (f *fakeDriverCredRepo) IncrementFailedAttempts(context.Context, uuid.UUID) (int, error) {
	f.incAttempts++
	return f.incAttempts, nil
}
func (f *fakeDriverCredRepo) SetLocked(_ context.Context, _ uuid.UUID, until *time.Time) error {
	f.lockedUntil = until
	return nil
}
func (f *fakeDriverCredRepo) ResetFailedAttempts(context.Context, uuid.UUID) error { return nil }
func (f *fakeDriverCredRepo) UpdatePassword(_ context.Context, _ uuid.UUID, hash string, temp bool) error {
	f.updatedHash = hash
	f.tempFlag = temp
	return nil
}
func (f *fakeDriverCredRepo) PersonalCodeTaken(context.Context, string, string) (bool, error) {
	return false, nil
}
func (f *fakeDriverCredRepo) UpdatePersonalCode(context.Context, uuid.UUID, string) error { return nil }

func driverCred(t *testing.T, password string) *domain.DriverCredentials {
	t.Helper()
	h, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	require.NoError(t, err)
	tid := tenantID()
	return &domain.DriverCredentials{
		ID:           uuid.New(),
		UserID:       uuid.New(),
		TenantID:     tid,
		PasswordHash: string(h),
	}
}

func TestDriverLogin_HappyPath_ReturnsTokens(t *testing.T) {
	cred := driverCred(t, "secret1")
	credRepo := &fakeDriverCredRepo{cred: cred}
	refreshRepo := &fakeRefreshRepo{}
	userRepo := &fakeOfficeUserRepo{}
	issuer := &fakeIssuer{access: "acc", refresh: "ref", hash: "h1"}

	uc := application.NewDriverLoginUseCase(credRepo, refreshRepo, userRepo, &fakePermRepo{perms: []string{"route.read"}}, &fakeTenantStatus{status: "active"}, issuer, noopTx{})
	out, err := uc.Execute(context.Background(), application.DriverLoginInput{
		TenantCode: "T01", PersonalCode: "ABC123", Password: "secret1",
	})
	require.NoError(t, err)
	assert.Equal(t, "acc", out.AccessToken)
	assert.Equal(t, "ref", out.RefreshToken)
	assert.NotNil(t, refreshRepo.created)
}

func TestDriverLogin_InvalidCredentials_WhenLoginMissing(t *testing.T) {
	uc := application.NewDriverLoginUseCase(
		&fakeDriverCredRepo{getErr: domain.ErrInvalidCredentials},
		&fakeRefreshRepo{}, &fakeOfficeUserRepo{}, &fakePermRepo{}, &fakeTenantStatus{status: "active"}, &fakeIssuer{}, noopTx{},
	)
	_, err := uc.Execute(context.Background(), application.DriverLoginInput{TenantCode: "X", PersonalCode: "Y", Password: "z"})
	require.ErrorIs(t, err, domain.ErrInvalidCredentials)
}

func TestDriverLogin_TenantSuspended_Blocks(t *testing.T) {
	cred := driverCred(t, "secret1")
	uc := application.NewDriverLoginUseCase(
		&fakeDriverCredRepo{cred: cred}, &fakeRefreshRepo{}, &fakeOfficeUserRepo{}, &fakePermRepo{},
		&fakeTenantStatus{status: "suspended"}, &fakeIssuer{}, noopTx{},
	)
	_, err := uc.Execute(context.Background(), application.DriverLoginInput{TenantCode: "T", PersonalCode: "P", Password: "secret1"})
	require.ErrorIs(t, err, domain.ErrTenantSuspended)
}

func TestDriverLogin_TempPassword_ReturnsFlagOnly(t *testing.T) {
	cred := driverCred(t, "temp123")
	cred.TempPassword = true
	uc := application.NewDriverLoginUseCase(
		&fakeDriverCredRepo{cred: cred}, &fakeRefreshRepo{}, &fakeOfficeUserRepo{}, &fakePermRepo{},
		&fakeTenantStatus{status: "active"}, &fakeIssuer{}, noopTx{},
	)
	out, err := uc.Execute(context.Background(), application.DriverLoginInput{TenantCode: "T", PersonalCode: "P", Password: "temp123"})
	require.NoError(t, err)
	assert.True(t, out.TempPasswordRequired)
	assert.Empty(t, out.AccessToken)
}

func TestDriverChangePassword_WeakPassword_ReturnsError(t *testing.T) {
	uc := application.NewDriverChangePasswordUseCase(&fakeDriverCredRepo{}, &fakeRefreshRepo{}, &fakeIssuer{})
	_, err := uc.Execute(context.Background(), application.DriverChangePasswordInput{
		UserID: uuid.New(), OldPassword: "old123", NewPassword: "123",
	})
	require.ErrorIs(t, err, domain.ErrWeakPassword)
}

func TestDriverChangePassword_HappyPath_ReturnsTokens(t *testing.T) {
	cred := driverCred(t, "old123456")
	credRepo := &fakeDriverCredRepo{cred: cred}
	refreshRepo := &fakeRefreshRepo{}
	issuer := &fakeIssuer{access: "new-acc", refresh: "new-ref", hash: "h2"}

	uc := application.NewDriverChangePasswordUseCase(credRepo, refreshRepo, issuer)
	out, err := uc.Execute(context.Background(), application.DriverChangePasswordInput{
		UserID: cred.UserID, OldPassword: "old123456", NewPassword: "new123456",
	})
	require.NoError(t, err)
	assert.Equal(t, "new-acc", out.AccessToken)
	assert.False(t, credRepo.tempFlag)
}

func TestAdminDriverResetPassword_WeakPassword_ReturnsError(t *testing.T) {
	uc := application.NewAdminDriverResetPasswordUseCase(&fakeDriverCredRepo{}, &fakeRefreshRepo{})
	err := uc.Execute(context.Background(), application.AdminDriverResetPasswordInput{
		DriverUserID: uuid.New(), NewPassword: "123",
	})
	require.ErrorIs(t, err, domain.ErrWeakPassword)
}

func TestAdminDriverResetPassword_HappyPath_SetsTempPassword(t *testing.T) {
	cred := driverCred(t, "ignored")
	credRepo := &fakeDriverCredRepo{cred: cred}
	refreshRepo := &fakeRefreshRepo{}
	uc := application.NewAdminDriverResetPasswordUseCase(credRepo, refreshRepo)
	err := uc.Execute(context.Background(), application.AdminDriverResetPasswordInput{
		DriverUserID: cred.UserID, NewPassword: "temp123456",
	})
	require.NoError(t, err)
	assert.True(t, credRepo.tempFlag)
	assert.NotEmpty(t, credRepo.updatedHash)
	assert.Contains(t, refreshRepo.revoked, cred.UserID)
}

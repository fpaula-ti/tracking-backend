package application_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"github.com/FlavioVilaca/tracking/internal/identity/application"
	"github.com/FlavioVilaca/tracking/internal/identity/domain"
)

func TestOfficeChangePassword_HappyPath(t *testing.T) {
	cred := activeCred(t, "OldPass1234")
	credRepo := &fakeOfficeCredRepo{cred: cred}
	refreshRepo := &fakeRefreshRepo{}
	uc := application.NewOfficeChangePasswordUseCase(credRepo, refreshRepo, &fakeIssuer{access: "na", refresh: "nr"})

	out, err := uc.Execute(context.Background(), application.OfficeChangePasswordInput{
		UserID:      cred.UserID,
		OldPassword: "OldPass1234",
		NewPassword: "NewPass9999",
	})
	require.NoError(t, err)
	assert.Equal(t, "na", out.AccessToken)
	assert.Equal(t, "nr", out.RefreshToken)
	assert.Contains(t, credRepo.updatedPasswordTo, "$2") // bcrypt hash
	assert.Len(t, refreshRepo.revoked, 1)
	assert.NotNil(t, refreshRepo.created)
}

func TestOfficeChangePassword_WrongOldPassword(t *testing.T) {
	cred := activeCred(t, "RightPass1")
	uc := application.NewOfficeChangePasswordUseCase(&fakeOfficeCredRepo{cred: cred}, &fakeRefreshRepo{}, &fakeIssuer{})

	_, err := uc.Execute(context.Background(), application.OfficeChangePasswordInput{
		UserID:      cred.UserID,
		OldPassword: "wrong",
		NewPassword: "NewPass9999",
	})
	require.ErrorIs(t, err, domain.ErrOldPasswordWrong)
}

func TestOfficeChangePassword_WeakNewPassword(t *testing.T) {
	cred := activeCred(t, "RightPass1")
	uc := application.NewOfficeChangePasswordUseCase(&fakeOfficeCredRepo{cred: cred}, &fakeRefreshRepo{}, &fakeIssuer{})

	_, err := uc.Execute(context.Background(), application.OfficeChangePasswordInput{
		UserID:      cred.UserID,
		OldPassword: "RightPass1",
		NewPassword: "short",
	})
	require.ErrorIs(t, err, domain.ErrWeakPassword)
}

func TestOfficeChangePassword_InactiveUser(t *testing.T) {
	cred := activeCred(t, "RightPass1")
	cred.UserStatus = domain.UserStatusInactive
	uc := application.NewOfficeChangePasswordUseCase(&fakeOfficeCredRepo{cred: cred}, &fakeRefreshRepo{}, &fakeIssuer{})

	_, err := uc.Execute(context.Background(), application.OfficeChangePasswordInput{
		UserID:      cred.UserID,
		OldPassword: "RightPass1",
		NewPassword: "NewPass9999",
	})
	require.ErrorIs(t, err, domain.ErrUserInactive)
}

func TestOfficeChangePassword_UpdatePasswordUsesBcrypt(t *testing.T) {
	cred := activeCred(t, "OldPass1234")
	repo := &fakeOfficeCredRepo{cred: cred}
	uc := application.NewOfficeChangePasswordUseCase(repo, &fakeRefreshRepo{}, &fakeIssuer{access: "a", refresh: "r"})

	_, err := uc.Execute(context.Background(), application.OfficeChangePasswordInput{
		UserID:      cred.UserID,
		OldPassword: "OldPass1234",
		NewPassword: "NewPass9999",
	})
	require.NoError(t, err)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(repo.updatedPasswordTo), []byte("NewPass9999")))
}

func TestOfficeChangePassword_RefreshUsesHighestPrecedenceRole(t *testing.T) {
	cred := activeCred(t, "OldPass1234")
	refreshRepo := &fakeRefreshRepo{}
	uc := application.NewOfficeChangePasswordUseCase(
		&fakeOfficeCredRepo{
			cred: cred,
			officeRoles: []domain.OfficeRoleRef{
				{Name: "viewer", Scope: "tenant"},
				{Name: "tenant_admin", Scope: "tenant"},
			},
		},
		refreshRepo,
		&fakeIssuer{access: "a", refresh: "r"},
	)

	_, err := uc.Execute(context.Background(), application.OfficeChangePasswordInput{
		UserID:      cred.UserID,
		OldPassword: "OldPass1234",
		NewPassword: "NewPass9999",
	})
	require.NoError(t, err)
	require.NotNil(t, refreshRepo.created)
	assert.Equal(t, "tenant_admin", refreshRepo.created.Role)
}

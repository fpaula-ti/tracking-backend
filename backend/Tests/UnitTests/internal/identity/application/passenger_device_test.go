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

type fakeActivationRepo struct {
	activation *domain.PassengerActivation
	findErr    error
	activated  bool
}

func (f *fakeActivationRepo) Create(context.Context, *domain.PassengerActivation) error { return nil }
func (f *fakeActivationRepo) GetByUserID(context.Context, uuid.UUID) (*domain.PassengerActivation, error) {
	return nil, domain.ErrActivationCodeUsed
}
func (f *fakeActivationRepo) FindByActivationCode(_ context.Context, _ string) (*domain.PassengerActivation, error) {
	if f.findErr != nil {
		return nil, f.findErr
	}
	return f.activation, nil
}
func (f *fakeActivationRepo) Activate(_ context.Context, _ uuid.UUID) error {
	f.activated = true
	if f.activation != nil {
		now := time.Now()
		f.activation.ActivatedAt = &now
	}
	return nil
}
func (f *fakeActivationRepo) SetActivationCode(context.Context, uuid.UUID, string) error { return nil }

func pendingActivation(t *testing.T, code string) *domain.PassengerActivation {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(code), bcrypt.MinCost)
	require.NoError(t, err)
	h := string(hash)
	tid := tenantID()
	return &domain.PassengerActivation{
		UserID:             uuid.New(),
		TenantID:           tid,
		ActivationCodeHash: &h,
	}
}

func TestPassengerActivate_AlreadyActivated_ReturnsError(t *testing.T) {
	act := pendingActivation(t, "ABC123")
	now := time.Now()
	act.ActivatedAt = &now
	uc := application.NewPassengerActivateUseCase(
		&fakeActivationRepo{activation: act}, &fakeRefreshRepo{}, &fakeOfficeUserRepo{}, &fakePermRepo{},
		&fakeIssuer{}, noopTx{},
	)
	_, err := uc.Execute(context.Background(), application.PassengerActivateInput{ActivationCode: "ABC123"})
	require.ErrorIs(t, err, domain.ErrAlreadyActivated)
}

func TestPassengerActivate_HappyPath_ReturnsTokens(t *testing.T) {
	act := pendingActivation(t, "XYZ789")
	actRepo := &fakeActivationRepo{activation: act}
	refreshRepo := &fakeRefreshRepo{}
	issuer := &fakeIssuer{access: "p-acc", refresh: "p-ref", hash: "ph"}

	uc := application.NewPassengerActivateUseCase(
		actRepo, refreshRepo, &fakeOfficeUserRepo{}, &fakePermRepo{perms: []string{"passenger.read"}},
		issuer, noopTx{},
	)
	out, err := uc.Execute(context.Background(), application.PassengerActivateInput{ActivationCode: "XYZ789"})
	require.NoError(t, err)
	assert.Equal(t, "p-acc", out.AccessToken)
	assert.True(t, actRepo.activated)
	assert.NotNil(t, refreshRepo.created)
}

type fakeDeviceRepo struct {
	driverToken    *domain.DeviceToken
	passengerToken *domain.DeviceToken
	err            error
}

func (f *fakeDeviceRepo) UpsertDriverToken(_ context.Context, dt *domain.DeviceToken) error {
	if f.err != nil {
		return f.err
	}
	f.driverToken = dt
	return nil
}
func (f *fakeDeviceRepo) UpsertPassengerToken(_ context.Context, dt *domain.DeviceToken) error {
	if f.err != nil {
		return f.err
	}
	f.passengerToken = dt
	return nil
}
func (f *fakeDeviceRepo) ListDriverFCMTokensByUser(context.Context, uuid.UUID, uuid.UUID) ([]string, error) {
	return nil, nil
}
func (f *fakeDeviceRepo) ListPassengerFCMTokensByUser(context.Context, uuid.UUID, uuid.UUID) ([]string, error) {
	return nil, nil
}

func TestUpsertDriverDeviceToken_PersistsToken(t *testing.T) {
	repo := &fakeDeviceRepo{}
	uc := application.NewUpsertDriverDeviceTokenUseCase(repo)
	tok := domain.DeviceToken{FCMToken: "fcm-1", Platform: "android"}
	err := uc.Execute(context.Background(), application.UpsertDeviceTokenInput{Token: tok})
	require.NoError(t, err)
	require.NotNil(t, repo.driverToken)
	assert.Equal(t, "fcm-1", repo.driverToken.FCMToken)
}

func TestUpsertPassengerDeviceToken_PersistsToken(t *testing.T) {
	repo := &fakeDeviceRepo{}
	uc := application.NewUpsertPassengerDeviceTokenUseCase(repo)
	tok := domain.DeviceToken{FCMToken: "fcm-p", Platform: "ios"}
	err := uc.Execute(context.Background(), application.UpsertDeviceTokenInput{Token: tok})
	require.NoError(t, err)
	require.NotNil(t, repo.passengerToken)
}

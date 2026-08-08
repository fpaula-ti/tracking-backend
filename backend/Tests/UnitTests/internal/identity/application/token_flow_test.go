package application_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/identity/application"
	"github.com/FlavioVilaca/tracking/internal/identity/domain"
)

type refreshRepoWithToken struct {
	fakeRefreshRepo
	token *domain.RefreshToken
}

func (f *refreshRepoWithToken) GetByHash(_ context.Context, hash string) (*domain.RefreshToken, error) {
	if f.token != nil && f.token.TokenHash == hash {
		return f.token, nil
	}
	return nil, domain.ErrTokenInvalid
}

func (f *refreshRepoWithToken) Revoke(_ context.Context, id uuid.UUID) error {
	if f.token != nil && f.token.ID == id {
		f.token.RevokedAt = ptrTime(time.Now())
	}
	return nil
}

func ptrTime(t time.Time) *time.Time { return &t }

func hashToken(raw string) string {
	h := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(h[:])
}

func TestRefreshToken_InvalidToken_ReturnsError(t *testing.T) {
	uc := application.NewRefreshTokenUseCase(&fakeRefreshRepo{}, &fakeUserRepo{}, &fakePermRepo{}, &fakeIssuer{}, noopTx{})
	_, err := uc.Execute(context.Background(), application.RefreshTokenInput{RawToken: "bad"})
	require.ErrorIs(t, err, domain.ErrTokenInvalid)
}

func TestRefreshToken_HappyPath_RotatesSession(t *testing.T) {
	raw := "refresh-raw-token"
	userID := uuid.New()
	tid := tenantID()
	rt := &domain.RefreshToken{
		ID:        uuid.New(),
		UserID:    userID,
		TokenHash: hashToken(raw),
		Role:      "driver",
		ExpiresAt: time.Now().Add(time.Hour),
	}
	refreshRepo := &refreshRepoWithToken{token: rt}
	userRepo := &fakeUserRepoWithGet{getByID: &domain.User{ID: userID, TenantID: &tid, Status: domain.UserStatusActive}}
	issuer := &fakeIssuer{access: "new-acc", refresh: "new-ref", hash: "h3"}

	uc := application.NewRefreshTokenUseCase(refreshRepo, userRepo, &fakePermRepo{perms: []string{"x"}}, issuer, noopTx{})
	out, err := uc.Execute(context.Background(), application.RefreshTokenInput{RawToken: raw})
	require.NoError(t, err)
	assert.Equal(t, "new-acc", out.AccessToken)
	assert.NotNil(t, refreshRepo.created)
}

func TestRefreshToken_PlatformAdminScope(t *testing.T) {
	raw := "refresh-platform"
	rt := &domain.RefreshToken{
		ID:        uuid.New(),
		UserID:    uuid.New(),
		TokenHash: hashToken(raw),
		Role:      "platform_admin",
		ExpiresAt: time.Now().Add(time.Hour),
	}
	refreshRepo := &refreshRepoWithToken{token: rt}
	userRepo := &fakeUserRepoWithGet{getByID: &domain.User{ID: rt.UserID, Status: domain.UserStatusActive}}
	issuer := &fakeIssuer{access: "plat-acc", refresh: "plat-ref", hash: "h4"}

	uc := application.NewRefreshTokenUseCase(refreshRepo, userRepo, &fakePermRepo{}, issuer, noopTx{})
	out, err := uc.Execute(context.Background(), application.RefreshTokenInput{RawToken: raw})
	require.NoError(t, err)
	assert.Equal(t, "plat-acc", out.AccessToken)
	require.NotNil(t, issuer.last)
	assert.Equal(t, "platform", issuer.last.Scope)
}

func TestLogout_WithToken_RevokesSession(t *testing.T) {
	raw := "logout-token"
	rtID := uuid.New()
	rt := &domain.RefreshToken{ID: rtID, TokenHash: hashToken(raw), ExpiresAt: time.Now().Add(time.Hour)}
	repo := &refreshRepoWithToken{token: rt}
	uc := application.NewLogoutUseCase(repo)
	err := uc.Execute(context.Background(), uuid.New(), raw)
	require.NoError(t, err)
	require.NotNil(t, rt.RevokedAt)
}

func TestLogout_UnknownToken_IsIdempotent(t *testing.T) {
	uc := application.NewLogoutUseCase(&fakeRefreshRepo{})
	err := uc.Execute(context.Background(), uuid.New(), "missing")
	require.NoError(t, err)
}

func TestLogout_EmptyToken_RevokesAllForUser(t *testing.T) {
	repo := &fakeRefreshRepo{}
	uid := uuid.New()
	uc := application.NewLogoutUseCase(repo)
	err := uc.Execute(context.Background(), uid, "")
	require.NoError(t, err)
	assert.Contains(t, repo.revoked, uid)
}

type fakeUserRepoWithGet struct {
	fakeUserRepo
	getByID *domain.User
	getErr  error
}

func (f *fakeUserRepoWithGet) GetByID(_ context.Context, id uuid.UUID) (*domain.User, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	if f.getByID != nil && f.getByID.ID == id {
		return f.getByID, nil
	}
	return nil, domain.ErrUserNotFound
}

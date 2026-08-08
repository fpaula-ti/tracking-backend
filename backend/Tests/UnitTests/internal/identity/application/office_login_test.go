package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"github.com/FlavioVilaca/tracking/internal/identity/application"
	"github.com/FlavioVilaca/tracking/internal/identity/domain"
)

// ─────────────────────────────────────────────
// Fakes
// ─────────────────────────────────────────────

type fakeOfficeCredRepo struct {
	cred              *domain.OfficeUserCredentials
	getErr            error
	officeRoles       []domain.OfficeRoleRef
	listErr           error
	incAttempts       int
	lockedUntilAt     *time.Time
	resetCalled       bool
	updatedPasswordTo string
}

func (f *fakeOfficeCredRepo) Create(ctx context.Context, oc *domain.OfficeUserCredentials) error {
	f.cred = oc
	return nil
}
func (f *fakeOfficeCredRepo) GetByEmail(ctx context.Context, email string) (*domain.OfficeUserCredentials, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	return f.cred, nil
}
func (f *fakeOfficeCredRepo) GetByUserID(ctx context.Context, id uuid.UUID) (*domain.OfficeUserCredentials, error) {
	return f.cred, nil
}
func (f *fakeOfficeCredRepo) ListOfficeRolesByUserID(ctx context.Context, userID uuid.UUID) ([]domain.OfficeRoleRef, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	if f.officeRoles != nil {
		return f.officeRoles, nil
	}
	if f.cred != nil && f.cred.Role != "" {
		return []domain.OfficeRoleRef{{Name: f.cred.Role, Scope: f.cred.Scope}}, nil
	}
	return nil, nil
}
func (f *fakeOfficeCredRepo) IncrementFailedAttempts(ctx context.Context, id uuid.UUID) (int, error) {
	f.incAttempts++
	return f.incAttempts, nil
}
func (f *fakeOfficeCredRepo) SetLocked(ctx context.Context, id uuid.UUID, until *time.Time) error {
	f.lockedUntilAt = until
	return nil
}
func (f *fakeOfficeCredRepo) ResetFailedAttempts(ctx context.Context, id uuid.UUID) error {
	f.resetCalled = true
	return nil
}
func (f *fakeOfficeCredRepo) UpdatePassword(ctx context.Context, id uuid.UUID, hash string, temp bool) error {
	f.updatedPasswordTo = hash
	return nil
}

type fakeRefreshRepo struct {
	created *domain.RefreshToken
	revoked []uuid.UUID
}

func (f *fakeRefreshRepo) Create(ctx context.Context, t *domain.RefreshToken) error {
	f.created = t
	return nil
}
func (f *fakeRefreshRepo) GetByHash(ctx context.Context, hash string) (*domain.RefreshToken, error) {
	return nil, domain.ErrTokenInvalid
}
func (f *fakeRefreshRepo) RevokeAllForUser(ctx context.Context, userID uuid.UUID) error {
	f.revoked = append(f.revoked, userID)
	return nil
}
func (f *fakeRefreshRepo) Revoke(ctx context.Context, id uuid.UUID) error { return nil }

type fakeOfficeUserRepo struct {
	updatedLogin uuid.UUID
	fakeUserRepo
}

func (f *fakeOfficeUserRepo) UpdateLastLogin(ctx context.Context, id uuid.UUID) error {
	f.updatedLogin = id
	return nil
}

type fakeTenantStatus struct {
	status    string
	forTenant uuid.UUID
	err       error
}

func (f *fakeTenantStatus) GetTenantStatus(ctx context.Context, tid uuid.UUID) (string, error) {
	f.forTenant = tid
	return f.status, f.err
}

type fakePermRepo struct {
	perms []string
	err   error
}

func (f *fakePermRepo) GetPermissionsForRole(context.Context, string) ([]string, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.perms, nil
}

type fakeIssuer struct {
	access  string
	refresh string
	hash    string
	last    *domain.JWTClaims
}

func (f *fakeIssuer) IssueAccessToken(claims domain.JWTClaims) (string, error) {
	f.last = &claims
	return f.access, nil
}
func (f *fakeIssuer) IssueRefreshToken(userID uuid.UUID, role string, ttl time.Duration) (string, string, time.Time, error) {
	return f.refresh, f.hash, time.Now().Add(ttl), nil
}
func (f *fakeIssuer) ValidateToken(raw string) (*domain.JWTClaims, error) {
	return nil, domain.ErrTokenInvalid
}

// ─────────────────────────────────────────────
// Helpers
// ─────────────────────────────────────────────

func hash(t *testing.T, p string) string {
	t.Helper()
	h, err := bcrypt.GenerateFromPassword([]byte(p), bcrypt.MinCost)
	require.NoError(t, err)
	return string(h)
}

func tenantID() uuid.UUID {
	return uuid.MustParse("00000000-0000-0000-0000-000000000001")
}

func activeCred(t *testing.T, password string) *domain.OfficeUserCredentials {
	tid := tenantID()
	return &domain.OfficeUserCredentials{
		ID:           uuid.New(),
		UserID:       uuid.New(),
		TenantID:     &tid,
		Role:         "operations",
		Scope:        "tenant",
		UserStatus:   domain.UserStatusActive,
		PasswordHash: hash(t, password),
	}
}

// ─────────────────────────────────────────────
// Tests
// ─────────────────────────────────────────────

func TestOfficeLogin_HappyPath(t *testing.T) {
	cred := activeCred(t, "StrongPass1")
	credRepo := &fakeOfficeCredRepo{cred: cred}
	refreshRepo := &fakeRefreshRepo{}
	userRepo := &fakeOfficeUserRepo{}
	permRepo := &fakePermRepo{perms: []string{"user.read"}}
	tenantStatus := &fakeTenantStatus{status: "active"}
	issuer := &fakeIssuer{access: "acc", refresh: "ref", hash: "h"}

	uc := application.NewOfficeLoginUseCase(credRepo, refreshRepo, userRepo, permRepo, tenantStatus, issuer, noopTx{})
	out, err := uc.Execute(context.Background(), application.OfficeLoginInput{
		Email:    "x@acme.com",
		Password: "StrongPass1",
	})
	require.NoError(t, err)
	assert.Equal(t, "acc", out.AccessToken)
	assert.Equal(t, "ref", out.RefreshToken)
	assert.Equal(t, "operations", out.Role)
	assert.Equal(t, "tenant", out.Scope)
	assert.False(t, out.TempPasswordRequired)
	assert.True(t, credRepo.resetCalled)
	assert.NotNil(t, refreshRepo.created)
	require.NotNil(t, issuer.last)
	assert.Equal(t, []string{"user.read"}, issuer.last.Permissions)
}

func TestOfficeLogin_InvalidCredentialsWhenNoEmail(t *testing.T) {
	uc := application.NewOfficeLoginUseCase(&fakeOfficeCredRepo{getErr: domain.ErrOfficeCredentialsNotFound}, &fakeRefreshRepo{}, &fakeOfficeUserRepo{}, &fakePermRepo{}, &fakeTenantStatus{status: "active"}, &fakeIssuer{}, noopTx{})
	_, err := uc.Execute(context.Background(), application.OfficeLoginInput{Email: "missing@x.com", Password: "p"})
	require.ErrorIs(t, err, domain.ErrInvalidCredentials)
}

func TestOfficeLogin_InvalidPasswordIncrementsAttempts(t *testing.T) {
	cred := activeCred(t, "correct")
	credRepo := &fakeOfficeCredRepo{cred: cred}
	uc := application.NewOfficeLoginUseCase(credRepo, &fakeRefreshRepo{}, &fakeOfficeUserRepo{}, &fakePermRepo{}, &fakeTenantStatus{status: "active"}, &fakeIssuer{}, noopTx{})

	_, err := uc.Execute(context.Background(), application.OfficeLoginInput{Email: "x@acme.com", Password: "wrong"})
	require.ErrorIs(t, err, domain.ErrInvalidCredentials)
	assert.Equal(t, 1, credRepo.incAttempts)
}

func TestOfficeLogin_LockAfterFiveFailures(t *testing.T) {
	cred := activeCred(t, "correct")
	credRepo := &fakeOfficeCredRepo{cred: cred, incAttempts: 4}
	uc := application.NewOfficeLoginUseCase(credRepo, &fakeRefreshRepo{}, &fakeOfficeUserRepo{}, &fakePermRepo{}, &fakeTenantStatus{status: "active"}, &fakeIssuer{}, noopTx{})

	_, err := uc.Execute(context.Background(), application.OfficeLoginInput{Email: "x@acme.com", Password: "wrong"})
	require.ErrorIs(t, err, domain.ErrInvalidCredentials)
	require.NotNil(t, credRepo.lockedUntilAt)
	assert.True(t, credRepo.lockedUntilAt.After(time.Now()))
}

func TestOfficeLogin_TenantSuspendedBlocks(t *testing.T) {
	cred := activeCred(t, "correct")
	tenantStatus := &fakeTenantStatus{status: "suspended"}
	uc := application.NewOfficeLoginUseCase(&fakeOfficeCredRepo{cred: cred}, &fakeRefreshRepo{}, &fakeOfficeUserRepo{}, &fakePermRepo{}, tenantStatus, &fakeIssuer{}, noopTx{})

	_, err := uc.Execute(context.Background(), application.OfficeLoginInput{Email: "x@acme.com", Password: "correct"})
	require.ErrorIs(t, err, domain.ErrTenantSuspended)
}

func TestOfficeLogin_TempPasswordIssuesTokensWithFlag(t *testing.T) {
	cred := activeCred(t, "temp123456")
	cred.TempPassword = true
	credRepo := &fakeOfficeCredRepo{cred: cred}
	uc := application.NewOfficeLoginUseCase(credRepo, &fakeRefreshRepo{}, &fakeOfficeUserRepo{}, &fakePermRepo{}, &fakeTenantStatus{status: "active"}, &fakeIssuer{access: "tok", refresh: "rt"}, noopTx{})

	out, err := uc.Execute(context.Background(), application.OfficeLoginInput{Email: "x@acme.com", Password: "temp123456"})
	require.NoError(t, err)
	assert.True(t, out.TempPasswordRequired)
	assert.Equal(t, "tok", out.AccessToken)
	assert.Equal(t, "rt", out.RefreshToken)
}

func TestOfficeLogin_InactiveUserBlocked(t *testing.T) {
	cred := activeCred(t, "correct")
	cred.UserStatus = domain.UserStatusInactive
	uc := application.NewOfficeLoginUseCase(&fakeOfficeCredRepo{cred: cred}, &fakeRefreshRepo{}, &fakeOfficeUserRepo{}, &fakePermRepo{}, &fakeTenantStatus{status: "active"}, &fakeIssuer{}, noopTx{})

	_, err := uc.Execute(context.Background(), application.OfficeLoginInput{Email: "x@acme.com", Password: "correct"})
	require.True(t, errors.Is(err, domain.ErrUserInactive))
}

func TestOfficeLogin_LockedAccountRejected(t *testing.T) {
	cred := activeCred(t, "correct")
	future := time.Now().Add(10 * time.Minute)
	cred.LockedUntil = &future
	uc := application.NewOfficeLoginUseCase(&fakeOfficeCredRepo{cred: cred}, &fakeRefreshRepo{}, &fakeOfficeUserRepo{}, &fakePermRepo{}, &fakeTenantStatus{status: "active"}, &fakeIssuer{}, noopTx{})

	_, err := uc.Execute(context.Background(), application.OfficeLoginInput{Email: "x@acme.com", Password: "correct"})
	require.ErrorIs(t, err, domain.ErrAccountLocked)
}

func TestOfficeLogin_PicksHighestPrecedenceAmongSeveralRoles(t *testing.T) {
	cred := activeCred(t, "StrongPass1")
	credRepo := &fakeOfficeCredRepo{
		cred: cred,
		officeRoles: []domain.OfficeRoleRef{
			{Name: "viewer", Scope: "tenant"},
			{Name: "tenant_admin", Scope: "tenant"},
			{Name: "operations", Scope: "tenant"},
		},
	}
	uc := application.NewOfficeLoginUseCase(credRepo, &fakeRefreshRepo{}, &fakeOfficeUserRepo{}, &fakePermRepo{}, &fakeTenantStatus{status: "active"}, &fakeIssuer{}, noopTx{})
	out, err := uc.Execute(context.Background(), application.OfficeLoginInput{
		Email:    "x@acme.com",
		Password: "StrongPass1",
	})
	require.NoError(t, err)
	assert.Equal(t, "tenant_admin", out.Role)
	assert.Equal(t, "tenant", out.Scope)
}

func TestOfficeLogin_PlatformRoleBeatsTenantRole(t *testing.T) {
	cred := activeCred(t, "StrongPass1")
	credRepo := &fakeOfficeCredRepo{
		cred: cred,
		officeRoles: []domain.OfficeRoleRef{
			{Name: "tenant_admin", Scope: "tenant"},
			{Name: "platform_analyst", Scope: "platform"},
		},
	}
	uc := application.NewOfficeLoginUseCase(credRepo, &fakeRefreshRepo{}, &fakeOfficeUserRepo{}, &fakePermRepo{}, &fakeTenantStatus{status: "active"}, &fakeIssuer{}, noopTx{})
	out, err := uc.Execute(context.Background(), application.OfficeLoginInput{
		Email:    "x@acme.com",
		Password: "StrongPass1",
	})
	require.NoError(t, err)
	assert.Equal(t, "platform_analyst", out.Role)
	assert.Equal(t, "platform", out.Scope)
}

func TestOfficeLogin_InvalidCredentialsWhenNoAssignableOfficeRole(t *testing.T) {
	cred := activeCred(t, "correct")
	cred.Role = ""
	credRepo := &fakeOfficeCredRepo{cred: cred, officeRoles: []domain.OfficeRoleRef{}}
	uc := application.NewOfficeLoginUseCase(credRepo, &fakeRefreshRepo{}, &fakeOfficeUserRepo{}, &fakePermRepo{}, &fakeTenantStatus{status: "active"}, &fakeIssuer{}, noopTx{})

	_, err := uc.Execute(context.Background(), application.OfficeLoginInput{Email: "x@acme.com", Password: "correct"})
	require.ErrorIs(t, err, domain.ErrInvalidCredentials)
}

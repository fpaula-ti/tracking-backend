package application_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/identity/application"
	"github.com/FlavioVilaca/tracking/internal/identity/domain"
)

type noopTx struct{}

func (noopTx) WithTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

type fakeUserRepo struct {
	countN     int
	countErr   error
	roleID     uuid.UUID
	roleScope  string
	getRoleErr error
	createErr  error
	assignErr  error
}

func (f *fakeUserRepo) Create(ctx context.Context, u *domain.User) error { return f.createErr }

func (f *fakeUserRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	return nil, domain.ErrUserNotFound
}

func (f *fakeUserRepo) GetByEmail(ctx context.Context, email string) (*domain.User, error) {
	return nil, domain.ErrUserNotFound
}
func (f *fakeUserRepo) CountUsersWithEmailInTenant(ctx context.Context, tenantID uuid.UUID, email string) (int, error) {
	return f.countN, f.countErr
}

func (f *fakeUserRepo) UpdateStatus(ctx context.Context, id uuid.UUID, status domain.UserStatus) error {
	return nil
}

func (f *fakeUserRepo) UpdateLastLogin(ctx context.Context, id uuid.UUID) error { return nil }

func (f *fakeUserRepo) AssignRole(ctx context.Context, userID, roleID uuid.UUID, tenantID *uuid.UUID) error {
	return f.assignErr
}

func (f *fakeUserRepo) GetRoleByName(ctx context.Context, name string) (uuid.UUID, string, error) {
	if f.getRoleErr != nil {
		return uuid.Nil, "", f.getRoleErr
	}
	rid := f.roleID
	if rid == uuid.Nil {
		rid = uuid.MustParse("11111111-1111-1111-1111-111111111111")
	}
	return rid, f.roleScope, nil
}

func (f *fakeUserRepo) ListOfficeUsersWithRoles(ctx context.Context, tenantID uuid.UUID, roleFilter, statusFilter *string, limit, offset int) ([]domain.OfficeUserWithRoles, int, error) {
	return nil, 0, nil
}

func (f *fakeUserRepo) GetOfficeUserWithRoles(ctx context.Context, tenantID, userID uuid.UUID) (*domain.OfficeUserWithRoles, error) {
	return nil, domain.ErrUserNotFound
}

func (f *fakeUserRepo) UpdateUserEmailPhone(ctx context.Context, tenantID, userID uuid.UUID, email, phone, sector *string) error {
	return nil
}

func (f *fakeUserRepo) CountOtherUsersWithEmailInTenant(ctx context.Context, tenantID, excludeUserID uuid.UUID, email string) (int, error) {
	return 0, nil
}

func (f *fakeUserRepo) ListOfficeRoleCatalog(ctx context.Context, scope string) ([]domain.RoleCatalogEntry, error) {
	return nil, nil
}

func (f *fakeUserRepo) RemoveUserRoleByRoleName(ctx context.Context, tenantID, userID uuid.UUID, roleName string) error {
	return nil
}

func (f *fakeUserRepo) ListOfficeRoleNamesForUser(ctx context.Context, tenantID, userID uuid.UUID) ([]string, error) {
	return nil, nil
}

func (f *fakeUserRepo) CountActiveTenantAdmins(ctx context.Context, tenantID uuid.UUID) (int, error) {
	return 0, nil
}

func (f *fakeUserRepo) UserHasRoleName(ctx context.Context, tenantID, userID uuid.UUID, roleName string) (bool, error) {
	return false, nil
}

func tid() uuid.UUID {
	return uuid.MustParse("00000000-0000-0000-0000-000000000001")
}

func TestCreateUser_TenantAdminCannotCreateTenantAdmin(t *testing.T) {
	uc := application.NewCreateUserUseCase(&fakeUserRepo{
		roleScope: "tenant",
	}, nil, noopTx{})
	_, err := uc.Execute(context.Background(), application.CreateUserInput{
		CallerRole:     "tenant_admin",
		TargetTenantID: tid(),
		Name:           "X",
		Email:          "x@test.com",
		RoleName:       "tenant_admin",
	})
	require.Error(t, err)
	var fre *domain.ForbiddenRoleAssignmentError
	require.ErrorAs(t, err, &fre)
}

func TestCreateUser_PlatformAdminCreatesTenantAdmin(t *testing.T) {
	uc := application.NewCreateUserUseCase(&fakeUserRepo{
		countN:    0,
		roleScope: "tenant",
	}, nil, noopTx{})
	out, err := uc.Execute(context.Background(), application.CreateUserInput{
		CallerRole:     "platform_admin",
		TargetTenantID: tid(),
		Name:           "Admin Novo",
		Email:          "newadmin@test.com",
		RoleName:       "tenant_admin",
	})
	require.NoError(t, err)
	require.NotEqual(t, uuid.Nil, out.UserID)
}

func TestCreateUser_TenantAdminCreatesOperations(t *testing.T) {
	uc := application.NewCreateUserUseCase(&fakeUserRepo{
		countN:    0,
		roleScope: "tenant",
	}, nil, noopTx{})
	out, err := uc.Execute(context.Background(), application.CreateUserInput{
		CallerRole:     "tenant_admin",
		TargetTenantID: tid(),
		Name:           "Fin",
		Email:          "fin@test.com",
		RoleName:       "operations",
	})
	require.NoError(t, err)
	require.NotEqual(t, uuid.Nil, out.UserID)
}

func TestCreateUser_DuplicateEmailInTenant(t *testing.T) {
	uc := application.NewCreateUserUseCase(&fakeUserRepo{
		countN:    1,
		roleScope: "tenant",
	}, nil, noopTx{})
	_, err := uc.Execute(context.Background(), application.CreateUserInput{
		CallerRole:     "tenant_admin",
		TargetTenantID: tid(),
		Name:           "Dup",
		Email:          "dup@test.com",
		RoleName:       "viewer",
	})
	require.Error(t, err)
	var ce *domain.ConflictUserError
	require.ErrorAs(t, err, &ce)
}

func TestCreateUser_InvalidTargetRole(t *testing.T) {
	uc := application.NewCreateUserUseCase(&fakeUserRepo{roleScope: "tenant"}, nil, noopTx{})
	_, err := uc.Execute(context.Background(), application.CreateUserInput{
		CallerRole:     "tenant_admin",
		TargetTenantID: tid(),
		Name:           "Bad",
		Email:          "bad@test.com",
		RoleName:       "driver",
	})
	require.Error(t, err)
	var ire *domain.InvalidTargetRoleError
	require.ErrorAs(t, err, &ire)
}

func TestCreateUser_PasswordRequiresCredentialsRepo(t *testing.T) {
	uc := application.NewCreateUserUseCase(&fakeUserRepo{roleScope: "tenant"}, nil, noopTx{})
	pw := "StrongPass1"
	_, err := uc.Execute(context.Background(), application.CreateUserInput{
		CallerRole:     "tenant_admin",
		TargetTenantID: tid(),
		Name:           "NoCreds",
		Email:          "nocreds@test.com",
		RoleName:       "viewer",
		Password:       &pw,
	})
	require.Error(t, err)
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "password", ve.Field)
}

func TestCreateUser_SectorTooLong(t *testing.T) {
	uc := application.NewCreateUserUseCase(&fakeUserRepo{roleScope: "tenant"}, nil, noopTx{})
	sector := strings.Repeat("x", 121)
	_, err := uc.Execute(context.Background(), application.CreateUserInput{
		CallerRole:     "tenant_admin",
		TargetTenantID: tid(),
		Name:           "Long Sector",
		Email:          "sector@test.com",
		RoleName:       "viewer",
		Sector:         &sector,
	})
	require.Error(t, err)
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "sector", ve.Field)
}

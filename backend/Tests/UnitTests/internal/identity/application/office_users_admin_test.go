package application_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	auditdomain "github.com/FlavioVilaca/tracking/internal/audit/domain"
	"github.com/FlavioVilaca/tracking/internal/identity/application"
	"github.com/FlavioVilaca/tracking/internal/identity/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
)

type officeUsersRepo struct {
	fakeUserRepo
	listItems   []domain.OfficeUserWithRoles
	listTotal   int
	listErr     error
	getUser     *domain.OfficeUserWithRoles
	getErr      error
	catalog     []domain.RoleCatalogEntry
	emailCount  int
	hasRole     bool
	adminCount  int
	assignErr   error
	removeErr   error
	updateErr   error
	statusErr   error
}

func (f *officeUsersRepo) ListOfficeUsersWithRoles(context.Context, uuid.UUID, *string, *string, int, int) ([]domain.OfficeUserWithRoles, int, error) {
	if f.listErr != nil {
		return nil, 0, f.listErr
	}
	return f.listItems, f.listTotal, nil
}

func (f *officeUsersRepo) GetOfficeUserWithRoles(_ context.Context, _, _ uuid.UUID) (*domain.OfficeUserWithRoles, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	return f.getUser, nil
}

func (f *officeUsersRepo) ListOfficeRoleCatalog(context.Context, string) ([]domain.RoleCatalogEntry, error) {
	return f.catalog, nil
}

func (f *officeUsersRepo) CountOtherUsersWithEmailInTenant(context.Context, uuid.UUID, uuid.UUID, string) (int, error) {
	return f.emailCount, nil
}

func (f *officeUsersRepo) UserHasRoleName(context.Context, uuid.UUID, uuid.UUID, string) (bool, error) {
	return f.hasRole, nil
}

func (f *officeUsersRepo) CountActiveTenantAdmins(context.Context, uuid.UUID) (int, error) {
	return f.adminCount, nil
}

func (f *officeUsersRepo) AssignRole(context.Context, uuid.UUID, uuid.UUID, *uuid.UUID) error {
	return f.assignErr
}

func (f *officeUsersRepo) RemoveUserRoleByRoleName(context.Context, uuid.UUID, uuid.UUID, string) error {
	return f.removeErr
}

func (f *officeUsersRepo) UpdateStatus(context.Context, uuid.UUID, domain.UserStatus) error {
	return f.statusErr
}

func (f *officeUsersRepo) UpdateUserEmailPhone(context.Context, uuid.UUID, uuid.UUID, *string, *string, *string) error {
	return f.updateErr
}

func TestListOfficeUsers_DefaultPagination(t *testing.T) {
	repo := &officeUsersRepo{listItems: []domain.OfficeUserWithRoles{{User: domain.User{ID: uuid.New()}}}, listTotal: 1}
	uc := application.NewListOfficeUsersUseCase(repo)
	out, err := uc.Execute(context.Background(), application.ListOfficeUsersInput{TenantID: tid(), Page: 0, PageSize: 0})
	require.NoError(t, err)
	assert.Len(t, out.Items, 1)
	assert.Equal(t, 1, out.TotalItems)
}

func TestGetOfficeUser_ReturnsUser(t *testing.T) {
	uid := uuid.New()
	user := &domain.OfficeUserWithRoles{User: domain.User{ID: uid, Name: "Ana"}}
	uc := application.NewGetOfficeUserUseCase(&officeUsersRepo{getUser: user})
	out, err := uc.Execute(context.Background(), tid(), uid)
	require.NoError(t, err)
	assert.Equal(t, "Ana", out.Name)
}

func TestListTenantRoles_ReturnsCatalog(t *testing.T) {
	catalog := []domain.RoleCatalogEntry{{Name: "operations", Scope: "tenant"}}
	uc := application.NewListTenantRolesUseCase(&officeUsersRepo{catalog: catalog})
	out, err := uc.Execute(context.Background(), "tenant")
	require.NoError(t, err)
	assert.Len(t, out, 1)
}

func TestUpdateOfficeUser_EmptyBody_ReturnsValidationError(t *testing.T) {
	uc := application.NewUpdateOfficeUserUseCase(&officeUsersRepo{})
	_, err := uc.Execute(context.Background(), application.UpdateOfficeUserInput{TenantID: tid(), UserID: uuid.New()})
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
}

func TestPatchOfficeUserStatus_InvalidStatus_ReturnsError(t *testing.T) {
	uc := application.NewPatchOfficeUserStatusUseCase(&officeUsersRepo{})
	_, err := uc.Execute(context.Background(), application.PatchOfficeUserStatusInput{
		TenantID: tid(), UserID: uuid.New(), NewStatus: domain.UserStatus("bogus"),
	})
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
}

func TestPatchOfficeUserStatus_LastTenantAdmin_ReturnsError(t *testing.T) {
	repo := &officeUsersRepo{hasRole: true, adminCount: 1}
	uc := application.NewPatchOfficeUserStatusUseCase(repo)
	_, err := uc.Execute(context.Background(), application.PatchOfficeUserStatusInput{
		TenantID: tid(), UserID: uuid.New(), NewStatus: domain.UserStatusInactive,
	})
	require.ErrorIs(t, err, domain.ErrLastTenantAdmin)
}

func TestAssignOfficeUserRole_EmptyName_ReturnsError(t *testing.T) {
	uc := application.NewAssignOfficeUserRoleUseCase(&officeUsersRepo{}, nil)
	err := uc.Execute(context.Background(), application.AssignOfficeUserRoleInput{TenantID: tid(), UserID: uuid.New(), RoleName: "  "})
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
}

func TestAssignOfficeUserRole_DriverRole_Rejected(t *testing.T) {
	repo := &officeUsersRepo{fakeUserRepo: fakeUserRepo{roleID: uuid.New(), roleScope: "tenant"}}
	uc := application.NewAssignOfficeUserRoleUseCase(repo, nil)
	err := uc.Execute(context.Background(), application.AssignOfficeUserRoleInput{
		TenantID: tid(), UserID: uuid.New(), RoleName: "driver",
	})
	var inv *domain.InvalidTargetRoleError
	require.ErrorAs(t, err, &inv)
}

func TestAssignOfficeUserRole_HappyPath(t *testing.T) {
	repo := &officeUsersRepo{fakeUserRepo: fakeUserRepo{roleID: uuid.New(), roleScope: "tenant"}}
	uc := application.NewAssignOfficeUserRoleUseCase(repo, nil)
	err := uc.Execute(context.Background(), application.AssignOfficeUserRoleInput{
		TenantID: tid(), UserID: uuid.New(), RoleName: "operations",
	})
	require.NoError(t, err)
}

func TestRemoveOfficeUserRole_EmptyName_ReturnsValidationError(t *testing.T) {
	uc := application.NewRemoveOfficeUserRoleUseCase(&officeUsersRepo{}, nil)
	err := uc.Execute(context.Background(), application.RemoveOfficeUserRoleInput{
		TenantID: tid(), UserID: uuid.New(), RoleName: " ",
	})
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
}

func TestRemoveOfficeUserRole_HappyPath(t *testing.T) {
	repo := &officeUsersRepo{}
	uc := application.NewRemoveOfficeUserRoleUseCase(repo, nil)
	err := uc.Execute(context.Background(), application.RemoveOfficeUserRoleInput{
		TenantID: tid(), UserID: uuid.New(), RoleName: "operations",
	})
	require.NoError(t, err)
}

func TestUpdateOfficeUser_HappyPath_UpdatesEmail(t *testing.T) {
	uid := uuid.New()
	email := "new@test.com"
	updated := &domain.OfficeUserWithRoles{User: domain.User{ID: uid, Name: "Ana"}}
	repo := &officeUsersRepo{
		getUser:    updated,
		emailCount: 0,
	}
	uc := application.NewUpdateOfficeUserUseCase(repo)
	out, err := uc.Execute(context.Background(), application.UpdateOfficeUserInput{
		TenantID: tid(), UserID: uid, Email: &email,
	})
	require.NoError(t, err)
	assert.Equal(t, uid, out.ID)
}

func TestUpdateOfficeUser_SectorTooLong_ReturnsValidationError(t *testing.T) {
	uc := application.NewUpdateOfficeUserUseCase(&officeUsersRepo{})
	long := strings.Repeat("x", 121)
	_, err := uc.Execute(context.Background(), application.UpdateOfficeUserInput{
		TenantID: tid(), UserID: uuid.New(), Sector: &long,
	})
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
}

func TestUpdateOfficeUser_DuplicateEmail_ReturnsConflict(t *testing.T) {
	repo := &officeUsersRepo{emailCount: 1}
	uc := application.NewUpdateOfficeUserUseCase(repo)
	email := "dup@test.com"
	_, err := uc.Execute(context.Background(), application.UpdateOfficeUserInput{
		TenantID: tid(), UserID: uuid.New(), Email: &email,
	})
	var conflict *domain.ConflictUserError
	require.ErrorAs(t, err, &conflict)
}

type fakeOfficeCredRepoCreate struct {
	fakeOfficeCredRepo
	created bool
}

func (f *fakeOfficeCredRepoCreate) Create(context.Context, *domain.OfficeUserCredentials) error {
	f.created = true
	return nil
}

func TestCreateUser_WithPassword_CreatesCredentials(t *testing.T) {
	credRepo := &fakeOfficeCredRepoCreate{}
	uc := application.NewCreateUserUseCase(&fakeUserRepo{roleScope: "tenant"}, credRepo, noopTx{})
	pw := "StrongPass1"
	out, err := uc.Execute(context.Background(), application.CreateUserInput{
		CallerRole: "tenant_admin", TargetTenantID: tid(),
		Name: "New User", Email: "newpw@test.com", RoleName: "operations", Password: &pw,
	})
	require.NoError(t, err)
	require.NotEqual(t, uuid.Nil, out.UserID)
	assert.True(t, credRepo.created)
}

func TestCreateUser_WeakPassword_ReturnsError(t *testing.T) {
	uc := application.NewCreateUserUseCase(&fakeUserRepo{roleScope: "tenant"}, &fakeOfficeCredRepo{}, noopTx{})
	pw := "short"
	_, err := uc.Execute(context.Background(), application.CreateUserInput{
		CallerRole: "tenant_admin", TargetTenantID: tid(),
		Name: "X", Email: "weak@test.com", RoleName: "operations", Password: &pw,
	})
	require.ErrorIs(t, err, domain.ErrWeakPassword)
}

type recordingAudit struct {
	called bool
}

func (r *recordingAudit) Record(context.Context, auditdomain.Event) {
	r.called = true
}

func TestRemoveOfficeUserRole_LastTenantAdmin_ReturnsError(t *testing.T) {
	repo := &officeUsersRepo{hasRole: true, adminCount: 1}
	uc := application.NewRemoveOfficeUserRoleUseCase(repo, nil)
	err := uc.Execute(context.Background(), application.RemoveOfficeUserRoleInput{
		TenantID: tid(), UserID: uuid.New(), RoleName: "tenant_admin",
	})
	require.ErrorIs(t, err, domain.ErrLastTenantAdmin)
}

func authCtx(tenantID uuid.UUID) context.Context {
	ctx := context.Background()
	ctx = middleware.WithTenantID(ctx, tenantID)
	ctx = middleware.WithUserID(ctx, uuid.New())
	ctx = middleware.WithUserRole(ctx, "tenant_admin")
	ctx = middleware.WithCorrelationID(ctx, "test-corr")
	return ctx
}

func TestRemoveOfficeUserRole_WithAudit_RecordsEvent(t *testing.T) {
	audit := &recordingAudit{}
	repo := &officeUsersRepo{}
	uc := application.NewRemoveOfficeUserRoleUseCase(repo, audit)
	err := uc.Execute(authCtx(tid()), application.RemoveOfficeUserRoleInput{
		TenantID: tid(), UserID: uuid.New(), RoleName: "operations",
	})
	require.NoError(t, err)
	assert.True(t, audit.called)
}

func TestAssignOfficeUserRole_DuplicateRole_ReturnsConflict(t *testing.T) {
	repo := &officeUsersRepo{
		fakeUserRepo: fakeUserRepo{roleID: uuid.New(), roleScope: "tenant"},
		hasRole:      true,
	}
	uc := application.NewAssignOfficeUserRoleUseCase(repo, nil)
	err := uc.Execute(context.Background(), application.AssignOfficeUserRoleInput{
		TenantID: tid(), UserID: uuid.New(), RoleName: "operations",
	})
	var conflict *domain.ConflictUserError
	require.ErrorAs(t, err, &conflict)
	assert.Equal(t, "role_name", conflict.Field)
}

func TestAssignOfficeUserRole_InvalidRole_ReturnsError(t *testing.T) {
	repo := &officeUsersRepo{fakeUserRepo: fakeUserRepo{getRoleErr: domain.ErrUserNotFound}}
	uc := application.NewAssignOfficeUserRoleUseCase(repo, nil)
	err := uc.Execute(context.Background(), application.AssignOfficeUserRoleInput{
		TenantID: tid(), UserID: uuid.New(), RoleName: "unknown_role",
	})
	var inv *domain.InvalidTargetRoleError
	require.ErrorAs(t, err, &inv)
}

func TestAssignOfficeUserRole_WithAudit_RecordsEvent(t *testing.T) {
	audit := &recordingAudit{}
	repo := &officeUsersRepo{fakeUserRepo: fakeUserRepo{roleID: uuid.New(), roleScope: "tenant"}}
	uc := application.NewAssignOfficeUserRoleUseCase(repo, audit)
	err := uc.Execute(authCtx(tid()), application.AssignOfficeUserRoleInput{
		TenantID: tid(), UserID: uuid.New(), RoleName: "operations",
	})
	require.NoError(t, err)
	assert.True(t, audit.called)
}

func TestListOfficeUsers_WithFilters(t *testing.T) {
	role := "operations"
	status := "active"
	repo := &officeUsersRepo{listItems: []domain.OfficeUserWithRoles{{User: domain.User{ID: uuid.New()}}}, listTotal: 1}
	uc := application.NewListOfficeUsersUseCase(repo)
	out, err := uc.Execute(context.Background(), application.ListOfficeUsersInput{
		TenantID: tid(), RoleFilter: &role, StatusFilter: &status, Page: 2, PageSize: 5,
	})
	require.NoError(t, err)
	assert.Len(t, out.Items, 1)
}

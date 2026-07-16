//go:build integration

package infrastructure_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	identitydomain "github.com/FlavioVilaca/tracking/internal/identity/domain"
	identityinfra "github.com/FlavioVilaca/tracking/internal/identity/infrastructure"
)

func setupUserRepoPool(t *testing.T) (*pgxpool.Pool, uuid.UUID, func()) {
	t.Helper()
	pool := requireSharedPool(t)
	ctx := context.Background()

	tenantID := uuid.New()
	doc := strings.ReplaceAll(tenantID.String(), "-", "")[:14]
	_, err := pool.Exec(ctx, `
		INSERT INTO tenants (id, name, legal_name, document, email, phone, status, timezone)
		VALUES ($1, 'Office Tenant', 'Office Tenant LTDA', $2, $3, '11999990001', 'active', 'America/Sao_Paulo')`,
		tenantID, doc, "office-"+tenantID.String()[:8]+"@test.local",
	)
	require.NoError(t, err)

	return pool, tenantID, func() {}
}

func seedOfficeUser(t *testing.T, pool *pgxpool.Pool, tenantID uuid.UUID, email, roleName string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	var userID uuid.UUID
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO users (tenant_id, name, email, status)
		VALUES ($1, 'Office User', $2, 'active') RETURNING id`, tenantID, email).Scan(&userID))

	var roleID uuid.UUID
	require.NoError(t, pool.QueryRow(ctx, `SELECT id FROM roles WHERE name = $1`, roleName).Scan(&roleID))
	_, err := pool.Exec(ctx, `
		INSERT INTO user_roles (user_id, role_id, tenant_id) VALUES ($1, $2, $3)`,
		userID, roleID, tenantID)
	require.NoError(t, err)
	return userID
}

func TestUserRepository_ListOfficeUsersWithRoles(t *testing.T) {
	pool, tenantID, cleanup := setupUserRepoPool(t)
	defer cleanup()

	repo := identityinfra.NewUserRepository(pool)
	ctx := context.Background()
	seedOfficeUser(t, pool, tenantID, "finance@test.com", "finance")

	items, total, err := repo.ListOfficeUsersWithRoles(ctx, tenantID, nil, nil, 20, 0)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, total, 1)
	assert.NotEmpty(t, items)
}

func TestUserRepository_GetOfficeUserWithRolesAndUpdate(t *testing.T) {
	pool, tenantID, cleanup := setupUserRepoPool(t)
	defer cleanup()

	repo := identityinfra.NewUserRepository(pool)
	ctx := context.Background()
	userID := seedOfficeUser(t, pool, tenantID, "upd@test.com", "operations")

	u, err := repo.GetOfficeUserWithRoles(ctx, tenantID, userID)
	require.NoError(t, err)
	assert.Equal(t, userID, u.ID)

	newEmail := "updated@test.com"
	phone := "11977776666"
	sector := "Financeiro"
	require.NoError(t, repo.UpdateUserEmailPhone(ctx, tenantID, userID, &newEmail, &phone, &sector))

	u2, err := repo.GetOfficeUserWithRoles(ctx, tenantID, userID)
	require.NoError(t, err)
	require.NotNil(t, u2.Email)
	assert.Equal(t, newEmail, *u2.Email)
}

func TestUserRepository_OfficeRoleCatalogAndMutations(t *testing.T) {
	pool, tenantID, cleanup := setupUserRepoPool(t)
	defer cleanup()

	repo := identityinfra.NewUserRepository(pool)
	ctx := context.Background()
	userID := seedOfficeUser(t, pool, tenantID, "viewer@test.com", "viewer")

	catalog, err := repo.ListOfficeRoleCatalog(ctx, "tenant")
	require.NoError(t, err)
	assert.NotEmpty(t, catalog)

	has, err := repo.UserHasRoleName(ctx, tenantID, userID, "viewer")
	require.NoError(t, err)
	assert.True(t, has)

	roleID, _, err := repo.GetRoleByName(ctx, "finance")
	require.NoError(t, err)
	require.NoError(t, repo.AssignRole(ctx, userID, roleID, &tenantID))

	names, err := repo.ListOfficeRoleNamesForUser(ctx, tenantID, userID)
	require.NoError(t, err)
	assert.Contains(t, names, "finance")

	require.NoError(t, repo.RemoveUserRoleByRoleName(ctx, tenantID, userID, "finance"))

	require.NoError(t, repo.UpdateStatus(ctx, userID, identitydomain.UserStatusInactive))
}

func TestDriverCredentialsRepository_GetByUserIDAndUpdatePassword(t *testing.T) {
	pool, tenantID, cleanup := setupUserRepoPool(t)
	defer cleanup()

	ctx := context.Background()
	var userID uuid.UUID
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO users (tenant_id, name, status) VALUES ($1, 'Driver', 'active') RETURNING id`, tenantID).Scan(&userID))

	hash, err := bcrypt.GenerateFromPassword([]byte("secret12"), bcrypt.MinCost)
	require.NoError(t, err)

	credRepo := identityinfra.NewDriverCredentialsRepository(pool)
	require.NoError(t, credRepo.Create(ctx, &identitydomain.DriverCredentials{
		ID: uuid.New(), UserID: userID, TenantID: tenantID, TenantCode: "T1", PersonalCode: "ABC123",
		PasswordHash: string(hash),
	}))

	creds, err := credRepo.GetByUserID(ctx, userID)
	require.NoError(t, err)
	assert.Equal(t, "T1", creds.TenantCode)

	newHash, err := bcrypt.GenerateFromPassword([]byte("newsecret"), bcrypt.MinCost)
	require.NoError(t, err)
	require.NoError(t, credRepo.UpdatePassword(ctx, creds.ID, string(newHash), false))
}

func TestPassengerActivationRepository_SetActivationCode(t *testing.T) {
	pool, tenantID, cleanup := setupUserRepoPool(t)
	defer cleanup()

	ctx := context.Background()
	var userID uuid.UUID
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO users (tenant_id, name, status) VALUES ($1, 'Passenger', 'active') RETURNING id`, tenantID).Scan(&userID))

	activRepo := identityinfra.NewPassengerActivationRepository(pool)
	require.NoError(t, activRepo.Create(ctx, &identitydomain.PassengerActivation{
		ID: uuid.New(), UserID: userID, TenantID: tenantID,
	}))

	hash, err := bcrypt.GenerateFromPassword([]byte("CODE12"), bcrypt.MinCost)
	require.NoError(t, err)
	require.NoError(t, activRepo.SetActivationCode(ctx, userID, string(hash)))

	pa, err := activRepo.GetByUserID(ctx, userID)
	require.NoError(t, err)
	require.NotNil(t, pa.ActivationCodeHash)
}

func TestUserRepository_GetByEmailAndDuplicateCount(t *testing.T) {
	pool, tenantID, cleanup := setupUserRepoPool(t)
	defer cleanup()

	repo := identityinfra.NewUserRepository(pool)
	ctx := context.Background()
	email := "unique@test.com"
	seedOfficeUser(t, pool, tenantID, email, "finance")

	u, err := repo.GetByEmail(ctx, email)
	require.NoError(t, err)
	require.NotNil(t, u.Email)
	assert.Equal(t, email, *u.Email)

	n, err := repo.CountUsersWithEmailInTenant(ctx, tenantID, email)
	require.NoError(t, err)
	assert.Equal(t, 1, n)

	userID := seedOfficeUser(t, pool, tenantID, "other@test.com", "viewer")
	other, err := repo.CountOtherUsersWithEmailInTenant(ctx, tenantID, userID, email)
	require.NoError(t, err)
	assert.Equal(t, 1, other)
}

func TestUserRepository_CountActiveTenantAdmins(t *testing.T) {
	pool, tenantID, cleanup := setupUserRepoPool(t)
	defer cleanup()

	repo := identityinfra.NewUserRepository(pool)
	ctx := context.Background()
	seedOfficeUser(t, pool, tenantID, "admin1@test.com", "tenant_admin")

	n, err := repo.CountActiveTenantAdmins(ctx, tenantID)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, n, 1)
}

func TestOfficeUserCredentialsRepository_CreateAndGetByEmail(t *testing.T) {
	pool, tenantID, cleanup := setupUserRepoPool(t)
	defer cleanup()

	ctx := context.Background()
	userID := seedOfficeUser(t, pool, tenantID, "cred@test.com", "finance")
	repo := identityinfra.NewOfficeUserCredentialsRepository(pool)

	hash, err := bcrypt.GenerateFromPassword([]byte("SecretPass1"), bcrypt.DefaultCost)
	require.NoError(t, err)

	err = repo.Create(ctx, &identitydomain.OfficeUserCredentials{
		ID:           uuid.New(),
		UserID:       userID,
		PasswordHash: string(hash),
		TempPassword: false,
	})
	require.NoError(t, err)

	cred, err := repo.GetByEmail(ctx, "cred@test.com")
	require.NoError(t, err)
	assert.Equal(t, userID, cred.UserID)
}

func TestUserRepository_GetByCognitoSub(t *testing.T) {
	pool, tenantID, cleanup := setupUserRepoPool(t)
	defer cleanup()

	ctx := context.Background()
	repo := identityinfra.NewUserRepository(pool)
	sub := "cognito-sub-123"
	userID := uuid.New()
	_, err := pool.Exec(ctx, `
		INSERT INTO users (id, tenant_id, name, email, status, cognito_sub)
		VALUES ($1, $2, 'Cognito User', 'cognito@test.com', 'active', $3)
	`, userID, tenantID, sub)
	require.NoError(t, err)

	u, err := repo.GetByCognitoSub(ctx, sub)
	require.NoError(t, err)
	assert.Equal(t, userID, u.ID)
}

func TestDriverCredentialsRepository_PersonalCodeTaken(t *testing.T) {
	pool, tenantID, cleanup := setupUserRepoPool(t)
	defer cleanup()

	ctx := context.Background()
	userID := uuid.New()
	_, err := pool.Exec(ctx, `
		INSERT INTO users (id, tenant_id, name, status) VALUES ($1, $2, 'Driver', 'active')
	`, userID, tenantID)
	require.NoError(t, err)

	driverRepo := identityinfra.NewDriverCredentialsRepository(pool)
	hash, err := bcrypt.GenerateFromPassword([]byte("pass1234"), bcrypt.DefaultCost)
	require.NoError(t, err)
	require.NoError(t, driverRepo.Create(ctx, &identitydomain.DriverCredentials{
		ID: uuid.New(), UserID: userID, TenantID: tenantID, TenantCode: "DRV01", PersonalCode: "PC001", PasswordHash: string(hash),
	}))

	taken, err := driverRepo.PersonalCodeTaken(ctx, "DRV01", "PC001")
	require.NoError(t, err)
	assert.True(t, taken)

	free, err := driverRepo.PersonalCodeTaken(ctx, "DRV01", "PC999")
	require.NoError(t, err)
	assert.False(t, free)
}

func TestUserRepository_CreateDuplicateCognitoSub_ReturnsConflict(t *testing.T) {
	pool, tenantID, cleanup := setupUserRepoPool(t)
	defer cleanup()

	ctx := context.Background()
	repo := identityinfra.NewUserRepository(pool)
	sub := "duplicate-cognito-sub"
	email1 := "user1@test.com"
	email2 := "user2@test.com"

	require.NoError(t, repo.Create(ctx, &identitydomain.User{
		ID: uuid.New(), TenantID: &tenantID, Name: "First", Email: &email1,
		CognitoSub: &sub, Status: identitydomain.UserStatusActive,
	}))

	err := repo.Create(ctx, &identitydomain.User{
		ID: uuid.New(), TenantID: &tenantID, Name: "Second", Email: &email2,
		CognitoSub: &sub, Status: identitydomain.UserStatusActive,
	})
	var conflict *identitydomain.ConflictUserError
	require.ErrorAs(t, err, &conflict)
}

func TestDriverCredentialsRepository_UpdatePersonalCode(t *testing.T) {
	pool, tenantID, cleanup := setupUserRepoPool(t)
	defer cleanup()

	ctx := context.Background()
	userID := uuid.New()
	_, err := pool.Exec(ctx, `
		INSERT INTO users (id, tenant_id, name, status) VALUES ($1, $2, 'Driver', 'active')
	`, userID, tenantID)
	require.NoError(t, err)

	driverRepo := identityinfra.NewDriverCredentialsRepository(pool)
	hash, err := bcrypt.GenerateFromPassword([]byte("pass1234"), bcrypt.DefaultCost)
	require.NoError(t, err)
	require.NoError(t, driverRepo.Create(ctx, &identitydomain.DriverCredentials{
		ID: uuid.New(), UserID: userID, TenantID: tenantID, TenantCode: "UPD01", PersonalCode: "OLDPC", PasswordHash: string(hash),
	}))

	require.NoError(t, driverRepo.UpdatePersonalCode(ctx, userID, "NEWPC"))
	taken, err := driverRepo.PersonalCodeTaken(ctx, "UPD01", "NEWPC")
	require.NoError(t, err)
	assert.True(t, taken)
}

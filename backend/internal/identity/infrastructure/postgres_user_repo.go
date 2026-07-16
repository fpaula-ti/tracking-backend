package infrastructure

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/identity/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/database"
)

type UserRepositoryPostgres struct {
	db *pgxpool.Pool
}

func NewUserRepository(db *pgxpool.Pool) *UserRepositoryPostgres {
	return &UserRepositoryPostgres{db: db}
}

func (r *UserRepositoryPostgres) exec(ctx context.Context) database.DBTX {
	return database.Executor(ctx, r.db)
}

func (r *UserRepositoryPostgres) Create(ctx context.Context, u *domain.User) error {
	const q = `
		INSERT INTO users (id, tenant_id, name, email, phone, sector, cognito_sub, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING created_at, updated_at`

	err := r.exec(ctx).QueryRow(ctx, q,
		u.ID, u.TenantID, u.Name, u.Email, u.Phone, u.Sector, u.CognitoSub, string(u.Status),
	).Scan(&u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return &domain.ConflictUserError{Field: "email_or_cognito_sub"}
		}
		return err
	}
	return nil
}

func (r *UserRepositoryPostgres) GetByID(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	const q = `
		SELECT id, tenant_id, name, email, phone, sector, cognito_sub, status, last_login_at, created_at, updated_at
		FROM users WHERE id = $1`
	return r.scanUser(r.exec(ctx).QueryRow(ctx, q, id))
}

func (r *UserRepositoryPostgres) GetByEmail(ctx context.Context, email string) (*domain.User, error) {
	const q = `
		SELECT id, tenant_id, name, email, phone, sector, cognito_sub, status, last_login_at, created_at, updated_at
		FROM users WHERE email = $1`
	return r.scanUser(r.exec(ctx).QueryRow(ctx, q, email))
}

func (r *UserRepositoryPostgres) CountUsersWithEmailInTenant(ctx context.Context, tenantID uuid.UUID, email string) (int, error) {
	const q = `
		SELECT COUNT(*)::int FROM users
		WHERE tenant_id = $1
		  AND email IS NOT NULL
		  AND lower(trim(both from email)) = lower(trim(both from $2::text))`
	var n int
	err := r.exec(ctx).QueryRow(ctx, q, tenantID, email).Scan(&n)
	return n, err
}

func (r *UserRepositoryPostgres) GetByCognitoSub(ctx context.Context, sub string) (*domain.User, error) {
	const q = `
		SELECT id, tenant_id, name, email, phone, sector, cognito_sub, status, last_login_at, created_at, updated_at
		FROM users WHERE cognito_sub = $1`
	return r.scanUser(r.exec(ctx).QueryRow(ctx, q, sub))
}

func (r *UserRepositoryPostgres) UpdateStatus(ctx context.Context, id uuid.UUID, status domain.UserStatus) error {
	const q = `UPDATE users SET status = $2, updated_at = now() WHERE id = $1`
	_, err := r.exec(ctx).Exec(ctx, q, id, string(status))
	return err
}

func (r *UserRepositoryPostgres) UpdateLastLogin(ctx context.Context, id uuid.UUID) error {
	const q = `UPDATE users SET last_login_at = now(), updated_at = now() WHERE id = $1`
	_, err := r.exec(ctx).Exec(ctx, q, id)
	return err
}

func (r *UserRepositoryPostgres) AssignRole(ctx context.Context, userID, roleID uuid.UUID, tenantID *uuid.UUID) error {
	const q = `
		INSERT INTO user_roles (user_id, role_id, tenant_id)
		VALUES ($1, $2, $3)
		ON CONFLICT (user_id, role_id, tenant_id) DO NOTHING`
	_, err := r.exec(ctx).Exec(ctx, q, userID, roleID, tenantID)
	return err
}

func (r *UserRepositoryPostgres) GetRoleByName(ctx context.Context, name string) (uuid.UUID, string, error) {
	const q = `SELECT id, scope FROM roles WHERE name = $1`
	var id uuid.UUID
	var scope string
	if err := r.exec(ctx).QueryRow(ctx, q, name).Scan(&id, &scope); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, "", domain.ErrUserNotFound
		}
		return uuid.Nil, "", err
	}
	return id, scope, nil
}

func (r *UserRepositoryPostgres) scanUser(row pgx.Row) (*domain.User, error) {
	var u domain.User
	var sector sql.NullString
	if err := row.Scan(
		&u.ID, &u.TenantID, &u.Name, &u.Email, &u.Phone, &sector, &u.CognitoSub,
		&u.Status, &u.LastLoginAt, &u.CreatedAt, &u.UpdatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrUserNotFound
		}
		return nil, err
	}
	if sector.Valid {
		s := strings.TrimSpace(sector.String)
		if s != "" {
			u.Sector = &s
		}
	}
	return &u, nil
}

// ─────────────────────────────────────────────
// Permission repository
// ─────────────────────────────────────────────

type PermissionRepositoryPostgres struct {
	db *pgxpool.Pool
}

func NewPermissionRepository(db *pgxpool.Pool) *PermissionRepositoryPostgres {
	return &PermissionRepositoryPostgres{db: db}
}

func (r *PermissionRepositoryPostgres) GetPermissionsForRole(ctx context.Context, roleName string) ([]string, error) {
	const q = `
		SELECT p.code
		FROM role_permissions rp
		JOIN permissions p ON p.id = rp.permission_id
		JOIN roles r ON r.id = rp.role_id
		WHERE r.name = $1`

	rows, err := r.db.Query(ctx, q, roleName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var codes []string
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			return nil, err
		}
		codes = append(codes, code)
	}
	return codes, rows.Err()
}

// FetchRolePermissionMatrix returns every role from `roles` with its permission codes (B2).
// Roles without grants appear with an empty slice; one query (LEFT JOIN), no N+1.
func (r *PermissionRepositoryPostgres) FetchRolePermissionMatrix(ctx context.Context) (map[string][]string, error) {
	const q = `
		SELECT DISTINCT r.name AS role_name, p.code AS permission_code
		FROM roles r
		LEFT JOIN role_permissions rp ON rp.role_id = r.id
		LEFT JOIN permissions p ON p.id = rp.permission_id
		ORDER BY r.name, p.code NULLS LAST`

	rows, err := r.db.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string][]string)
	for rows.Next() {
		var roleName string
		var permCode *string
		if err := rows.Scan(&roleName, &permCode); err != nil {
			return nil, err
		}
		if _, ok := out[roleName]; !ok {
			out[roleName] = []string{}
		}
		if permCode != nil && *permCode != "" {
			out[roleName] = append(out[roleName], *permCode)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

const sqlOfficeRoleNames = `('tenant_admin','route_manager','finance','operations','viewer')`

func (r *UserRepositoryPostgres) ListOfficeRoleCatalog(ctx context.Context, scope string) ([]domain.RoleCatalogEntry, error) {
	scope = strings.TrimSpace(strings.ToLower(scope))
	var q string
	switch scope {
	case "", "tenant":
		q = `
		SELECT name, scope, COALESCE(description, '')
		FROM roles
		WHERE scope = 'tenant' AND name NOT IN ('driver','passenger')
		ORDER BY name`
	case "platform":
		q = `
		SELECT name, scope, COALESCE(description, '')
		FROM roles
		WHERE scope = 'platform'
		ORDER BY name`
	default:
		return nil, domain.ErrInvalidRoleCatalogScope
	}
	rows, err := r.exec(ctx).Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.RoleCatalogEntry
	for rows.Next() {
		var e domain.RoleCatalogEntry
		if err := rows.Scan(&e.Name, &e.Scope, &e.Description); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (r *UserRepositoryPostgres) ListOfficeRoleNamesForUser(ctx context.Context, tenantID, userID uuid.UUID) ([]string, error) {
	const q = `
		SELECT r.name
		FROM user_roles ur
		JOIN roles r ON r.id = ur.role_id
		WHERE ur.user_id = $1 AND ur.tenant_id = $2
		  AND r.name IN ` + sqlOfficeRoleNames + `
		ORDER BY r.name`
	rows, err := r.exec(ctx).Query(ctx, q, userID, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		names = append(names, n)
	}
	return names, rows.Err()
}

func (r *UserRepositoryPostgres) UserHasRoleName(ctx context.Context, tenantID, userID uuid.UUID, roleName string) (bool, error) {
	const q = `
		SELECT EXISTS (
			SELECT 1 FROM user_roles ur
			JOIN roles r ON r.id = ur.role_id
			WHERE ur.user_id = $1 AND ur.tenant_id = $2 AND r.name = $3
		)`
	var ok bool
	err := r.exec(ctx).QueryRow(ctx, q, userID, tenantID, roleName).Scan(&ok)
	return ok, err
}

func (r *UserRepositoryPostgres) CountActiveTenantAdmins(ctx context.Context, tenantID uuid.UUID) (int, error) {
	const q = `
		SELECT COUNT(DISTINCT u.id)::int
		FROM users u
		JOIN user_roles ur ON ur.user_id = u.id AND ur.tenant_id = u.tenant_id
		JOIN roles r ON r.id = ur.role_id
		WHERE u.tenant_id = $1
		  AND u.status = 'active'
		  AND r.name = 'tenant_admin'`
	var n int
	err := r.exec(ctx).QueryRow(ctx, q, tenantID).Scan(&n)
	return n, err
}

func (r *UserRepositoryPostgres) RemoveUserRoleByRoleName(ctx context.Context, tenantID, userID uuid.UUID, roleName string) error {
	const q = `
		DELETE FROM user_roles ur
		USING roles r
		WHERE ur.user_id = $1
		  AND ur.tenant_id = $2
		  AND ur.role_id = r.id
		  AND r.name = $3`
	tag, err := r.exec(ctx).Exec(ctx, q, userID, tenantID, roleName)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrRoleAssignmentNotFound
	}
	return nil
}

func (r *UserRepositoryPostgres) CountOtherUsersWithEmailInTenant(ctx context.Context, tenantID, excludeUserID uuid.UUID, email string) (int, error) {
	const q = `
		SELECT COUNT(*)::int FROM users
		WHERE tenant_id = $1
		  AND id <> $2
		  AND email IS NOT NULL
		  AND lower(trim(both from email)) = lower(trim(both from $3::text))`
	var n int
	err := r.exec(ctx).QueryRow(ctx, q, tenantID, excludeUserID, email).Scan(&n)
	return n, err
}

func (r *UserRepositoryPostgres) UpdateUserEmailPhone(ctx context.Context, tenantID, userID uuid.UUID, email, phone, sector *string) error {
	const q = `
		UPDATE users
		SET email = COALESCE($1, email),
		    phone = COALESCE($2, phone),
		    sector = COALESCE($3, sector),
		    updated_at = now()
		WHERE id = $4 AND tenant_id = $5`
	tag, err := r.exec(ctx).Exec(ctx, q, email, phone, sector, userID, tenantID)
	if err != nil {
		if isUniqueViolation(err) {
			return &domain.ConflictUserError{Field: "email"}
		}
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrUserNotFound
	}
	return nil
}

func (r *UserRepositoryPostgres) GetOfficeUserWithRoles(ctx context.Context, tenantID, userID uuid.UUID) (*domain.OfficeUserWithRoles, error) {
	u, err := r.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if u.TenantID == nil || *u.TenantID != tenantID {
		return nil, domain.ErrCrossTenantUser
	}
	roles, err := r.ListOfficeRoleNamesForUser(ctx, tenantID, userID)
	if err != nil {
		return nil, err
	}
	if len(roles) == 0 {
		// Not an office user in this tenant (e.g. driver-only)
		return nil, domain.ErrUserNotFound
	}
	return &domain.OfficeUserWithRoles{User: *u, RoleNames: roles}, nil
}

func (r *UserRepositoryPostgres) ListOfficeUsersWithRoles(ctx context.Context, tenantID uuid.UUID, roleFilter, statusFilter *string, limit, offset int) ([]domain.OfficeUserWithRoles, int, error) {
	rf := ""
	if roleFilter != nil {
		rf = strings.TrimSpace(*roleFilter)
	}
	sf := ""
	if statusFilter != nil {
		sf = strings.TrimSpace(*statusFilter)
	}

	countQ := `
		SELECT COUNT(*)::int FROM (
			SELECT DISTINCT u.id
			FROM users u
			JOIN user_roles ur ON ur.user_id = u.id AND ur.tenant_id = u.tenant_id
			JOIN roles r ON r.id = ur.role_id
			WHERE u.tenant_id = $1
			  AND r.name IN ` + sqlOfficeRoleNames + `
			  AND ($2::text = '' OR EXISTS (
					SELECT 1 FROM user_roles ur2
					JOIN roles r2 ON r2.id = ur2.role_id
					WHERE ur2.user_id = u.id AND ur2.tenant_id = u.tenant_id AND r2.name = $2
			  ))
			  AND ($3::text = '' OR u.status::text = $3)
		) sub`

	var total int
	if err := r.exec(ctx).QueryRow(ctx, countQ, tenantID, rf, sf).Scan(&total); err != nil {
		return nil, 0, err
	}

	dataQ := `
		SELECT u.id, u.tenant_id, u.name, u.email, u.phone, u.sector, u.cognito_sub, u.status, u.last_login_at, u.created_at, u.updated_at,
		       coalesce(array_agg(r.name ORDER BY r.name) FILTER (WHERE r.name IN ` + sqlOfficeRoleNames + `), '{}') AS role_names
		FROM users u
		JOIN (
			SELECT DISTINCT u2.id
			FROM users u2
			JOIN user_roles ur ON ur.user_id = u2.id AND ur.tenant_id = u2.tenant_id
			JOIN roles r ON r.id = ur.role_id
			WHERE u2.tenant_id = $1
			  AND r.name IN ` + sqlOfficeRoleNames + `
			  AND ($2::text = '' OR EXISTS (
					SELECT 1 FROM user_roles ur2
					JOIN roles r2 ON r2.id = ur2.role_id
					WHERE ur2.user_id = u2.id AND ur2.tenant_id = u2.tenant_id AND r2.name = $2
			  ))
			  AND ($3::text = '' OR u2.status::text = $3)
		) filt ON filt.id = u.id
		LEFT JOIN user_roles ur3 ON ur3.user_id = u.id AND ur3.tenant_id = u.tenant_id
		LEFT JOIN roles r ON r.id = ur3.role_id AND r.name IN ` + sqlOfficeRoleNames + `
		GROUP BY u.id, u.tenant_id, u.name, u.email, u.phone, u.sector, u.cognito_sub, u.status, u.last_login_at, u.created_at, u.updated_at
		ORDER BY u.name
		LIMIT $4 OFFSET $5`

	rows, err := r.exec(ctx).Query(ctx, dataQ, tenantID, rf, sf, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []domain.OfficeUserWithRoles
	for rows.Next() {
		var u domain.User
		var sector sql.NullString
		var roles []string
		if err := rows.Scan(
			&u.ID, &u.TenantID, &u.Name, &u.Email, &u.Phone, &sector, &u.CognitoSub,
			&u.Status, &u.LastLoginAt, &u.CreatedAt, &u.UpdatedAt, &roles,
		); err != nil {
			return nil, 0, err
		}
		if sector.Valid {
			s := strings.TrimSpace(sector.String)
			if s != "" {
				u.Sector = &s
			}
		}
		out = append(out, domain.OfficeUserWithRoles{User: u, RoleNames: roles})
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// ─────────────────────────────────────────────
// Helpers
// ─────────────────────────────────────────────

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

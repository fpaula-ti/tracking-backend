package application

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/FlavioVilaca/tracking/internal/identity/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/database"
)

// CreateUserInput creates an office user row + user_roles (RN-02.4, RN-02.8).
// When Password is provided, an office_user_credentials row is created so the
// user can authenticate via POST /auth/office/login (P-01 resolution).
type CreateUserInput struct {
	CallerRole     string
	CallerTenantID *uuid.UUID // nil for platform_* JWT
	TargetTenantID uuid.UUID
	Name           string
	Email          string
	Phone          *string
	Sector         *string // setor (texto livre, opcional)
	RoleName       string  // target role name (e.g. finance, tenant_admin)
	Password       *string // optional initial password (temp); nil when Cognito-managed
}

// CreateUserOutput returns the new user id.
type CreateUserOutput struct {
	UserID uuid.UUID
}

// CreateUserUseCase provisions office users in users + user_roles and, when
// a password is supplied, also in office_user_credentials.
type CreateUserUseCase struct {
	users     domain.UserRepository
	creds     domain.OfficeUserCredentialsRepository
	txManager database.TxManager
}

// NewCreateUserUseCase wires the use case. The credentials repository is
// optional — pass nil when the deployment delegates office authentication to
// Cognito; in that case the input must not carry a password.
func NewCreateUserUseCase(
	users domain.UserRepository,
	creds domain.OfficeUserCredentialsRepository,
	txManager database.TxManager,
) *CreateUserUseCase {
	return &CreateUserUseCase{users: users, creds: creds, txManager: txManager}
}

func (uc *CreateUserUseCase) Execute(ctx context.Context, in CreateUserInput) (*CreateUserOutput, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, &domain.ValidationError{Field: "name", Rule: "required", Message: "name is required"}
	}
	email := strings.TrimSpace(strings.ToLower(in.Email))
	if email == "" {
		return nil, &domain.ValidationError{Field: "email", Rule: "required", Message: "email is required"}
	}
	roleName := strings.TrimSpace(in.RoleName)
	if roleName == "" {
		return nil, &domain.ValidationError{Field: "role_name", Rule: "required", Message: "role_name is required"}
	}

	if err := uc.validateCallerVsTargetRole(in.CallerRole, roleName); err != nil {
		return nil, err
	}

	n, err := uc.users.CountUsersWithEmailInTenant(ctx, in.TargetTenantID, email)
	if err != nil {
		return nil, err
	}
	if n > 0 {
		return nil, &domain.ConflictUserError{Field: "email"}
	}

	roleID, scope, err := uc.users.GetRoleByName(ctx, roleName)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return nil, &domain.InvalidTargetRoleError{RoleName: roleName}
		}
		return nil, err
	}
	if scope != "tenant" {
		return nil, &domain.InvalidTargetRoleError{RoleName: roleName}
	}

	tenantPtr := in.TargetTenantID
	u := &domain.User{
		ID:       uuid.New(),
		TenantID: &tenantPtr,
		Name:     name,
		Email:    &email,
		Phone:    in.Phone,
		Status:   domain.UserStatusActive,
	}
	if in.Sector != nil {
		s := strings.TrimSpace(*in.Sector)
		if len(s) > 120 {
			return nil, &domain.ValidationError{Field: "sector", Rule: "max_length", Message: "sector must be at most 120 characters"}
		}
		if s != "" {
			u.Sector = &s
		}
	}

	var passwordHash string
	if in.Password != nil {
		if uc.creds == nil {
			return nil, &domain.ValidationError{
				Field:   "password",
				Rule:    "unsupported",
				Message: "password is not accepted when Cognito is the identity provider",
			}
		}
		if len(*in.Password) < 8 {
			return nil, domain.ErrWeakPassword
		}
		hashBytes, err := bcrypt.GenerateFromPassword([]byte(*in.Password), domain.BcryptCost)
		if err != nil {
			return nil, err
		}
		passwordHash = string(hashBytes)
	}

	var out CreateUserOutput
	err = uc.txManager.WithTx(ctx, func(txCtx context.Context) error {
		if err := uc.users.Create(txCtx, u); err != nil {
			return err
		}
		if err := uc.users.AssignRole(txCtx, u.ID, roleID, &tenantPtr); err != nil {
			return err
		}
		if passwordHash != "" {
			creds := &domain.OfficeUserCredentials{
				ID:           uuid.New(),
				UserID:       u.ID,
				PasswordHash: passwordHash,
				TempPassword: true,
			}
			if err := uc.creds.Create(txCtx, creds); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	out.UserID = u.ID
	return &out, nil
}

func (uc *CreateUserUseCase) validateCallerVsTargetRole(callerRole, targetRole string) error {
	if targetRole == "tenant_admin" {
		if callerRole != "platform_admin" {
			return &domain.ForbiddenRoleAssignmentError{
				Message: "only platform_admin may create tenant_admin (RN-02.4)",
			}
		}
		return nil
	}
	// platform_* com tenant ativo (header) gere utilizadores de escritório do mesmo conjunto
	// que tenant_admin: RN-18.4 / smoke D4 — não bloquear route_manager/finance/operations/viewer.
	switch targetRole {
	case "route_manager", "finance", "operations", "viewer":
		return nil
	default:
		return &domain.InvalidTargetRoleError{RoleName: targetRole}
	}
}

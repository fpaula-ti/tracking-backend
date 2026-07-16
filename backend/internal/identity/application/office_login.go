package application

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"

	"github.com/FlavioVilaca/tracking/internal/identity/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/database"
)

const (
	officeRefreshTTL = 30 * 24 * time.Hour
)

// OfficeLoginInput holds the credentials submitted by an office user.
type OfficeLoginInput struct {
	Email    string
	Password string
}

// OfficeLoginOutput is returned on successful authentication.
type OfficeLoginOutput struct {
	AccessToken          string
	RefreshToken         string
	TempPasswordRequired bool
	Role                 string
	Scope                string
}

// OfficeLoginUseCase authenticates an office user (tenant or platform scope)
// and issues backend-minted tokens. Coexists with Cognito via dual-issuer
// JWT middleware (RN-02.6).
type OfficeLoginUseCase struct {
	credRepo     domain.OfficeUserCredentialsRepository
	refreshRepo  domain.RefreshTokenRepository
	userRepo     domain.UserRepository
	permRepo     domain.PermissionRepository
	tenantStatus domain.TenantStatusReader
	jwtIssuer    domain.JWTIssuer
	txManager    database.TxManager
}

func NewOfficeLoginUseCase(
	credRepo domain.OfficeUserCredentialsRepository,
	refreshRepo domain.RefreshTokenRepository,
	userRepo domain.UserRepository,
	permRepo domain.PermissionRepository,
	tenantStatus domain.TenantStatusReader,
	jwtIssuer domain.JWTIssuer,
	txManager database.TxManager,
) *OfficeLoginUseCase {
	return &OfficeLoginUseCase{
		credRepo:     credRepo,
		refreshRepo:  refreshRepo,
		userRepo:     userRepo,
		permRepo:     permRepo,
		tenantStatus: tenantStatus,
		jwtIssuer:    jwtIssuer,
		txManager:    txManager,
	}
}

// Execute authenticates the office user and returns tokens.
// RNs: RN-02.6 (middleware dual issuers), RN-02.7 (single active session),
// RN-02.9 (temp password), RN-login-lock, RN-tenant-suspended.
func (uc *OfficeLoginUseCase) Execute(ctx context.Context, in OfficeLoginInput) (*OfficeLoginOutput, error) {
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if email == "" || in.Password == "" {
		return nil, domain.ErrInvalidCredentials
	}

	creds, err := uc.credRepo.GetByEmail(ctx, email)
	if err != nil {
		return nil, domain.ErrInvalidCredentials
	}

	if creds.UserStatus != domain.UserStatusActive {
		return nil, domain.ErrUserInactive
	}

	// Scope is no longer loaded with credentials (roles come from ListOfficeRolesByUserID);
	// tenant-bound users have users.tenant_id set — block suspended tenants before auth.
	// Skip nil / zero UUID (plataforma ou dados legados) to avoid GetTenantStatus → pgx.ErrNoRows → 500.
	if creds.TenantID != nil && *creds.TenantID != uuid.Nil {
		status, err := uc.tenantStatus.GetTenantStatus(ctx, *creds.TenantID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, domain.ErrInvalidCredentials
			}
			return nil, err
		}
		if status == "suspended" {
			return nil, domain.ErrTenantSuspended
		}
	}

	now := time.Now()
	if creds.IsLocked(now) {
		return nil, domain.ErrAccountLocked
	}

	if err := bcrypt.CompareHashAndPassword([]byte(creds.PasswordHash), []byte(in.Password)); err != nil {
		return nil, uc.handleFailedAttempt(ctx, creds)
	}

	roleRefs, err := uc.credRepo.ListOfficeRolesByUserID(ctx, creds.UserID)
	if err != nil {
		return nil, err
	}
	jwtRole, jwtScope, ok := PickPrimaryOfficeRole(roleRefs)
	if !ok {
		return nil, domain.ErrInvalidCredentials
	}

	perms, err := uc.permRepo.GetPermissionsForRole(ctx, jwtRole)
	if err != nil {
		return nil, err
	}

	// Escritório (web admin): com temp_password ainda emitimos par de tokens para o cliente
	// poder chamar POST /auth/office/change-password com Bearer (o motorista mantém RN-02.11
	// sem tokens até trocar senha — fluxo distinto).
	tempRequired := creds.TempPassword

	claims := domain.JWTClaims{
		UserID:      creds.UserID,
		TenantID:    creds.TenantID,
		Role:        jwtRole,
		Scope:       jwtScope,
		Permissions: perms,
	}

	accessToken, err := uc.jwtIssuer.IssueAccessToken(claims)
	if err != nil {
		return nil, err
	}

	rawRefresh, hash, expiresAt, err := uc.jwtIssuer.IssueRefreshToken(creds.UserID, jwtRole, officeRefreshTTL)
	if err != nil {
		return nil, err
	}

	rt := &domain.RefreshToken{
		ID:        uuid.New(),
		UserID:    creds.UserID,
		TokenHash: hash,
		Role:      jwtRole,
		ExpiresAt: expiresAt,
	}

	// RN-02.7: single active session per user — clear old refresh tokens before storing the new one.
	if err := uc.txManager.WithTx(ctx, func(txCtx context.Context) error {
		if err := uc.credRepo.ResetFailedAttempts(txCtx, creds.ID); err != nil {
			return err
		}
		if err := uc.credRepo.SetLocked(txCtx, creds.ID, nil); err != nil {
			return err
		}
		if err := uc.userRepo.UpdateLastLogin(txCtx, creds.UserID); err != nil {
			return err
		}
		if err := uc.refreshRepo.RevokeAllForUser(txCtx, creds.UserID); err != nil {
			return err
		}
		return uc.refreshRepo.Create(txCtx, rt)
	}); err != nil {
		return nil, err
	}

	return &OfficeLoginOutput{
		AccessToken:          accessToken,
		RefreshToken:         rawRefresh,
		TempPasswordRequired: tempRequired,
		Role:                 jwtRole,
		Scope:                jwtScope,
	}, nil
}

func (uc *OfficeLoginUseCase) handleFailedAttempt(ctx context.Context, creds *domain.OfficeUserCredentials) error {
	attempts, err := uc.credRepo.IncrementFailedAttempts(ctx, creds.ID)
	if err != nil {
		return domain.ErrInvalidCredentials
	}

	if attempts >= domain.OfficeLockThresholdPermanent {
		zero := time.Time{}
		_ = uc.credRepo.SetLocked(ctx, creds.ID, &zero)
	} else if attempts >= domain.OfficeLockThresholdTemp {
		until := time.Now().Add(domain.OfficeTempLockDuration)
		_ = uc.credRepo.SetLocked(ctx, creds.ID, &until)
	}

	return domain.ErrInvalidCredentials
}

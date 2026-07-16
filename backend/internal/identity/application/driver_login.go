package application

import (
	"context"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/FlavioVilaca/tracking/internal/identity/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/database"
)

const (
	driverRefreshTTL = 30 * 24 * time.Hour
)

// DriverLoginInput holds the credentials submitted by the driver app.
type DriverLoginInput struct {
	TenantCode   string
	PersonalCode string
	Password     string
}

// DriverLoginOutput is returned on successful authentication.
type DriverLoginOutput struct {
	AccessToken          string
	RefreshToken         string
	TempPasswordRequired bool
}

// DriverLoginUseCase authenticates a driver and issues tokens.
type DriverLoginUseCase struct {
	credRepo     domain.DriverCredentialsRepository
	refreshRepo  domain.RefreshTokenRepository
	userRepo     domain.UserRepository
	permRepo     domain.PermissionRepository
	tenantStatus domain.TenantStatusReader
	jwtIssuer    domain.JWTIssuer
	txManager    database.TxManager
}

func NewDriverLoginUseCase(
	credRepo domain.DriverCredentialsRepository,
	refreshRepo domain.RefreshTokenRepository,
	userRepo domain.UserRepository,
	permRepo domain.PermissionRepository,
	tenantStatus domain.TenantStatusReader,
	jwtIssuer domain.JWTIssuer,
	txManager database.TxManager,
) *DriverLoginUseCase {
	return &DriverLoginUseCase{
		credRepo:     credRepo,
		refreshRepo:  refreshRepo,
		userRepo:     userRepo,
		permRepo:     permRepo,
		tenantStatus: tenantStatus,
		jwtIssuer:    jwtIssuer,
		txManager:    txManager,
	}
}

// Execute authenticates the driver and returns tokens.
// RNs: RN-02.7, RN-02.9, RN-02.11, RN-login-lock, RN-tenant-suspended.
func (uc *DriverLoginUseCase) Execute(ctx context.Context, in DriverLoginInput) (*DriverLoginOutput, error) {
	creds, err := uc.credRepo.GetByLogin(ctx, in.TenantCode, in.PersonalCode)
	if err != nil {
		return nil, domain.ErrInvalidCredentials
	}

	// Check tenant status before bcrypt (RN-tenant-suspended)
	status, err := uc.tenantStatus.GetTenantStatus(ctx, creds.TenantID)
	if err != nil {
		return nil, err
	}
	if status == "suspended" {
		return nil, domain.ErrTenantSuspended
	}

	// Check account lock before bcrypt to prevent timing oracle
	now := time.Now()
	if creds.IsLocked(now) {
		return nil, domain.ErrAccountLocked
	}

	// Verify password
	if err := bcrypt.CompareHashAndPassword([]byte(creds.PasswordHash), []byte(in.Password)); err != nil {
		return nil, uc.handleFailedAttempt(ctx, creds)
	}

	// RN-02.11: if temp password, persist reset-state transactionally without issuing tokens.
	if creds.TempPassword {
		if err := uc.txManager.WithTx(ctx, func(txCtx context.Context) error {
			if err := uc.credRepo.ResetFailedAttempts(txCtx, creds.ID); err != nil {
				return err
			}
			// RN-02.x cleans locked_until on success
			if err := uc.credRepo.SetLocked(txCtx, creds.ID, nil); err != nil {
				return err
			}
			return uc.userRepo.UpdateLastLogin(txCtx, creds.UserID)
		}); err != nil {
			return nil, err
		}
		return &DriverLoginOutput{TempPasswordRequired: true}, nil
	}

	// Pre-issue tokens so we never hold the tx open during crypto work.
	tenantID := creds.TenantID
	perms, err := uc.permRepo.GetPermissionsForRole(ctx, "driver")
	if err != nil {
		return nil, err
	}
	claims := domain.JWTClaims{
		UserID:      creds.UserID,
		TenantID:    &tenantID,
		Role:        "driver",
		Scope:       "tenant",
		Permissions: perms,
	}

	accessToken, err := uc.jwtIssuer.IssueAccessToken(claims)
	if err != nil {
		return nil, err
	}

	rawRefresh, hash, expiresAt, err := uc.jwtIssuer.IssueRefreshToken(creds.UserID, "driver", driverRefreshTTL)
	if err != nil {
		return nil, err
	}

	rt := &domain.RefreshToken{
		ID:        uuid.New(),
		UserID:    creds.UserID,
		TokenHash: hash,
		Role:      "driver",
		ExpiresAt: expiresAt,
	}

	// RN-02.7: reset lockout state, revoke previous sessions and persist the
	// new refresh row in a single transaction so there is never a window with
	// zero or two active sessions.
	if err := uc.txManager.WithTx(ctx, func(txCtx context.Context) error {
		if err := uc.credRepo.ResetFailedAttempts(txCtx, creds.ID); err != nil {
			return err
		}
		// RN-02.x cleans locked_until on success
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

	return &DriverLoginOutput{
		AccessToken:  accessToken,
		RefreshToken: rawRefresh,
	}, nil
}

func (uc *DriverLoginUseCase) handleFailedAttempt(ctx context.Context, creds *domain.DriverCredentials) error {
	attempts, err := uc.credRepo.IncrementFailedAttempts(ctx, creds.ID)
	if err != nil {
		return domain.ErrInvalidCredentials
	}

	if attempts >= domain.DriverLockThresholdPermanent {
		// Permanent lock: stored as zero time to distinguish from temporary
		zero := time.Time{}
		_ = uc.credRepo.SetLocked(ctx, creds.ID, &zero)
	} else if attempts >= domain.DriverLockThresholdTemp {
		until := time.Now().Add(domain.DriverTempLockDuration)
		_ = uc.credRepo.SetLocked(ctx, creds.ID, &until)
	}

	return domain.ErrInvalidCredentials
}

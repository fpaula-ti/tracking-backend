package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/identity/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/database"
)

// RefreshTokenInput holds the raw refresh token from the client.
type RefreshTokenInput struct {
	RawToken string
}

// RefreshTokenOutput contains the new access and refresh tokens.
type RefreshTokenOutput struct {
	AccessToken  string
	RefreshToken string
	TenantID     *uuid.UUID
}

// RefreshTokenUseCase rotates the refresh token and issues a new access token.
type RefreshTokenUseCase struct {
	refreshRepo domain.RefreshTokenRepository
	userRepo    domain.UserRepository
	permRepo    domain.PermissionRepository
	jwtIssuer   domain.JWTIssuer
	txManager   database.TxManager
}

func NewRefreshTokenUseCase(
	refreshRepo domain.RefreshTokenRepository,
	userRepo domain.UserRepository,
	permRepo domain.PermissionRepository,
	jwtIssuer domain.JWTIssuer,
	txManager database.TxManager,
) *RefreshTokenUseCase {
	return &RefreshTokenUseCase{refreshRepo: refreshRepo, userRepo: userRepo, permRepo: permRepo, jwtIssuer: jwtIssuer, txManager: txManager}
}

// Execute validates the refresh token and issues a new token pair (RN-02.7).
func (uc *RefreshTokenUseCase) Execute(ctx context.Context, in RefreshTokenInput) (*RefreshTokenOutput, error) {
	hash := sha256Hex(in.RawToken)

	rt, err := uc.refreshRepo.GetByHash(ctx, hash)
	if err != nil {
		return nil, domain.ErrTokenInvalid
	}

	if !rt.IsValid(time.Now()) {
		return nil, domain.ErrTokenRevoked
	}

	user, err := uc.userRepo.GetByID(ctx, rt.UserID)
	if err != nil {
		return nil, domain.ErrTokenInvalid
	}

	if user.Status == domain.UserStatusInactive {
		return nil, domain.ErrAccountLocked
	}

	ttl := driverRefreshTTL
	if rt.Role == "passenger" {
		ttl = passengerRefreshTTL
	}

	claims := domain.JWTClaims{
		UserID:   rt.UserID,
		TenantID: user.TenantID,
		Role:     rt.Role,
		Scope:    scopeForRole(rt.Role),
	}
	perms, err := uc.permRepo.GetPermissionsForRole(ctx, rt.Role)
	if err != nil {
		return nil, err
	}
	claims.Permissions = perms

	accessToken, err := uc.jwtIssuer.IssueAccessToken(claims)
	if err != nil {
		return nil, err
	}

	rawRefresh, newHash, expiresAt, err := uc.jwtIssuer.IssueRefreshToken(rt.UserID, rt.Role, ttl)
	if err != nil {
		return nil, err
	}

	newRT := &domain.RefreshToken{
		ID:        uuid.New(),
		UserID:    rt.UserID,
		TokenHash: newHash,
		Role:      rt.Role,
		ExpiresAt: expiresAt,
	}

	// RN-02.7: rotate atomically so the old session is never gone without a
	// replacement and there is never more than one active session.
	if err := uc.txManager.WithTx(ctx, func(txCtx context.Context) error {
		if err := uc.refreshRepo.RevokeAllForUser(txCtx, rt.UserID); err != nil {
			return err
		}
		return uc.refreshRepo.Create(txCtx, newRT)
	}); err != nil {
		return nil, err
	}

	return &RefreshTokenOutput{
		AccessToken:  accessToken,
		RefreshToken: rawRefresh,
		TenantID:     user.TenantID,
	}, nil
}

func sha256Hex(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func scopeForRole(role string) string {
	switch role {
	case "platform_admin", "platform_operations", "platform_finance", "platform_analyst":
		return "platform"
	default:
		return "tenant"
	}
}

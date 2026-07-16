package application

import (
	"context"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/FlavioVilaca/tracking/internal/identity/domain"
)

const minDriverPasswordLength = 6

// DriverChangePasswordInput holds the authenticated user ID and both passwords.
type DriverChangePasswordInput struct {
	UserID      uuid.UUID
	OldPassword string
	NewPassword string
}

// DriverChangePasswordOutput contains fresh tokens after a successful change.
type DriverChangePasswordOutput struct {
	AccessToken  string
	RefreshToken string
}

// DriverChangePasswordUseCase lets a driver change their password.
// Also handles the mandatory first-login change (RN-02.11).
type DriverChangePasswordUseCase struct {
	credRepo    domain.DriverCredentialsRepository
	refreshRepo domain.RefreshTokenRepository
	jwtIssuer   domain.JWTIssuer
}

func NewDriverChangePasswordUseCase(
	credRepo domain.DriverCredentialsRepository,
	refreshRepo domain.RefreshTokenRepository,
	jwtIssuer domain.JWTIssuer,
) *DriverChangePasswordUseCase {
	return &DriverChangePasswordUseCase{credRepo: credRepo, refreshRepo: refreshRepo, jwtIssuer: jwtIssuer}
}

func (uc *DriverChangePasswordUseCase) Execute(ctx context.Context, in DriverChangePasswordInput) (*DriverChangePasswordOutput, error) {
	if len(in.NewPassword) < minDriverPasswordLength {
		return nil, domain.ErrWeakPassword
	}

	creds, err := uc.credRepo.GetByUserID(ctx, in.UserID)
	if err != nil {
		return nil, err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(creds.PasswordHash), []byte(in.OldPassword)); err != nil {
		return nil, domain.ErrOldPasswordWrong
	}

	newHash, err := bcrypt.GenerateFromPassword([]byte(in.NewPassword), domain.BcryptCost)
	if err != nil {
		return nil, err
	}

	if err := uc.credRepo.UpdatePassword(ctx, creds.ID, string(newHash), false); err != nil {
		return nil, err
	}

	// Revoke all previous sessions and issue a fresh pair (RN-02.7)
	if err := uc.refreshRepo.RevokeAllForUser(ctx, creds.UserID); err != nil {
		return nil, err
	}

	tenantID := creds.TenantID
	claims := domain.JWTClaims{
		UserID:   creds.UserID,
		TenantID: &tenantID,
		Role:     "driver",
		Scope:    "tenant",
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
	if err := uc.refreshRepo.Create(ctx, rt); err != nil {
		return nil, err
	}

	return &DriverChangePasswordOutput{
		AccessToken:  accessToken,
		RefreshToken: rawRefresh,
	}, nil
}

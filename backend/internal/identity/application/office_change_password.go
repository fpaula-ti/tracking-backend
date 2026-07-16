package application

import (
	"context"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/FlavioVilaca/tracking/internal/identity/domain"
)

const minOfficePasswordLength = 8

// OfficeChangePasswordInput holds the authenticated office user and both passwords.
type OfficeChangePasswordInput struct {
	UserID      uuid.UUID
	OldPassword string
	NewPassword string
}

// OfficeChangePasswordOutput contains fresh tokens after a successful change.
type OfficeChangePasswordOutput struct {
	AccessToken  string
	RefreshToken string
}

// OfficeChangePasswordUseCase mirrors DriverChangePasswordUseCase: authenticated office
// user (Bearer JWT) submits old_password + new_password and receives a rotated token pair
// (RN-02.7). Requires office_user_credentials (backend office auth), not Cognito-only users.
type OfficeChangePasswordUseCase struct {
	credRepo    domain.OfficeUserCredentialsRepository
	refreshRepo domain.RefreshTokenRepository
	jwtIssuer   domain.JWTIssuer
}

func NewOfficeChangePasswordUseCase(
	credRepo domain.OfficeUserCredentialsRepository,
	refreshRepo domain.RefreshTokenRepository,
	jwtIssuer domain.JWTIssuer,
) *OfficeChangePasswordUseCase {
	return &OfficeChangePasswordUseCase{
		credRepo:    credRepo,
		refreshRepo: refreshRepo,
		jwtIssuer:   jwtIssuer,
	}
}

func (uc *OfficeChangePasswordUseCase) Execute(ctx context.Context, in OfficeChangePasswordInput) (*OfficeChangePasswordOutput, error) {
	if len(in.NewPassword) < minOfficePasswordLength {
		return nil, domain.ErrWeakPassword
	}

	creds, err := uc.credRepo.GetByUserID(ctx, in.UserID)
	if err != nil {
		return nil, err
	}

	if creds.UserStatus != domain.UserStatusActive {
		return nil, domain.ErrUserInactive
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

	if err := uc.refreshRepo.RevokeAllForUser(ctx, creds.UserID); err != nil {
		return nil, err
	}

	roleRefs, err := uc.credRepo.ListOfficeRolesByUserID(ctx, creds.UserID)
	if err != nil {
		return nil, err
	}
	jwtRole, jwtScope, ok := PickPrimaryOfficeRole(roleRefs)
	if !ok {
		return nil, domain.ErrInvalidCredentials
	}

	claims := domain.JWTClaims{
		UserID:   creds.UserID,
		TenantID: creds.TenantID,
		Role:     jwtRole,
		Scope:    jwtScope,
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
	if err := uc.refreshRepo.Create(ctx, rt); err != nil {
		return nil, err
	}

	return &OfficeChangePasswordOutput{
		AccessToken:  accessToken,
		RefreshToken: rawRefresh,
	}, nil
}

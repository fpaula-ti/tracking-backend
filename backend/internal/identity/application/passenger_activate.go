package application

import (
	"context"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/FlavioVilaca/tracking/internal/identity/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/database"
)

const passengerRefreshTTL = 90 * 24 * time.Hour

// PassengerActivateInput holds the activation code submitted by the passenger app.
type PassengerActivateInput struct {
	ActivationCode string
}

// PassengerActivateOutput contains the tokens issued on successful activation.
type PassengerActivateOutput struct {
	AccessToken  string
	RefreshToken string
}

// PassengerActivateUseCase activates a passenger account via one-time code (RN-02.10).
type PassengerActivateUseCase struct {
	activationRepo domain.PassengerActivationRepository
	refreshRepo    domain.RefreshTokenRepository
	userRepo       domain.UserRepository
	permRepo       domain.PermissionRepository
	jwtIssuer      domain.JWTIssuer
	txManager      database.TxManager
}

func NewPassengerActivateUseCase(
	activationRepo domain.PassengerActivationRepository,
	refreshRepo domain.RefreshTokenRepository,
	userRepo domain.UserRepository,
	permRepo domain.PermissionRepository,
	jwtIssuer domain.JWTIssuer,
	txManager database.TxManager,
) *PassengerActivateUseCase {
	return &PassengerActivateUseCase{
		activationRepo: activationRepo,
		refreshRepo:    refreshRepo,
		userRepo:       userRepo,
		permRepo:       permRepo,
		jwtIssuer:      jwtIssuer,
		txManager:      txManager,
	}
}

// Execute validates the activation code and issues tokens.
// RNs: RN-02.10 (one-time code), RN-02.7 (single session).
func (uc *PassengerActivateUseCase) Execute(ctx context.Context, in PassengerActivateInput) (*PassengerActivateOutput, error) {
	activation, err := uc.activationRepo.FindByActivationCode(ctx, in.ActivationCode)
	if err != nil {
		return nil, err
	}

	if activation.IsActivated() {
		return nil, domain.ErrAlreadyActivated
	}

	if activation.ActivationCodeHash == nil {
		return nil, domain.ErrActivationCodeUsed
	}

	userID := activation.UserID

	tenantID := activation.TenantID
	perms, err := uc.permRepo.GetPermissionsForRole(ctx, "passenger")
	if err != nil {
		return nil, err
	}
	claims := domain.JWTClaims{
		UserID:      userID,
		TenantID:    &tenantID,
		Role:        "passenger",
		Scope:       "tenant",
		Permissions: perms,
	}

	accessToken, err := uc.jwtIssuer.IssueAccessToken(claims)
	if err != nil {
		return nil, err
	}

	rawRefresh, hash, expiresAt, err := uc.jwtIssuer.IssueRefreshToken(userID, "passenger", passengerRefreshTTL)
	if err != nil {
		return nil, err
	}

	rt := &domain.RefreshToken{
		ID:        uuid.New(),
		UserID:    userID,
		TokenHash: hash,
		Role:      "passenger",
		ExpiresAt: expiresAt,
	}

	// RN-02.10 + RN-02.7: consume the activation code, mark the user logged in,
	// drop any previous refresh tokens and persist the new session atomically.
	if err := uc.txManager.WithTx(ctx, func(txCtx context.Context) error {
		if err := uc.activationRepo.Activate(txCtx, userID); err != nil {
			return err
		}
		if err := uc.userRepo.UpdateLastLogin(txCtx, userID); err != nil {
			return err
		}
		if err := uc.refreshRepo.RevokeAllForUser(txCtx, userID); err != nil {
			return err
		}
		return uc.refreshRepo.Create(txCtx, rt)
	}); err != nil {
		return nil, err
	}

	return &PassengerActivateOutput{
		AccessToken:  accessToken,
		RefreshToken: rawRefresh,
	}, nil
}

// GenerateActivationCode creates a new one-time activation code for a passenger.
// Called by module 07 (passenger creation) and by admin for reactivation.
// Returns the raw code (shown once to route_manager) and stores the bcrypt hash.
func GenerateActivationCode(ctx context.Context, userID uuid.UUID, activationRepo domain.PassengerActivationRepository) (string, error) {
	raw, err := generateRawCode(domain.ActivationCodeLength)
	if err != nil {
		return "", err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(raw), domain.BcryptCost)
	if err != nil {
		return "", err
	}

	if err := activationRepo.SetActivationCode(ctx, userID, string(hash)); err != nil {
		return "", err
	}

	return raw, nil
}

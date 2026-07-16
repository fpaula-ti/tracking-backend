package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/identity/domain"
)

// LogoutUseCase revokes the active refresh token for the authenticated user.
type LogoutUseCase struct {
	refreshRepo domain.RefreshTokenRepository
}

func NewLogoutUseCase(refreshRepo domain.RefreshTokenRepository) *LogoutUseCase {
	return &LogoutUseCase{refreshRepo: refreshRepo}
}

// Execute revokes the provided raw refresh token (or all tokens for the user if token not provided).
func (uc *LogoutUseCase) Execute(ctx context.Context, userID uuid.UUID, rawToken string) error {
	if rawToken != "" {
		h := sha256.Sum256([]byte(rawToken))
		hash := hex.EncodeToString(h[:])

		rt, err := uc.refreshRepo.GetByHash(ctx, hash)
		if err != nil {
			// Token not found — already revoked or invalid; logout is idempotent
			return nil
		}
		return uc.refreshRepo.Revoke(ctx, rt.ID)
	}

	// Fallback: revoke all active sessions for user
	return uc.refreshRepo.RevokeAllForUser(ctx, userID)
}

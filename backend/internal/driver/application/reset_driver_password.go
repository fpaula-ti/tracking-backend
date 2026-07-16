package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/driver/domain"
	identityapp "github.com/FlavioVilaca/tracking/internal/identity/application"
)

// ResetDriverPasswordUseCase generates a temporary password via module 02 (RN-06.6).
type ResetDriverPasswordUseCase struct {
	drivers domain.DriverRepository
	reset   *identityapp.AdminDriverResetPasswordUseCase
}

func NewResetDriverPasswordUseCase(
	drivers domain.DriverRepository,
	reset *identityapp.AdminDriverResetPasswordUseCase,
) *ResetDriverPasswordUseCase {
	return &ResetDriverPasswordUseCase{drivers: drivers, reset: reset}
}

func (uc *ResetDriverPasswordUseCase) Execute(ctx context.Context, tenantID, driverID uuid.UUID) (tempPassword string, err error) {
	d, err := uc.drivers.GetByID(ctx, tenantID, driverID)
	if err != nil {
		return "", err
	}
	pw, err := randomPassword(randomPasswordLen)
	if err != nil {
		return "", err
	}
	if err := uc.reset.Execute(ctx, identityapp.AdminDriverResetPasswordInput{
		DriverUserID: d.UserID,
		NewPassword:  pw,
	}); err != nil {
		return "", err
	}
	return pw, nil
}

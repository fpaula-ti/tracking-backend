package application

import (
	"context"

	"github.com/FlavioVilaca/tracking/internal/identity/domain"
)

// UpsertDeviceTokenInput holds the FCM token data from the mobile app.
type UpsertDeviceTokenInput struct {
	Token domain.DeviceToken
}

// UpsertDriverDeviceTokenUseCase persists the FCM token for a driver device.
type UpsertDriverDeviceTokenUseCase struct {
	deviceRepo domain.DeviceTokenRepository
}

func NewUpsertDriverDeviceTokenUseCase(deviceRepo domain.DeviceTokenRepository) *UpsertDriverDeviceTokenUseCase {
	return &UpsertDriverDeviceTokenUseCase{deviceRepo: deviceRepo}
}

func (uc *UpsertDriverDeviceTokenUseCase) Execute(ctx context.Context, in UpsertDeviceTokenInput) error {
	return uc.deviceRepo.UpsertDriverToken(ctx, &in.Token)
}

// UpsertPassengerDeviceTokenUseCase persists the FCM token for a passenger device.
// One active token per passenger (UNIQUE on user_id).
type UpsertPassengerDeviceTokenUseCase struct {
	deviceRepo domain.DeviceTokenRepository
}

func NewUpsertPassengerDeviceTokenUseCase(deviceRepo domain.DeviceTokenRepository) *UpsertPassengerDeviceTokenUseCase {
	return &UpsertPassengerDeviceTokenUseCase{deviceRepo: deviceRepo}
}

func (uc *UpsertPassengerDeviceTokenUseCase) Execute(ctx context.Context, in UpsertDeviceTokenInput) error {
	return uc.deviceRepo.UpsertPassengerToken(ctx, &in.Token)
}

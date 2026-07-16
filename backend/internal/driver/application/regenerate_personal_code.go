package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/driver/domain"
	identitydomain "github.com/FlavioVilaca/tracking/internal/identity/domain"
)

// RegeneratePersonalCodeUseCase assigns a new personal code (RN-06.5).
type RegeneratePersonalCodeUseCase struct {
	drivers domain.DriverRepository
	creds   identitydomain.DriverCredentialsRepository
}

func NewRegeneratePersonalCodeUseCase(
	drivers domain.DriverRepository,
	creds identitydomain.DriverCredentialsRepository,
) *RegeneratePersonalCodeUseCase {
	return &RegeneratePersonalCodeUseCase{drivers: drivers, creds: creds}
}

func (uc *RegeneratePersonalCodeUseCase) Execute(ctx context.Context, tenantID, driverID uuid.UUID) (newCode string, err error) {
	d, err := uc.drivers.GetByID(ctx, tenantID, driverID)
	if err != nil {
		return "", err
	}
	tenantCode, err := uc.drivers.ResolveTenantDocumentCode(ctx, tenantID)
	if err != nil {
		return "", err
	}
	if len(tenantCode) > 20 {
		tenantCode = tenantCode[:20]
	}

	for i := 0; i < personalCodeMaxAttempts; i++ {
		code, err := GeneratePersonalCode()
		if err != nil {
			return "", err
		}
		taken, err := uc.creds.PersonalCodeTaken(ctx, tenantCode, code)
		if err != nil {
			return "", err
		}
		if taken {
			continue
		}
		if err := uc.creds.UpdatePersonalCode(ctx, d.UserID, code); err != nil {
			return "", err
		}
		return code, nil
	}
	return "", &domain.ValidationError{Field: "personal_code", Rule: "collision", Message: "could not allocate a unique personal code"}
}

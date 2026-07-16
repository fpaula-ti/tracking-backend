package application

import (
	"context"
	"crypto/rand"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/FlavioVilaca/tracking/internal/driver/domain"
	identitydomain "github.com/FlavioVilaca/tracking/internal/identity/domain"
)

const randomPasswordLen = 12
const personalCodeMaxAttempts = 30

// CreateDriverInput is the admin payload to register a driver.
type CreateDriverInput struct {
	TenantID            uuid.UUID
	Name                string
	Document            *string
	CNHNumber           *string
	CNHExpiry           *time.Time
	Email               *string
	Phone               *string
	AddressStreet       *string
	AddressNumber       *string
	AddressNeighborhood *string
	AddressCity         *string
	AddressState        *string
	BaseLat             *float64
	BaseLng             *float64
	Notes               *string
}

// CreateDriverOutput returns the created profile and one-time personal code (modulo-motoristas.md).
type CreateDriverOutput struct {
	Driver       *domain.Driver
	PersonalCode string
}

// CreateDriverUseCase orchestrates user + credentials + driver (RN-06.5, dados-gestao-motoristas.md).
type CreateDriverUseCase struct {
	drivers domain.DriverRepository
	users   identitydomain.UserRepository
	creds   identitydomain.DriverCredentialsRepository
}

func NewCreateDriverUseCase(
	drivers domain.DriverRepository,
	users identitydomain.UserRepository,
	creds identitydomain.DriverCredentialsRepository,
) *CreateDriverUseCase {
	return &CreateDriverUseCase{drivers: drivers, users: users, creds: creds}
}

func (uc *CreateDriverUseCase) Execute(ctx context.Context, in CreateDriverInput) (*CreateDriverOutput, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, &domain.ValidationError{Field: "name", Rule: "required", Message: "name is required"}
	}
	if err := ValidateBaseCoordinates(in.BaseLat, in.BaseLng); err != nil {
		return nil, err
	}

	tenantCode, err := uc.drivers.ResolveTenantDocumentCode(ctx, in.TenantID)
	if err != nil {
		return nil, err
	}
	if len(tenantCode) > 20 {
		tenantCode = tenantCode[:20]
	}

	driverRoleID, _, err := uc.users.GetRoleByName(ctx, "driver")
	if err != nil {
		return nil, err
	}

	var personalCode string
	for i := 0; i < personalCodeMaxAttempts; i++ {
		code, err := GeneratePersonalCode()
		if err != nil {
			return nil, err
		}
		taken, err := uc.creds.PersonalCodeTaken(ctx, tenantCode, code)
		if err != nil {
			return nil, err
		}
		if !taken {
			personalCode = code
			break
		}
	}
	if personalCode == "" {
		return nil, &domain.ValidationError{Field: "personal_code", Rule: "collision", Message: "could not allocate a unique personal code"}
	}

	pw, err := randomPassword(randomPasswordLen)
	if err != nil {
		return nil, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(pw), identitydomain.BcryptCost)
	if err != nil {
		return nil, err
	}

	doc := normalizeOptionalString(in.Document)
	email := normalizeOptionalStringPtr(in.Email)
	phone := normalizeOptionalStringPtr(in.Phone)

	outIDs, err := uc.drivers.CreateDriverWithAuth(ctx, domain.CreateDriverAuthInput{
		TenantID:            in.TenantID,
		TenantCode:          tenantCode,
		Name:                name,
		Document:            doc,
		CNHNumber:           normalizeOptionalString(in.CNHNumber),
		CNHExpiry:           in.CNHExpiry,
		Email:               email,
		Phone:               phone,
		AddressStreet:       normalizeOptionalString(in.AddressStreet),
		AddressNumber:       normalizeOptionalString(in.AddressNumber),
		AddressNeighborhood: normalizeOptionalString(in.AddressNeighborhood),
		AddressCity:         normalizeOptionalString(in.AddressCity),
		AddressState:        normalizeOptionalString(in.AddressState),
		BaseLat:             in.BaseLat,
		BaseLng:             in.BaseLng,
		Notes:               normalizeOptionalString(in.Notes),
		PersonalCode:        personalCode,
		PasswordHash:        string(hash),
		DriverRoleID:        driverRoleID,
	})
	if err != nil {
		return nil, err
	}

	d, err := uc.drivers.GetByID(ctx, in.TenantID, outIDs.DriverID)
	if err != nil {
		return nil, err
	}
	return &CreateDriverOutput{Driver: d, PersonalCode: personalCode}, nil
}

func normalizeOptionalString(s *string) *string {
	if s == nil {
		return nil
	}
	t := strings.TrimSpace(*s)
	if t == "" {
		return nil
	}
	return &t
}

func normalizeOptionalStringPtr(s *string) *string {
	return normalizeOptionalString(s)
}

func randomPassword(n int) (string, error) {
	const charset = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	out := make([]byte, n)
	for i := range b {
		out[i] = charset[int(b[i])%len(charset)]
	}
	return string(out), nil
}

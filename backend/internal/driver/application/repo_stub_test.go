package application_test

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/driver/domain"
	identitydomain "github.com/FlavioVilaca/tracking/internal/identity/domain"
)

type stubRepo struct {
	tenantCode    string
	tenantCodeErr error

	createAuthOut domain.CreateDriverAuthOutput
	createAuthErr error

	getDriver *domain.Driver
	getErr    error

	listDrivers []domain.Driver
	listTotal   int
	listErr     error

	updateErr       error
	updateStatusErr error
	setInactiveErr  error

	plannedRoutes    int
	plannedRoutesErr error

	createCostErr    error
	getActiveCost    *domain.DriverMonthlyCost
	getActiveErr     error
	getCostByID      *domain.DriverMonthlyCost
	getCostByIDErr   error
	listCosts        []domain.DriverMonthlyCost
	listCostsErr     error
	correctLedgerOut *domain.DriverMonthlyCost
	correctLedgerErr error
}

func (s *stubRepo) CreateDriverWithAuth(_ context.Context, _ domain.CreateDriverAuthInput) (domain.CreateDriverAuthOutput, error) {
	if s.createAuthErr != nil {
		return domain.CreateDriverAuthOutput{}, s.createAuthErr
	}
	return s.createAuthOut, nil
}

func (s *stubRepo) ResolveTenantDocumentCode(_ context.Context, _ uuid.UUID) (string, error) {
	if s.tenantCodeErr != nil {
		return "", s.tenantCodeErr
	}
	if s.tenantCode != "" {
		return s.tenantCode, nil
	}
	return "11222333000181", nil
}

func (s *stubRepo) GetByID(_ context.Context, _, _ uuid.UUID) (*domain.Driver, error) {
	if s.getErr != nil {
		return nil, s.getErr
	}
	return s.getDriver, nil
}

func (s *stubRepo) GetByUserID(_ context.Context, _, _ uuid.UUID) (*domain.Driver, error) {
	return s.getDriver, s.getErr
}

func (s *stubRepo) List(_ context.Context, _ domain.DriverFilter) ([]domain.Driver, int, error) {
	if s.listErr != nil {
		return nil, 0, s.listErr
	}
	return s.listDrivers, s.listTotal, nil
}

func (s *stubRepo) Update(_ context.Context, d *domain.Driver) error {
	if s.updateErr != nil {
		return s.updateErr
	}
	if s.getDriver != nil {
		*s.getDriver = *d
	}
	return nil
}

func (s *stubRepo) UpdateStatus(_ context.Context, _, _ uuid.UUID, to domain.DriverStatus) error {
	if s.updateStatusErr != nil {
		return s.updateStatusErr
	}
	if s.getDriver != nil {
		s.getDriver.Status = to
	}
	return nil
}

func (s *stubRepo) HasActivePlannedRoutes(_ context.Context, _, _ uuid.UUID) (int, error) {
	if s.plannedRoutesErr != nil {
		return 0, s.plannedRoutesErr
	}
	return s.plannedRoutes, nil
}

func (s *stubRepo) SetInactiveRevokeTokens(_ context.Context, _, _ uuid.UUID, _ uuid.UUID) error {
	if s.setInactiveErr != nil {
		return s.setInactiveErr
	}
	if s.getDriver != nil {
		s.getDriver.Status = domain.DriverStatusInactive
	}
	return nil
}

func (s *stubRepo) Create(_ context.Context, c *domain.DriverMonthlyCost) error {
	if s.createCostErr != nil {
		return s.createCostErr
	}
	c.CreatedAt = time.Now().UTC()
	return nil
}

func (s *stubRepo) GetActive(_ context.Context, _, _ uuid.UUID, _ string) (*domain.DriverMonthlyCost, error) {
	return s.getActiveCost, s.getActiveErr
}

func (s *stubRepo) GetMonthlyCostByID(_ context.Context, _, _ uuid.UUID) (*domain.DriverMonthlyCost, error) {
	return s.getCostByID, s.getCostByIDErr
}

func (s *stubRepo) ListByDriver(_ context.Context, _, _ uuid.UUID, _ *int, _ bool) ([]domain.DriverMonthlyCost, error) {
	return s.listCosts, s.listCostsErr
}

func (s *stubRepo) CorrectLedger(_ context.Context, _, _, _ uuid.UUID, _ string, _ string, _ *string, _ uuid.UUID) (*domain.DriverMonthlyCost, error) {
	return s.correctLedgerOut, s.correctLedgerErr
}

type stubUserRepo struct {
	roleID  uuid.UUID
	roleErr error
}

func (s *stubUserRepo) GetRoleByName(_ context.Context, _ string) (uuid.UUID, string, error) {
	if s.roleErr != nil {
		return uuid.UUID{}, "", s.roleErr
	}
	if s.roleID == uuid.Nil {
		s.roleID = uuid.New()
	}
	return s.roleID, "tenant", nil
}

func (s *stubUserRepo) Create(context.Context, *identitydomain.User) error { return nil }
func (s *stubUserRepo) GetByID(context.Context, uuid.UUID) (*identitydomain.User, error) {
	return nil, nil
}
func (s *stubUserRepo) GetByEmail(context.Context, string) (*identitydomain.User, error) {
	return nil, nil
}
func (s *stubUserRepo) GetByCognitoSub(context.Context, string) (*identitydomain.User, error) {
	return nil, nil
}
func (s *stubUserRepo) CountUsersWithEmailInTenant(context.Context, uuid.UUID, string) (int, error) {
	return 0, nil
}
func (s *stubUserRepo) UpdateStatus(context.Context, uuid.UUID, identitydomain.UserStatus) error {
	return nil
}
func (s *stubUserRepo) UpdateLastLogin(context.Context, uuid.UUID) error { return nil }
func (s *stubUserRepo) AssignRole(context.Context, uuid.UUID, uuid.UUID, *uuid.UUID) error {
	return nil
}
func (s *stubUserRepo) ListOfficeUsersWithRoles(context.Context, uuid.UUID, *string, *string, int, int) ([]identitydomain.OfficeUserWithRoles, int, error) {
	return nil, 0, nil
}
func (s *stubUserRepo) GetOfficeUserWithRoles(context.Context, uuid.UUID, uuid.UUID) (*identitydomain.OfficeUserWithRoles, error) {
	return nil, nil
}
func (s *stubUserRepo) UpdateUserEmailPhone(context.Context, uuid.UUID, uuid.UUID, *string, *string, *string) error {
	return nil
}
func (s *stubUserRepo) CountOtherUsersWithEmailInTenant(context.Context, uuid.UUID, uuid.UUID, string) (int, error) {
	return 0, nil
}
func (s *stubUserRepo) ListOfficeRoleCatalog(context.Context, string) ([]identitydomain.RoleCatalogEntry, error) {
	return nil, nil
}
func (s *stubUserRepo) RemoveUserRoleByRoleName(context.Context, uuid.UUID, uuid.UUID, string) error {
	return nil
}
func (s *stubUserRepo) ListOfficeRoleNamesForUser(context.Context, uuid.UUID, uuid.UUID) ([]string, error) {
	return nil, nil
}
func (s *stubUserRepo) CountActiveTenantAdmins(context.Context, uuid.UUID) (int, error) {
	return 0, nil
}
func (s *stubUserRepo) UserHasRoleName(context.Context, uuid.UUID, uuid.UUID, string) (bool, error) {
	return false, nil
}

type stubCredRepo struct {
	cred          *identitydomain.DriverCredentials
	taken         bool
	takenErr      error
	updateCodeErr error
}

func (s *stubCredRepo) GetByUserID(_ context.Context, id uuid.UUID) (*identitydomain.DriverCredentials, error) {
	if s.cred != nil && s.cred.UserID == id {
		return s.cred, nil
	}
	return nil, identitydomain.ErrInvalidCredentials
}

func (s *stubCredRepo) PersonalCodeTaken(_ context.Context, _, _ string) (bool, error) {
	return s.taken, s.takenErr
}
func (s *stubCredRepo) UpdatePersonalCode(context.Context, uuid.UUID, string) error {
	return s.updateCodeErr
}
func (s *stubCredRepo) Create(context.Context, *identitydomain.DriverCredentials) error { return nil }
func (s *stubCredRepo) GetByLogin(context.Context, string, string) (*identitydomain.DriverCredentials, error) {
	return nil, nil
}
func (s *stubCredRepo) IncrementFailedAttempts(context.Context, uuid.UUID) (int, error) {
	return 0, nil
}
func (s *stubCredRepo) SetLocked(context.Context, uuid.UUID, *time.Time) error { return nil }
func (s *stubCredRepo) ResetFailedAttempts(context.Context, uuid.UUID) error   { return nil }
func (s *stubCredRepo) UpdatePassword(context.Context, uuid.UUID, string, bool) error {
	return nil
}

func sampleDriver(tenantID, id uuid.UUID) *domain.Driver {
	return &domain.Driver{
		ID:       id,
		TenantID: tenantID,
		UserID:   uuid.New(),
		Name:     "Test Driver",
		Status:   domain.DriverStatusActive,
	}
}

package application

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/uuid"

	auditdomain "github.com/FlavioVilaca/tracking/internal/audit/domain"
	"github.com/FlavioVilaca/tracking/internal/identity/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
)

// ─── List office users ─────────────────────────────────────────────

type ListOfficeUsersInput struct {
	TenantID     uuid.UUID
	RoleFilter   *string
	StatusFilter *string
	Page         int
	PageSize     int
}

type ListOfficeUsersOutput struct {
	Items      []domain.OfficeUserWithRoles
	TotalItems int
}

type ListOfficeUsersUseCase struct {
	users domain.UserRepository
}

func NewListOfficeUsersUseCase(users domain.UserRepository) *ListOfficeUsersUseCase {
	return &ListOfficeUsersUseCase{users: users}
}

func (uc *ListOfficeUsersUseCase) Execute(ctx context.Context, in ListOfficeUsersInput) (*ListOfficeUsersOutput, error) {
	page := in.Page
	if page < 1 {
		page = 1
	}
	ps := in.PageSize
	if ps < 1 {
		ps = 20
	}
	if ps > 100 {
		ps = 100
	}
	offset := (page - 1) * ps

	var rf, sf *string
	if in.RoleFilter != nil && strings.TrimSpace(*in.RoleFilter) != "" {
		s := strings.TrimSpace(*in.RoleFilter)
		rf = &s
	}
	if in.StatusFilter != nil && strings.TrimSpace(*in.StatusFilter) != "" {
		s := strings.TrimSpace(*in.StatusFilter)
		sf = &s
	}

	items, total, err := uc.users.ListOfficeUsersWithRoles(ctx, in.TenantID, rf, sf, ps, offset)
	if err != nil {
		return nil, err
	}
	return &ListOfficeUsersOutput{Items: items, TotalItems: total}, nil
}

// ─── Get office user ───────────────────────────────────────────────

type GetOfficeUserUseCase struct {
	users domain.UserRepository
}

func NewGetOfficeUserUseCase(users domain.UserRepository) *GetOfficeUserUseCase {
	return &GetOfficeUserUseCase{users: users}
}

func (uc *GetOfficeUserUseCase) Execute(ctx context.Context, tenantID, userID uuid.UUID) (*domain.OfficeUserWithRoles, error) {
	return uc.users.GetOfficeUserWithRoles(ctx, tenantID, userID)
}

// ─── List tenant roles (dropdown) ─────────────────────────────────

type ListTenantRolesUseCase struct {
	users domain.UserRepository
}

func NewListTenantRolesUseCase(users domain.UserRepository) *ListTenantRolesUseCase {
	return &ListTenantRolesUseCase{users: users}
}

func (uc *ListTenantRolesUseCase) Execute(ctx context.Context, scope string) ([]domain.RoleCatalogEntry, error) {
	return uc.users.ListOfficeRoleCatalog(ctx, scope)
}

// ─── Update office user (email/phone only; name immutable) ─────────

type UpdateOfficeUserInput struct {
	TenantID uuid.UUID
	UserID   uuid.UUID
	Email    *string
	Phone    *string
	Sector   *string
}

type UpdateOfficeUserUseCase struct {
	users domain.UserRepository
}

func NewUpdateOfficeUserUseCase(users domain.UserRepository) *UpdateOfficeUserUseCase {
	return &UpdateOfficeUserUseCase{users: users}
}

func (uc *UpdateOfficeUserUseCase) Execute(ctx context.Context, in UpdateOfficeUserInput) (*domain.OfficeUserWithRoles, error) {
	if in.Email == nil && in.Phone == nil && in.Sector == nil {
		return nil, &domain.ValidationError{Field: "body", Rule: "required", Message: "at least one of email, phone or sector must be provided"}
	}

	var emailPtr *string
	if in.Email != nil {
		e := strings.TrimSpace(strings.ToLower(*in.Email))
		if e == "" {
			return nil, &domain.ValidationError{Field: "email", Rule: "required", Message: "email is required"}
		}
		n, err := uc.users.CountOtherUsersWithEmailInTenant(ctx, in.TenantID, in.UserID, e)
		if err != nil {
			return nil, err
		}
		if n > 0 {
			return nil, &domain.ConflictUserError{Field: "email"}
		}
		emailPtr = &e
	}

	var phonePtr *string
	if in.Phone != nil {
		p := strings.TrimSpace(*in.Phone)
		phonePtr = &p
	}

	var sectorPtr *string
	if in.Sector != nil {
		s := strings.TrimSpace(*in.Sector)
		if len(s) > 120 {
			return nil, &domain.ValidationError{Field: "sector", Rule: "max_length", Message: "sector must be at most 120 characters"}
		}
		sectorPtr = &s
	}

	if err := uc.users.UpdateUserEmailPhone(ctx, in.TenantID, in.UserID, emailPtr, phonePtr, sectorPtr); err != nil {
		return nil, err
	}
	return uc.users.GetOfficeUserWithRoles(ctx, in.TenantID, in.UserID)
}

// ─── Patch status ──────────────────────────────────────────────────

type PatchOfficeUserStatusInput struct {
	TenantID  uuid.UUID
	UserID    uuid.UUID
	NewStatus domain.UserStatus
}

type PatchOfficeUserStatusUseCase struct {
	users domain.UserRepository
}

func NewPatchOfficeUserStatusUseCase(users domain.UserRepository) *PatchOfficeUserStatusUseCase {
	return &PatchOfficeUserStatusUseCase{users: users}
}

func (uc *PatchOfficeUserStatusUseCase) Execute(ctx context.Context, in PatchOfficeUserStatusInput) (*domain.OfficeUserWithRoles, error) {
	if in.NewStatus != domain.UserStatusActive && in.NewStatus != domain.UserStatusInactive {
		return nil, &domain.ValidationError{Field: "status", Rule: "invalid", Message: "status must be active or inactive"}
	}

	if in.NewStatus == domain.UserStatusInactive {
		has, err := uc.users.UserHasRoleName(ctx, in.TenantID, in.UserID, "tenant_admin")
		if err != nil {
			return nil, err
		}
		if has {
			n, err := uc.users.CountActiveTenantAdmins(ctx, in.TenantID)
			if err != nil {
				return nil, err
			}
			if n <= 1 {
				return nil, domain.ErrLastTenantAdmin
			}
		}
	}

	if err := uc.users.UpdateStatus(ctx, in.UserID, in.NewStatus); err != nil {
		return nil, err
	}
	return uc.users.GetOfficeUserWithRoles(ctx, in.TenantID, in.UserID)
}

// ─── Assign role ───────────────────────────────────────────────────

type AssignOfficeUserRoleInput struct {
	TenantID uuid.UUID
	UserID   uuid.UUID
	RoleName string
}

type AssignOfficeUserRoleUseCase struct {
	users domain.UserRepository
	audit auditdomain.Recorder
}

func NewAssignOfficeUserRoleUseCase(users domain.UserRepository, audit auditdomain.Recorder) *AssignOfficeUserRoleUseCase {
	return &AssignOfficeUserRoleUseCase{users: users, audit: audit}
}

func (uc *AssignOfficeUserRoleUseCase) Execute(ctx context.Context, in AssignOfficeUserRoleInput) error {
	roleName := strings.TrimSpace(in.RoleName)
	if roleName == "" {
		return &domain.ValidationError{Field: "role_name", Rule: "required", Message: "role_name is required"}
	}
	roleID, scope, err := uc.users.GetRoleByName(ctx, roleName)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return &domain.InvalidTargetRoleError{RoleName: roleName}
		}
		return err
	}
	if scope != "tenant" {
		return &domain.InvalidTargetRoleError{RoleName: roleName}
	}
	if roleName == "driver" || roleName == "passenger" {
		return &domain.InvalidTargetRoleError{RoleName: roleName}
	}
	has, err := uc.users.UserHasRoleName(ctx, in.TenantID, in.UserID, roleName)
	if err != nil {
		return err
	}
	if has {
		return &domain.ConflictUserError{Field: "role_name"}
	}
	tenantPtr := in.TenantID
	if err := uc.users.AssignRole(ctx, in.UserID, roleID, &tenantPtr); err != nil {
		return err
	}
	if uc.audit != nil {
		uid := middleware.UserIDFromContext(ctx)
		role := middleware.UserRoleFromContext(ctx)
		tid := in.TenantID
		diff, _ := json.Marshal(map[string]any{"assigned_role": roleName, "target_user_id": in.UserID.String()})
		uc.audit.Record(ctx, auditdomain.Event{
			TenantID:      &tid,
			ActorUserID:   uid,
			ActorRole:     role,
			Action:        "role_change",
			EntityType:    "user_role",
			EntityID:      &in.UserID,
			DiffJSON:      diff,
			CorrelationID: middleware.CorrelationIDFromContext(ctx),
		})
	}
	return nil
}

// ─── Remove role ───────────────────────────────────────────────────

type RemoveOfficeUserRoleInput struct {
	TenantID uuid.UUID
	UserID   uuid.UUID
	RoleName string
}

type RemoveOfficeUserRoleUseCase struct {
	users domain.UserRepository
	audit auditdomain.Recorder
}

func NewRemoveOfficeUserRoleUseCase(users domain.UserRepository, audit auditdomain.Recorder) *RemoveOfficeUserRoleUseCase {
	return &RemoveOfficeUserRoleUseCase{users: users, audit: audit}
}

func (uc *RemoveOfficeUserRoleUseCase) Execute(ctx context.Context, in RemoveOfficeUserRoleInput) error {
	roleName := strings.TrimSpace(in.RoleName)
	if roleName == "" {
		return &domain.ValidationError{Field: "role_name", Rule: "required", Message: "role_name is required"}
	}
	if roleName == "tenant_admin" {
		has, err := uc.users.UserHasRoleName(ctx, in.TenantID, in.UserID, "tenant_admin")
		if err != nil {
			return err
		}
		if has {
			n, err := uc.users.CountActiveTenantAdmins(ctx, in.TenantID)
			if err != nil {
				return err
			}
			if n <= 1 {
				return domain.ErrLastTenantAdmin
			}
		}
	}
	if err := uc.users.RemoveUserRoleByRoleName(ctx, in.TenantID, in.UserID, roleName); err != nil {
		return err
	}
	if uc.audit != nil {
		uid := middleware.UserIDFromContext(ctx)
		role := middleware.UserRoleFromContext(ctx)
		tid := in.TenantID
		diff, _ := json.Marshal(map[string]any{"removed_role": roleName, "target_user_id": in.UserID.String()})
		uc.audit.Record(ctx, auditdomain.Event{
			TenantID:      &tid,
			ActorUserID:   uid,
			ActorRole:     role,
			Action:        "role_change",
			EntityType:    "user_role",
			EntityID:      &in.UserID,
			DiffJSON:      diff,
			CorrelationID: middleware.CorrelationIDFromContext(ctx),
		})
	}
	return nil
}

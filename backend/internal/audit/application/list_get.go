package application

import (
	"context"

	auditdomain "github.com/FlavioVilaca/tracking/internal/audit/domain"
	"github.com/google/uuid"
)

type ListAuditLogsUseCase struct {
	repo auditdomain.Repository
}

func NewListAuditLogsUseCase(repo auditdomain.Repository) *ListAuditLogsUseCase {
	return &ListAuditLogsUseCase{repo: repo}
}

func (uc *ListAuditLogsUseCase) Execute(ctx context.Context, f auditdomain.ListFilter, page, perPage int) ([]auditdomain.AuditLog, int64, error) {
	if uc == nil || uc.repo == nil {
		return nil, 0, nil
	}
	if page < 1 {
		page = 1
	}
	if perPage < 1 {
		perPage = 25
	}
	if perPage > 100 {
		perPage = 100
	}
	return uc.repo.List(ctx, f, page, perPage)
}

type GetAuditLogUseCase struct {
	repo auditdomain.Repository
}

func NewGetAuditLogUseCase(repo auditdomain.Repository) *GetAuditLogUseCase {
	return &GetAuditLogUseCase{repo: repo}
}

func (uc *GetAuditLogUseCase) Execute(ctx context.Context, id uuid.UUID) (auditdomain.AuditLog, error) {
	if uc == nil || uc.repo == nil {
		return auditdomain.AuditLog{}, auditdomain.ErrAuditLogNotFound
	}
	return uc.repo.GetByID(ctx, id)
}

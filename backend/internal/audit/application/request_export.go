package application

import (
	"context"
	"encoding/json"

	auditdomain "github.com/FlavioVilaca/tracking/internal/audit/domain"
	"github.com/google/uuid"
)

// RequestAuditExportInput is validated export request (filters subset).
type RequestAuditExportInput struct {
	TenantID     *uuid.UUID // effective tenant for export scope (JWT tenant or platform filter)
	ActorUserID  uuid.UUID
	ActorRole    string
	Format       string
	FromTS       *string
	ToTS         *string
	EntityType   *string
	FilterTenant *uuid.UUID // platform-only: narrow to tenant
}

type RequestAuditExportOutput struct {
	ExportRequestID uuid.UUID
	AuditEventID    uuid.UUID
}

type RequestAuditExportUseCase struct {
	syncer auditdomain.SyncRecorder
}

func NewRequestAuditExportUseCase(syncer auditdomain.SyncRecorder) *RequestAuditExportUseCase {
	return &RequestAuditExportUseCase{syncer: syncer}
}

func (uc *RequestAuditExportUseCase) Execute(ctx context.Context, in RequestAuditExportInput) (RequestAuditExportOutput, error) {
	if uc == nil || uc.syncer == nil {
		return RequestAuditExportOutput{}, nil
	}
	if in.Format != "csv" {
		return RequestAuditExportOutput{}, &ValidationError{Message: "format must be csv"}
	}
	exportID := uuid.New()
	diff, _ := json.Marshal(map[string]any{
		"export_request_id": exportID.String(),
		"format":            in.Format,
		"from_ts":           in.FromTS,
		"to_ts":             in.ToTS,
		"entity_type":       in.EntityType,
		"filter_tenant_id":  nullableUUIDStr(in.FilterTenant),
	})
	ev := auditdomain.Event{
		TenantID:      in.TenantID,
		ActorUserID:   in.ActorUserID,
		ActorRole:     in.ActorRole,
		Action:        "export",
		EntityType:    "audit_logs",
		EntityID:      &exportID,
		DiffJSON:      diff,
		CorrelationID: "",
	}
	auditID, err := uc.syncer.RecordSync(ctx, ev)
	if err != nil {
		return RequestAuditExportOutput{}, err
	}
	return RequestAuditExportOutput{ExportRequestID: exportID, AuditEventID: auditID}, nil
}

type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

func nullableUUIDStr(id *uuid.UUID) any {
	if id == nil {
		return nil
	}
	return id.String()
}

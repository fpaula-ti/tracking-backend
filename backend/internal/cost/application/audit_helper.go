package application

import (
	"context"
	"encoding/json"

	auditdomain "github.com/FlavioVilaca/tracking/internal/audit/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
	"github.com/google/uuid"
)

func recordCostAudit(ctx context.Context, rec auditdomain.Recorder, tenantID, createdBy uuid.UUID, entityID uuid.UUID, eventType string, extra map[string]any) {
	if rec == nil {
		return
	}
	role := middleware.UserRoleFromContext(ctx)
	if extra == nil {
		extra = map[string]any{}
	}
	extra["event_type"] = eventType
	diff, _ := json.Marshal(extra)
	tid := tenantID
	eid := entityID
	rec.Record(ctx, auditdomain.Event{
		TenantID:      &tid,
		ActorUserID:   createdBy,
		ActorRole:     role,
		Action:        "create",
		EntityType:    "cost_event",
		EntityID:      &eid,
		DiffJSON:      diff,
		CorrelationID: middleware.CorrelationIDFromContext(ctx),
	})
}

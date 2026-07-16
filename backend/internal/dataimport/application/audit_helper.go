package application

import (
	"context"
	"encoding/json"

	auditdomain "github.com/FlavioVilaca/tracking/internal/audit/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
	"github.com/google/uuid"
)

func RecordImportAudit(
	ctx context.Context,
	rec auditdomain.Recorder,
	tenantID uuid.UUID,
	entityID *uuid.UUID,
	diff map[string]any,
) {
	if rec == nil {
		return
	}
	payload, _ := json.Marshal(diff)
	role := middleware.UserRoleFromContext(ctx)
	actorID := middleware.UserIDFromContext(ctx)
	rec.Record(ctx, auditdomain.Event{
		TenantID:      &tenantID,
		ActorUserID:   actorID,
		ActorRole:     role,
		Action:        "import.execute",
		EntityType:    "data_import",
		EntityID:      entityID,
		DiffJSON:      payload,
		CorrelationID: middleware.CorrelationIDFromContext(ctx),
	})
}

package application_test

import (
	"context"
	"testing"

	auditdomain "github.com/FlavioVilaca/tracking/internal/audit/domain"
	"github.com/FlavioVilaca/tracking/internal/dataimport/application"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type auditRecorderStub struct {
	events []auditdomain.Event
}

func (s *auditRecorderStub) Record(_ context.Context, event auditdomain.Event) {
	s.events = append(s.events, event)
}

func TestRecordImportAudit_NilRecorder_NoPanic(t *testing.T) {
	application.RecordImportAudit(context.Background(), nil, uuid.New(), nil, map[string]any{"entity": "vehicles"})
}

func TestRecordImportAudit_RecordsEvent(t *testing.T) {
	rec := &auditRecorderStub{}
	tenantID := uuid.New()
	userID := uuid.New()
	ctx := middleware.WithTenantID(context.Background(), tenantID)
	ctx = middleware.WithUserID(ctx, userID)
	ctx = middleware.WithUserRole(ctx, "tenant_admin")

	application.RecordImportAudit(ctx, rec, tenantID, nil, map[string]any{"entity": "passengers", "created": 2})

	require.Len(t, rec.events, 1)
	require.Equal(t, "import.execute", rec.events[0].Action)
	require.Equal(t, "data_import", rec.events[0].EntityType)
}

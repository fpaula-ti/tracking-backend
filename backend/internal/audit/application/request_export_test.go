package application

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestRequestAuditExportUseCase_invalidFormat(t *testing.T) {
	t.Parallel()
	uc := NewRequestAuditExportUseCase(&fakeAuditRepo{})
	_, err := uc.Execute(context.Background(), RequestAuditExportInput{
		ActorUserID: uuid.New(), ActorRole: "tenant_admin", Format: "pdf",
	})
	require.Error(t, err)
	var v *ValidationError
	require.ErrorAs(t, err, &v)
	require.Equal(t, "format must be csv", v.Error())
}

func TestRequestAuditExportUseCase_csvSuccess(t *testing.T) {
	t.Parallel()
	repo := &fakeAuditRepo{}
	uc := NewRequestAuditExportUseCase(repo)
	tid := uuid.New()
	from := "2026-01-01T00:00:00Z"
	filter := uuid.New()
	out, err := uc.Execute(context.Background(), RequestAuditExportInput{
		TenantID:     &tid,
		ActorUserID:  uuid.New(),
		ActorRole:    "tenant_admin",
		Format:       "csv",
		FromTS:       &from,
		FilterTenant: &filter,
	})
	require.NoError(t, err)
	require.NotEqual(t, uuid.Nil, out.ExportRequestID)
	require.NotEqual(t, uuid.Nil, out.AuditEventID)
	require.Len(t, repo.evs, 1)
	require.Equal(t, "export", repo.evs[0].Action)
}

func TestValidationError_message(t *testing.T) {
	t.Parallel()
	err := &ValidationError{Message: "bad"}
	require.Equal(t, "bad", err.Error())
}

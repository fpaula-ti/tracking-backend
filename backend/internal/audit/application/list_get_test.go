package application

import (
	"context"
	"testing"

	auditdomain "github.com/FlavioVilaca/tracking/internal/audit/domain"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestListAuditLogsUseCase_nilReturnsEmpty(t *testing.T) {
	t.Parallel()
	var uc *ListAuditLogsUseCase
	items, total, err := uc.Execute(context.Background(), auditdomain.ListFilter{}, 1, 10)
	require.NoError(t, err)
	require.Nil(t, items)
	require.Zero(t, total)
}

func TestGetAuditLogUseCase_nilReturnsNotFound(t *testing.T) {
	t.Parallel()
	var uc *GetAuditLogUseCase
	_, err := uc.Execute(context.Background(), uuid.New())
	require.ErrorIs(t, err, auditdomain.ErrAuditLogNotFound)
}

type listRepoStub struct {
	page    int
	perPage int
}

func (l *listRepoStub) Insert(context.Context, auditdomain.Event) (uuid.UUID, error) {
	return uuid.Nil, nil
}
func (l *listRepoStub) List(_ context.Context, _ auditdomain.ListFilter, page, perPage int) ([]auditdomain.AuditLog, int64, error) {
	l.page = page
	l.perPage = perPage
	return nil, 0, nil
}
func (l *listRepoStub) GetByID(context.Context, uuid.UUID) (auditdomain.AuditLog, error) {
	return auditdomain.AuditLog{}, auditdomain.ErrAuditLogNotFound
}

func TestListAuditLogsUseCase_paginationDefaultsAndCaps(t *testing.T) {
	t.Parallel()
	repo := &listRepoStub{}
	uc := NewListAuditLogsUseCase(repo)
	_, _, err := uc.Execute(context.Background(), auditdomain.ListFilter{}, 0, 0)
	require.NoError(t, err)
	require.Equal(t, 1, repo.page)
	require.Equal(t, 25, repo.perPage)

	_, _, err = uc.Execute(context.Background(), auditdomain.ListFilter{}, 2, 200)
	require.NoError(t, err)
	require.Equal(t, 2, repo.page)
	require.Equal(t, 100, repo.perPage)
}

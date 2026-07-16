package application

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	auditdomain "github.com/FlavioVilaca/tracking/internal/audit/domain"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type fakeAuditRepo struct {
	mu  sync.Mutex
	evs []auditdomain.Event
	err error
}

func (f *fakeAuditRepo) Insert(_ context.Context, ev auditdomain.Event) (uuid.UUID, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return uuid.Nil, f.err
	}
	f.evs = append(f.evs, ev)
	return uuid.New(), nil
}

func (f *fakeAuditRepo) List(context.Context, auditdomain.ListFilter, int, int) ([]auditdomain.AuditLog, int64, error) {
	return nil, 0, nil
}

func (f *fakeAuditRepo) GetByID(context.Context, uuid.UUID) (auditdomain.AuditLog, error) {
	return auditdomain.AuditLog{}, auditdomain.ErrAuditLogNotFound
}

func (f *fakeAuditRepo) Record(context.Context, auditdomain.Event) {}

func (f *fakeAuditRepo) RecordSync(ctx context.Context, ev auditdomain.Event) (uuid.UUID, error) {
	return f.Insert(ctx, ev)
}

func TestService_Record_nilNoPanic(t *testing.T) {
	t.Parallel()
	var s *Service
	s.Record(context.Background(), auditdomain.Event{})
	NewService(nil, 1).Record(context.Background(), auditdomain.Event{})
}

func TestService_RecordSync_nilReturnsNilID(t *testing.T) {
	t.Parallel()
	var s *Service
	id, err := s.RecordSync(context.Background(), auditdomain.Event{})
	require.NoError(t, err)
	require.Equal(t, uuid.Nil, id)
}

func TestService_RecordSync_propagatesInsertError(t *testing.T) {
	t.Parallel()
	repo := &fakeAuditRepo{err: errors.New("db down")}
	s := NewService(repo, 4)
	_, err := s.RecordSync(context.Background(), auditdomain.Event{
		ActorUserID: uuid.New(), ActorRole: "tenant_admin", Action: "x", EntityType: "y",
		DiffJSON: json.RawMessage(`{}`),
	})
	require.Error(t, err)
}

func TestService_Record_masksEmailInDiff(t *testing.T) {
	t.Parallel()
	repo := &fakeAuditRepo{}
	s := NewService(repo, 256)
	t.Cleanup(func() { s.Close() })
	raw := json.RawMessage(`{"email":"a@b.com"}`)
	s.Record(context.Background(), auditdomain.Event{
		ActorUserID: uuid.New(), ActorRole: "tenant_admin", Action: "create",
		EntityType: "x", DiffJSON: raw,
	})
	require.Eventually(t, func() bool {
		repo.mu.Lock()
		defer repo.mu.Unlock()
		return len(repo.evs) == 1
	}, 2*time.Second, 10*time.Millisecond)
	repo.mu.Lock()
	defer repo.mu.Unlock()
	require.Contains(t, string(repo.evs[0].DiffJSON), `"email":"***"`)
}

func TestService_drain_insertErrorDoesNotPanic(t *testing.T) {
	t.Parallel()
	repo := &fakeAuditRepo{err: errors.New("fail")}
	s := NewService(repo, 256)
	s.Record(context.Background(), auditdomain.Event{
		ActorUserID: uuid.New(), ActorRole: "tenant_admin", Action: "x", EntityType: "y",
		DiffJSON: json.RawMessage(`{}`),
	})
	s.Close()
}

func TestService_Record_syncFallbackWhenBufferFull(t *testing.T) {
	t.Parallel()
	repo := &fakeAuditRepo{}
	s := NewService(repo, 1)
	s.ch <- auditdomain.Event{
		ActorUserID: uuid.New(), ActorRole: "tenant_admin", Action: "fill", EntityType: "x",
		DiffJSON: json.RawMessage(`{}`),
	}
	s.Record(context.Background(), auditdomain.Event{
		ActorUserID: uuid.New(), ActorRole: "tenant_admin", Action: "overflow", EntityType: "y",
		DiffJSON: json.RawMessage(`{}`),
	})
	require.Eventually(t, func() bool {
		repo.mu.Lock()
		defer repo.mu.Unlock()
		return len(repo.evs) >= 1
	}, 2*time.Second, 10*time.Millisecond)
}

func TestService_Close_nilNoPanic(t *testing.T) {
	t.Parallel()
	var s *Service
	s.Close()
}

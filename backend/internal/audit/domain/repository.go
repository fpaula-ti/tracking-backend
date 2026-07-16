package domain

import (
	"context"

	"github.com/google/uuid"
)

// Repository persists audit rows (INSERT + read only).
type Repository interface {
	Insert(ctx context.Context, ev Event) (uuid.UUID, error)
	List(ctx context.Context, f ListFilter, page, perPage int) ([]AuditLog, int64, error)
	GetByID(ctx context.Context, id uuid.UUID) (AuditLog, error)
}

// Recorder is implemented by the async audit service (fire-and-forget).
type Recorder interface {
	Record(ctx context.Context, ev Event)
}

// SyncRecorder supports synchronous inserts (e.g. consolidation worker).
type SyncRecorder interface {
	Recorder
	RecordSync(ctx context.Context, ev Event) (uuid.UUID, error)
}

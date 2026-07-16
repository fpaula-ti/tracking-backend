package domain

import (
	"context"
	"io"
	"time"

	"github.com/google/uuid"
)

// ObjectStore uploads and verifies archived objects (implemented in platform/storage/s3).
type ObjectStore interface {
	Put(ctx context.Context, key string, body io.Reader, contentType string) (etag string, err error)
	Head(ctx context.Context, key string) (exists bool, etag string, err error)
	Get(ctx context.Context, key string) ([]byte, error)
}

// TrailReader lists and reads telemetry trail rows eligible for archive.
type TrailReader interface {
	ListEligibleDays(ctx context.Context, cutoff time.Time, tenantFilter *uuid.UUID) ([]EligibleDay, error)
	FetchAllDayRows(ctx context.Context, tenantID uuid.UUID, dayStart time.Time) ([]ArchiveRow, error)
	CountDayRows(ctx context.Context, tenantID uuid.UUID, dayStart time.Time) (int64, error)
}

// PurgeStore removes archived rows from PostgreSQL.
type PurgeStore interface {
	DeleteDayRows(ctx context.Context, tenantID uuid.UUID, dayStart, dayEnd time.Time) (int64, error)
}

// ParquetPart is one encoded Parquet object ready for upload.
type ParquetPart struct {
	Key  string
	Body []byte
}

// ParquetEncoder writes trail rows to Parquet byte blobs.
type ParquetEncoder interface {
	EncodeParts(rows []ArchiveRow, maxRowsPerPart int, keyPrefix string) ([]ParquetPart, string, error)
}

// EmptyPartitionDropper removes empty monthly partitions wholly before cutoff.
type EmptyPartitionDropper interface {
	DropEmptyPartitions(ctx context.Context, cutoff time.Time) error
}

package application

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/telemetryarchive/domain"
)

// ArchiveDay archives one tenant/day to S3 and purges PostgreSQL after verification.
type ArchiveDay struct {
	Reader       domain.TrailReader
	Purge        domain.PurgeStore
	Store        domain.ObjectStore
	Encoder      domain.ParquetEncoder
	MaxRowsPerPart int
	DryRun       bool
}

// ArchiveDayResult summarizes one day archival.
type ArchiveDayResult struct {
	TenantID    uuid.UUID
	Day         time.Time
	RowCount    int64
	Skipped     bool
	DryRun      bool
	ObjectKeys  []string
}

func (uc *ArchiveDay) Run(ctx context.Context, tenantID uuid.UUID, day time.Time) (*ArchiveDayResult, error) {
	day = time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	manifestKey := domain.ManifestObjectKey(tenantID, day)

	if existing, err := uc.loadCompletedManifest(ctx, manifestKey); err != nil {
		return nil, err
	} else if existing != nil {
		return &ArchiveDayResult{
			TenantID: tenantID,
			Day:      day,
			RowCount: existing.RowCount,
			Skipped:  true,
		}, nil
	}

	rows, err := uc.Reader.FetchAllDayRows(ctx, tenantID, day)
	if err != nil {
		return nil, err
	}

	result := &ArchiveDayResult{
		TenantID: tenantID,
		Day:      day,
		RowCount: int64(len(rows)),
		DryRun:   uc.DryRun,
	}

	if uc.DryRun {
		slog.Info("telemetry archive dry-run day",
			"tenant_id", tenantID,
			"day", domain.DayLabel(day),
			"row_count", len(rows),
		)
		return result, nil
	}

	if len(rows) == 0 {
		return result, uc.writeCompletedManifest(ctx, tenantID, day, manifestKey, &domain.Manifest{
			TenantID:   tenantID,
			Day:        domain.DayLabel(day),
			Status:     domain.ManifestCompleted,
			RowCount:   0,
			ObjectKeys: nil,
			Checksum:   "",
			CompletedAt: ptrTime(time.Now().UTC()),
		})
	}

	keyPrefix := domain.ParquetObjectKeyPrefix(tenantID, day)
	parts, checksum, err := uc.Encoder.EncodeParts(rows, uc.MaxRowsPerPart, keyPrefix)
	if err != nil {
		return nil, err
	}

	uploading := &domain.Manifest{
		TenantID:   tenantID,
		Day:        domain.DayLabel(day),
		Status:     domain.ManifestUploading,
		RowCount:   int64(len(rows)),
		ObjectKeys: make([]string, 0, len(parts)),
		Checksum:   checksum,
	}
	if err := uc.putManifest(ctx, manifestKey, uploading); err != nil {
		return nil, err
	}

	etags := make([]string, 0, len(parts))
	for _, part := range parts {
		etag, err := uc.Store.Put(ctx, part.Key, bytes.NewReader(part.Body), "application/octet-stream")
		if err != nil {
			return nil, fmt.Errorf("upload %s: %w", part.Key, err)
		}
		uploading.ObjectKeys = append(uploading.ObjectKeys, part.Key)
		etags = append(etags, etag)
	}

	for _, key := range uploading.ObjectKeys {
		exists, _, err := uc.Store.Head(ctx, key)
		if err != nil {
			return nil, err
		}
		if !exists {
			return nil, fmt.Errorf("%w: missing %s", domain.ErrUploadVerifyFailed, key)
		}
	}

	dayEnd := day.AddDate(0, 0, 1)
	deleted, err := uc.Purge.DeleteDayRows(ctx, tenantID, day, dayEnd)
	if err != nil {
		return nil, err
	}
	if deleted != int64(len(rows)) {
		slog.Warn("telemetry archive purge row mismatch",
			"tenant_id", tenantID,
			"day", domain.DayLabel(day),
			"expected", len(rows),
			"deleted", deleted,
		)
	}

	completed := &domain.Manifest{
		TenantID:    tenantID,
		Day:         domain.DayLabel(day),
		Status:      domain.ManifestCompleted,
		RowCount:    int64(len(rows)),
		ObjectKeys:  uploading.ObjectKeys,
		Checksum:    checksum,
		ETags:       etags,
		CompletedAt: ptrTime(time.Now().UTC()),
	}
	if err := uc.writeCompletedManifest(ctx, tenantID, day, manifestKey, completed); err != nil {
		return nil, err
	}

	result.ObjectKeys = uploading.ObjectKeys
	slog.Info("telemetry archive day completed",
		"tenant_id", tenantID,
		"day", domain.DayLabel(day),
		"row_count", len(rows),
		"parts", len(parts),
	)
	return result, nil
}

func (uc *ArchiveDay) loadCompletedManifest(ctx context.Context, key string) (*domain.Manifest, error) {
	exists, _, err := uc.Store.Head(ctx, key)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, nil
	}
	data, err := uc.Store.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	m, err := domain.ParseManifest(data)
	if err != nil {
		return nil, err
	}
	if m.IsCompleted() {
		return m, nil
	}
	return nil, nil
}

func (uc *ArchiveDay) writeCompletedManifest(ctx context.Context, tenantID uuid.UUID, day time.Time, key string, m *domain.Manifest) error {
	return uc.putManifest(ctx, key, m)
}

func (uc *ArchiveDay) putManifest(ctx context.Context, key string, m *domain.Manifest) error {
	data, err := m.JSON()
	if err != nil {
		return err
	}
	_, err = uc.Store.Put(ctx, key, bytes.NewReader(data), "application/json")
	return err
}

func ptrTime(t time.Time) *time.Time {
	return &t
}

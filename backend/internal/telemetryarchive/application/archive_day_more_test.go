package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/telemetryarchive/domain"
	archiveinfra "github.com/FlavioVilaca/tracking/internal/telemetryarchive/infrastructure"
)

func TestArchiveDay_DryRun(t *testing.T) {
	tenantID := uuid.New()
	day := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	uc := &ArchiveDay{
		Reader: &fakeReader{rows: []domain.ArchiveRow{{ID: uuid.New()}}},
		Purge:  &fakePurge{},
		Store:  newFakeStore(),
		DryRun: true,
	}
	res, err := uc.Run(context.Background(), tenantID, day)
	require.NoError(t, err)
	require.True(t, res.DryRun)
	require.Equal(t, int64(1), res.RowCount)
}

func TestArchiveDay_EmptyDayWritesCompletedManifest(t *testing.T) {
	tenantID := uuid.New()
	day := time.Date(2026, 4, 2, 0, 0, 0, 0, time.UTC)
	store := newFakeStore()
	uc := &ArchiveDay{
		Reader:  &fakeReader{rows: nil},
		Purge:   &fakePurge{},
		Store:   store,
		Encoder: archiveinfra.NewParquetEncoder(),
	}
	res, err := uc.Run(context.Background(), tenantID, day)
	require.NoError(t, err)
	require.Equal(t, int64(0), res.RowCount)
	require.NotEmpty(t, store.objects[domain.ManifestObjectKey(tenantID, day)])
}

func TestArchiveDay_FetchRowsError(t *testing.T) {
	uc := &ArchiveDay{
		Reader: &fakeReader{fetchErr: errors.New("fetch fail")},
		Store:  newFakeStore(),
	}
	_, err := uc.Run(context.Background(), uuid.New(), time.Date(2026, 4, 3, 0, 0, 0, 0, time.UTC))
	require.Error(t, err)
}

func TestArchiveDay_UploadError(t *testing.T) {
	tenantID := uuid.New()
	day := time.Date(2026, 4, 4, 0, 0, 0, 0, time.UTC)
	row := domain.ArchiveRow{
		ID: uuid.New(), TenantID: tenantID, VehicleID: uuid.New(), JourneyID: uuid.New(),
		RecordedAt: day.Add(time.Hour), ReceivedAt: day.Add(time.Hour), Lat: 1, Lng: 2,
	}
	store := newFakeStore()
	store.putErr = errors.New("s3 put fail")
	uc := &ArchiveDay{
		Reader:  &fakeReader{rows: []domain.ArchiveRow{row}},
		Purge:   &fakePurge{},
		Store:   store,
		Encoder: archiveinfra.NewParquetEncoder(),
	}
	_, err := uc.Run(context.Background(), tenantID, day)
	require.Error(t, err)
}

func TestArchiveDay_IncompleteManifestNotSkipped(t *testing.T) {
	tenantID := uuid.New()
	day := time.Date(2026, 4, 5, 0, 0, 0, 0, time.UTC)
	store := newFakeStore()
	key := domain.ManifestObjectKey(tenantID, day)
	uploading := domain.Manifest{TenantID: tenantID, Day: domain.DayLabel(day), Status: domain.ManifestUploading}
	raw, _ := uploading.JSON()
	store.objects[key] = raw

	row := domain.ArchiveRow{
		ID: uuid.New(), TenantID: tenantID, VehicleID: uuid.New(), JourneyID: uuid.New(),
		RecordedAt: day.Add(2 * time.Hour), ReceivedAt: day.Add(2 * time.Hour), Lat: 1, Lng: 2,
	}
	purge := &fakePurge{}
	uc := &ArchiveDay{
		Reader:  &fakeReader{rows: []domain.ArchiveRow{row}},
		Purge:   purge,
		Store:   store,
		Encoder: archiveinfra.NewParquetEncoder(),
	}
	res, err := uc.Run(context.Background(), tenantID, day)
	require.NoError(t, err)
	require.False(t, res.Skipped)
	require.Equal(t, 1, purge.deletes)
}

func TestArchiveDay_ManifestHeadError(t *testing.T) {
	store := newFakeStore()
	store.headErr = errors.New("head fail")
	uc := &ArchiveDay{Reader: &fakeReader{}, Store: store}
	_, err := uc.Run(context.Background(), uuid.New(), time.Date(2026, 4, 6, 0, 0, 0, 0, time.UTC))
	require.Error(t, err)
}

func TestArchiveDay_ManifestParseError(t *testing.T) {
	tenantID := uuid.New()
	day := time.Date(2026, 4, 7, 0, 0, 0, 0, time.UTC)
	store := newFakeStore()
	store.objects[domain.ManifestObjectKey(tenantID, day)] = []byte("{bad")
	uc := &ArchiveDay{Reader: &fakeReader{}, Store: store}
	_, err := uc.Run(context.Background(), tenantID, day)
	require.Error(t, err)
}

func TestArchiveDay_PurgeMismatchStillCompletes(t *testing.T) {
	tenantID := uuid.New()
	day := time.Date(2026, 4, 8, 0, 0, 0, 0, time.UTC)
	row := domain.ArchiveRow{
		ID: uuid.New(), TenantID: tenantID, VehicleID: uuid.New(), JourneyID: uuid.New(),
		RecordedAt: day.Add(time.Hour), ReceivedAt: day.Add(time.Hour), Lat: 1, Lng: 2,
	}
	uc := &ArchiveDay{
		Reader:  &fakeReader{rows: []domain.ArchiveRow{row}},
		Purge:   &fakePurge{returnDeleted: 0},
		Store:   newFakeStore(),
		Encoder: archiveinfra.NewParquetEncoder(),
	}
	_, err := uc.Run(context.Background(), tenantID, day)
	require.NoError(t, err)
}

func TestArchiveDay_HeadErrorOnParquetKey(t *testing.T) {
	tenantID := uuid.New()
	day := time.Date(2026, 4, 9, 0, 0, 0, 0, time.UTC)
	row := domain.ArchiveRow{
		ID: uuid.New(), TenantID: tenantID, VehicleID: uuid.New(), JourneyID: uuid.New(),
		RecordedAt: day.Add(time.Hour), ReceivedAt: day.Add(time.Hour), Lat: 1, Lng: 2,
	}
	store := newFakeStore()
	store.headErrOnParquet = true
	uc := &ArchiveDay{
		Reader:  &fakeReader{rows: []domain.ArchiveRow{row}},
		Purge:   &fakePurge{},
		Store:   store,
		Encoder: archiveinfra.NewParquetEncoder(),
	}
	_, err := uc.Run(context.Background(), tenantID, day)
	require.Error(t, err)
}

package application

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/telemetryarchive/domain"
	archiveinfra "github.com/FlavioVilaca/tracking/internal/telemetryarchive/infrastructure"
)

func TestArchiveDay_SkipsCompletedManifest(t *testing.T) {
	tenantID := uuid.New()
	day := time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)
	store := newFakeStore()
	key := domain.ManifestObjectKey(tenantID, day)
	m := domain.Manifest{
		TenantID: tenantID,
		Day:      domain.DayLabel(day),
		Status:   domain.ManifestCompleted,
		RowCount: 3,
	}
	data, _ := m.JSON()
	store.objects[key] = data

	purge := &fakePurge{}
	uc := &ArchiveDay{
		Reader:         &fakeReader{rows: []domain.ArchiveRow{{TenantID: tenantID}}},
		Purge:          purge,
		Store:          store,
		Encoder:        archiveinfra.NewParquetEncoder(),
		MaxRowsPerPart: 1000,
	}

	res, err := uc.Run(context.Background(), tenantID, day)
	require.NoError(t, err)
	require.True(t, res.Skipped)
	require.Equal(t, int64(3), res.RowCount)
	require.Equal(t, 0, store.putCalls)
	require.Equal(t, 0, purge.deletes)
}

func TestArchiveDay_HeadFailsBeforePurge(t *testing.T) {
	tenantID := uuid.New()
	day := time.Date(2026, 1, 11, 0, 0, 0, 0, time.UTC)
	row := domain.ArchiveRow{
		ID: uuid.New(), TenantID: tenantID, VehicleID: uuid.New(), JourneyID: uuid.New(),
		RecordedAt: day.Add(time.Hour), ReceivedAt: day.Add(time.Hour), Lat: 1, Lng: 2,
	}
	store := newFakeStore()
	store.verifyUploads = false

	purge := &fakePurge{}
	uc := &ArchiveDay{
		Reader:         &fakeReader{rows: []domain.ArchiveRow{row}},
		Purge:          purge,
		Store:          store,
		Encoder:        archiveinfra.NewParquetEncoder(),
		MaxRowsPerPart: 1000,
	}

	_, err := uc.Run(context.Background(), tenantID, day)
	require.ErrorIs(t, err, domain.ErrUploadVerifyFailed)
	require.Equal(t, 0, purge.deletes)
}

func TestArchiveDay_HappyPathPurges(t *testing.T) {
	tenantID := uuid.New()
	day := time.Date(2026, 1, 12, 0, 0, 0, 0, time.UTC)
	row := domain.ArchiveRow{
		ID: uuid.New(), TenantID: tenantID, VehicleID: uuid.New(), JourneyID: uuid.New(),
		RecordedAt: day.Add(2 * time.Hour), ReceivedAt: day.Add(2 * time.Hour), Lat: -23.0, Lng: -46.0,
	}
	store := newFakeStore()
	purge := &fakePurge{}

	uc := &ArchiveDay{
		Reader:         &fakeReader{rows: []domain.ArchiveRow{row}},
		Purge:          purge,
		Store:          store,
		Encoder:        archiveinfra.NewParquetEncoder(),
		MaxRowsPerPart: 1000,
	}

	res, err := uc.Run(context.Background(), tenantID, day)
	require.NoError(t, err)
	require.False(t, res.Skipped)
	require.Equal(t, int64(1), res.RowCount)
	require.Equal(t, 1, purge.deletes)

	manifestKey := domain.ManifestObjectKey(tenantID, day)
	var manifest domain.Manifest
	require.NoError(t, requireManifestJSON(store.objects[manifestKey], &manifest))
	require.Equal(t, domain.ManifestCompleted, manifest.Status)
}

func requireManifestJSON(raw []byte, m *domain.Manifest) error {
	parsed, err := domain.ParseManifest(raw)
	if err != nil {
		return err
	}
	*m = *parsed
	return nil
}

type fakeReader struct {
	rows     []domain.ArchiveRow
	fetchErr error
}

func (f *fakeReader) ListEligibleDays(context.Context, time.Time, *uuid.UUID) ([]domain.EligibleDay, error) {
	return nil, nil
}

func (f *fakeReader) FetchAllDayRows(_ context.Context, _ uuid.UUID, _ time.Time) ([]domain.ArchiveRow, error) {
	if f.fetchErr != nil {
		return nil, f.fetchErr
	}
	return f.rows, nil
}

func (f *fakeReader) CountDayRows(context.Context, uuid.UUID, time.Time) (int64, error) {
	return int64(len(f.rows)), nil
}

type fakePurge struct {
	deletes       int
	returnDeleted int64
}

func (f *fakePurge) DeleteDayRows(context.Context, uuid.UUID, time.Time, time.Time) (int64, error) {
	f.deletes++
	if f.returnDeleted == 0 {
		return 1, nil
	}
	return f.returnDeleted, nil
}

type fakeStore struct {
	objects          map[string][]byte
	putCalls         int
	verifyUploads    bool
	putErr           error
	headErr          error
	headErrOnParquet bool
}

func newFakeStore() *fakeStore {
	return &fakeStore{objects: make(map[string][]byte), verifyUploads: true}
}

func (s *fakeStore) Put(_ context.Context, key string, body io.Reader, _ string) (string, error) {
	if s.putErr != nil {
		return "", s.putErr
	}
	s.putCalls++
	data, _ := io.ReadAll(body)
	s.objects[key] = data
	return "etag", nil
}

func (s *fakeStore) Head(_ context.Context, key string) (bool, string, error) {
	if s.headErr != nil {
		return false, "", s.headErr
	}
	if s.headErrOnParquet && isParquetKey(key) {
		return false, "", errors.New("head parquet fail")
	}
	if _, ok := s.objects[key]; ok {
		if !s.verifyUploads {
			return false, "", nil
		}
		return true, "etag", nil
	}
	return false, "", nil
}

func (s *fakeStore) Get(_ context.Context, key string) ([]byte, error) {
	return s.objects[key], nil
}

func isParquetKey(key string) bool {
	return len(key) > 0 && !isManifestKey(key)
}

func isManifestKey(key string) bool {
	const prefix = "telemetry/manifests/"
	return len(key) >= len(prefix) && key[:len(prefix)] == prefix
}

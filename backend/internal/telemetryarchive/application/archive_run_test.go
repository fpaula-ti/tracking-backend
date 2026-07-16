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

func TestArchiveRun_GeneratesRunID(t *testing.T) {
	tenantID := uuid.New()
	day := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	store := newFakeStore()
	reader := &runFakeReader{days: []domain.EligibleDay{{TenantID: tenantID, Day: day}}}
	purge := &fakePurge{}

	archiveDay := &ArchiveDay{
		Reader:         reader,
		Purge:          purge,
		Store:          store,
		Encoder:        archiveinfra.NewParquetEncoder(),
		MaxRowsPerPart: 1000,
	}

	run := &ArchiveRun{
		ArchiveDay: archiveDay,
		Reader:     reader,
		Cutoff:     day.AddDate(0, 0, 60),
	}
	res, err := run.Run(context.Background())
	require.NoError(t, err)
	require.NotEqual(t, uuid.Nil, res.RunID)
	require.NotEqual(t, uuid.Nil, run.RunID)
}

func TestArchiveRun_ProcessesSkippedAndFailed(t *testing.T) {
	tenantOK := uuid.New()
	tenantFail := uuid.New()
	day := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)

	store := newFakeStore()
	// pre-complete manifest for tenantOK
	key := domain.ManifestObjectKey(tenantOK, day)
	m := domain.Manifest{TenantID: tenantOK, Day: domain.DayLabel(day), Status: domain.ManifestCompleted, RowCount: 5}
	raw, _ := m.JSON()
	store.objects[key] = raw

	reader := &runFakeReader{days: []domain.EligibleDay{
		{TenantID: tenantOK, Day: day},
		{TenantID: tenantFail, Day: day},
	}}
	failReader := &failingDayReader{inner: reader, failTenant: tenantFail}

	archiveDay := &ArchiveDay{
		Reader:         failReader,
		Purge:          &fakePurge{},
		Store:          store,
		Encoder:        &failingEncoder{err: errors.New("encode fail")},
		MaxRowsPerPart: 1000,
	}

	dropper := &recordingDropper{}
	run := &ArchiveRun{
		ArchiveDay:            archiveDay,
		Reader:                reader,
		EmptyPartitionDropper: dropper,
		Cutoff:                day.AddDate(0, 0, 60),
		DropEmptyPartitions:   true,
		RunID:                 uuid.New(),
	}

	res, err := run.Run(context.Background())
	require.Error(t, err)
	require.Equal(t, 1, res.DaysSkipped)
	require.Equal(t, 1, res.DaysFailed)
	require.True(t, dropper.called)
}

func TestArchiveRun_ListEligibleDaysError(t *testing.T) {
	reader := &runFakeReader{listErr: errors.New("db down")}
	run := &ArchiveRun{
		ArchiveDay: &ArchiveDay{Reader: reader, Store: newFakeStore()},
		Reader:     reader,
		Cutoff:     time.Now().UTC(),
	}
	_, err := run.Run(context.Background())
	require.Error(t, err)
}

func TestArchiveRun_DryRunSkipsDropEmptyPartitions(t *testing.T) {
	tenantID := uuid.New()
	day := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	reader := &runFakeReader{days: []domain.EligibleDay{{TenantID: tenantID, Day: day}}}
	dropper := &recordingDropper{}

	archiveDay := &ArchiveDay{
		Reader:         reader,
		Purge:          &fakePurge{},
		Store:          newFakeStore(),
		Encoder:        archiveinfra.NewParquetEncoder(),
		MaxRowsPerPart: 1000,
		DryRun:         true,
	}

	run := &ArchiveRun{
		ArchiveDay:            archiveDay,
		Reader:                reader,
		EmptyPartitionDropper: dropper,
		Cutoff:                day.AddDate(0, 0, 60),
		DropEmptyPartitions:   true,
	}
	_, err := run.Run(context.Background())
	require.NoError(t, err)
	require.False(t, dropper.called)
}

func TestArchiveRun_DropEmptyPartitionsError(t *testing.T) {
	reader := &runFakeReader{days: nil}
	dropper := &recordingDropper{err: errors.New("drop fail")}
	archiveDay := &ArchiveDay{
		Reader: reader,
		Store:  newFakeStore(),
		DryRun: false,
	}
	run := &ArchiveRun{
		ArchiveDay:            archiveDay,
		Reader:                reader,
		EmptyPartitionDropper: dropper,
		Cutoff:                time.Now().UTC(),
		DropEmptyPartitions:   true,
	}
	_, err := run.Run(context.Background())
	require.Error(t, err)
}

type runFakeReader struct {
	days    []domain.EligibleDay
	listErr error
}

func (r *runFakeReader) ListEligibleDays(_ context.Context, _ time.Time, _ *uuid.UUID) ([]domain.EligibleDay, error) {
	if r.listErr != nil {
		return nil, r.listErr
	}
	return r.days, nil
}

func (r *runFakeReader) FetchAllDayRows(_ context.Context, _ uuid.UUID, _ time.Time) ([]domain.ArchiveRow, error) {
	return []domain.ArchiveRow{{ID: uuid.New()}}, nil
}

func (r *runFakeReader) CountDayRows(context.Context, uuid.UUID, time.Time) (int64, error) {
	return 0, nil
}

type failingDayReader struct {
	inner      *runFakeReader
	failTenant uuid.UUID
}

func (f *failingDayReader) ListEligibleDays(ctx context.Context, cutoff time.Time, filter *uuid.UUID) ([]domain.EligibleDay, error) {
	return f.inner.ListEligibleDays(ctx, cutoff, filter)
}

func (f *failingDayReader) FetchAllDayRows(ctx context.Context, tenantID uuid.UUID, day time.Time) ([]domain.ArchiveRow, error) {
	if tenantID == f.failTenant {
		return []domain.ArchiveRow{{ID: uuid.New()}}, nil
	}
	return f.inner.FetchAllDayRows(ctx, tenantID, day)
}

func (f *failingDayReader) CountDayRows(ctx context.Context, tenantID uuid.UUID, day time.Time) (int64, error) {
	return f.inner.CountDayRows(ctx, tenantID, day)
}

type failingEncoder struct{ err error }

func (f *failingEncoder) EncodeParts(_ []domain.ArchiveRow, _ int, _ string) ([]domain.ParquetPart, string, error) {
	return nil, "", f.err
}

type recordingDropper struct {
	called bool
	err    error
}

func (d *recordingDropper) DropEmptyPartitions(context.Context, time.Time) error {
	d.called = true
	return d.err
}

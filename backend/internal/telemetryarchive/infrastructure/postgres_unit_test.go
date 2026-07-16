package infrastructure

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestPostgresTrailReader_NotConfigured(t *testing.T) {
	r := NewPostgresTrailReader(nil)
	ctx := context.Background()
	cutoff := time.Now().UTC()

	_, err := r.ListEligibleDays(ctx, cutoff, nil)
	require.Error(t, err)

	_, err = r.FetchAllDayRows(ctx, uuid.New(), cutoff)
	require.Error(t, err)

	_, err = r.CountDayRows(ctx, uuid.New(), cutoff)
	require.Error(t, err)
}

func TestPostgresTrailPurge_NotConfigured(t *testing.T) {
	p := NewPostgresTrailPurge(nil)
	day := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	_, err := p.DeleteDayRows(context.Background(), uuid.New(), day, day.AddDate(0, 0, 1))
	require.Error(t, err)
}

func TestTelemetryPartitionDropper_NilSafe(t *testing.T) {
	d := NewTelemetryPartitionDropper(nil)
	require.NoError(t, d.DropEmptyPartitions(context.Background(), time.Now().UTC()))

	d2 := &TelemetryPartitionDropper{}
	require.NoError(t, d2.DropEmptyPartitions(context.Background(), time.Now().UTC()))
}

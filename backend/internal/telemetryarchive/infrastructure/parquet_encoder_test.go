package infrastructure

import (
	"bytes"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/parquet-go/parquet-go"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/telemetryarchive/domain"
)

func TestParquetEncoderImpl_EncodeParts_roundTrip(t *testing.T) {
	enc := NewParquetEncoder()
	tenantID := uuid.New()
	day := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
	rows := []domain.ArchiveRow{{
		ID:         uuid.New(),
		TenantID:   tenantID,
		VehicleID:  uuid.New(),
		JourneyID:  uuid.New(),
		RecordedAt: day.Add(10 * time.Second),
		ReceivedAt: day.Add(11 * time.Second),
		Lat:        -23.5,
		Lng:        -46.6,
	}}

	parts, checksum, err := enc.EncodeParts(rows, 100, domain.ParquetObjectKeyPrefix(tenantID, day))
	require.NoError(t, err)
	require.Len(t, parts, 1)
	require.NotEmpty(t, checksum)

	pf, err := parquet.OpenFile(bytes.NewReader(parts[0].Body), int64(len(parts[0].Body)))
	require.NoError(t, err)
	require.Equal(t, int64(1), pf.NumRows())

	reader := parquet.NewGenericReader[parquetRow](pf)
	defer reader.Close()
	out := make([]parquetRow, 1)
	n, err := reader.Read(out)
	if n == 0 {
		require.NoError(t, err)
	}
	require.Equal(t, 1, n)
	require.Equal(t, rows[0].ID.String(), out[0].ID)
	require.Equal(t, rows[0].RecordedAt.UTC().UnixMilli(), out[0].RecordedAt)
}

func TestParquetEncoderImpl_EncodeParts_emptyAndMultiPart(t *testing.T) {
	enc := NewParquetEncoder()
	parts, checksum, err := enc.EncodeParts(nil, 10, "pfx/")
	require.NoError(t, err)
	require.Empty(t, parts)
	require.Empty(t, checksum)

	tenantID := uuid.New()
	day := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	rows := make([]domain.ArchiveRow, 5)
	for i := range rows {
		rows[i] = domain.ArchiveRow{
			ID: uuid.New(), TenantID: tenantID, VehicleID: uuid.New(), JourneyID: uuid.New(),
			RecordedAt: day.Add(time.Duration(i) * time.Minute),
			ReceivedAt: day.Add(time.Duration(i) * time.Minute),
			Lat: float64(i), Lng: float64(i),
		}
	}
	parts, checksum, err = enc.EncodeParts(rows, 2, domain.ParquetObjectKeyPrefix(tenantID, day))
	require.NoError(t, err)
	require.Len(t, parts, 3)
	require.NotEmpty(t, checksum)

	re := uuid.New()
	rows[0].RouteExecutionID = &re
	parts, _, err = enc.EncodeParts(rows[:1], 0, "pfx/")
	require.NoError(t, err)
	require.Len(t, parts, 1)
}

func TestToParquetRow_optionalFields(t *testing.T) {
	re := uuid.New()
	acc := 1.5
	speed := 40.0
	heading := 90.0
	row := toParquetRow(domain.ArchiveRow{
		ID: uuid.New(), TenantID: uuid.New(), VehicleID: uuid.New(), JourneyID: uuid.New(),
		RouteExecutionID: &re,
		RecordedAt:       time.Now().UTC(),
		ReceivedAt:       time.Now().UTC(),
		Lat: 1, Lng: 2, AccuracyM: &acc, SpeedKmh: &speed, Heading: &heading,
	})
	require.NotNil(t, row.RouteExecutionID)
	require.Equal(t, re.String(), *row.RouteExecutionID)
}

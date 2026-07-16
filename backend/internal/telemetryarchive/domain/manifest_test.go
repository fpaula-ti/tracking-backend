package domain

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestDayLabel_UTC(t *testing.T) {
	day := time.Date(2026, 3, 7, 15, 30, 0, 0, time.FixedZone("BRT", -3*3600))
	require.Equal(t, "2026-03-07", DayLabel(day))
}

func TestManifestObjectKey_and_ParquetPrefix(t *testing.T) {
	tenantID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	day := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)

	require.Equal(t,
		"telemetry/manifests/11111111-1111-1111-1111-111111111111/2026/01/05.json",
		ManifestObjectKey(tenantID, day),
	)
	require.Equal(t,
		"telemetry/11111111-1111-1111-1111-111111111111/2026/01/05/",
		ParquetObjectKeyPrefix(tenantID, day),
	)
}

func TestManifest_JSON_Parse_IsCompleted(t *testing.T) {
	tenantID := uuid.New()
	completedAt := time.Date(2026, 1, 6, 10, 0, 0, 0, time.UTC)
	m := &Manifest{
		TenantID:    tenantID,
		Day:         "2026-01-05",
		Status:      ManifestCompleted,
		RowCount:    42,
		ObjectKeys:  []string{"telemetry/t/part.parquet"},
		Checksum:    "abc",
		ETags:       []string{"e1"},
		CompletedAt: &completedAt,
	}
	require.True(t, m.IsCompleted())

	raw, err := m.JSON()
	require.NoError(t, err)

	parsed, err := ParseManifest(raw)
	require.NoError(t, err)
	require.Equal(t, m.TenantID, parsed.TenantID)
	require.Equal(t, m.RowCount, parsed.RowCount)
	require.True(t, parsed.IsCompleted())
}

func TestParseManifest_InvalidJSON(t *testing.T) {
	_, err := ParseManifest([]byte("not-json"))
	require.Error(t, err)
}

func TestManifest_IsCompleted_falseCases(t *testing.T) {
	require.False(t, (*Manifest)(nil).IsCompleted())
	require.False(t, (&Manifest{Status: ManifestUploading}).IsCompleted())
}

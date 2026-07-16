package config

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestLoadArchiver_defaultsAndEnv(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://u:p@localhost:5432/db")
	t.Setenv("TRACKING_S3_BUCKET", "tracking-data")
	unset := []string{
		"TELEMETRY_ARCHIVE_AFTER_DAYS",
		"TELEMETRY_ARCHIVE_BATCH_ROWS",
		"TELEMETRY_DROP_EMPTY_PARTITIONS",
		"TELEMETRY_RETENTION_MONTHS",
		"AWS_REGION",
		"AWS_ENDPOINT_URL",
		"ENV",
		"LOG_LEVEL",
	}
	for _, k := range unset {
		_ = os.Unsetenv(k)
	}

	cfg := LoadArchiver()
	require.Equal(t, 30, cfg.TelemetryArchiveAfterDays)
	require.Equal(t, 50_000, cfg.TelemetryArchiveBatchRows)
	require.True(t, cfg.TelemetryDropEmptyPartitions)
	require.Equal(t, 6, cfg.TelemetryRetentionMonths)
	require.Equal(t, "tracking-data", cfg.TrackingS3Bucket)
	require.Equal(t, "us-east-1", cfg.AWSRegion)
	require.Equal(t, "development", cfg.Environment)
}

func TestLoadArchiver_customEnv(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://u:p@localhost:5432/db")
	t.Setenv("TRACKING_S3_BUCKET", "bucket-x")
	t.Setenv("TELEMETRY_ARCHIVE_AFTER_DAYS", "45")
	t.Setenv("TELEMETRY_ARCHIVE_BATCH_ROWS", "1000")
	t.Setenv("TELEMETRY_DROP_EMPTY_PARTITIONS", "false")
	t.Setenv("AWS_ENDPOINT_URL", "http://localhost:4566   # localstack")

	cfg := LoadArchiver()
	require.Equal(t, 45, cfg.TelemetryArchiveAfterDays)
	require.Equal(t, 1000, cfg.TelemetryArchiveBatchRows)
	require.False(t, cfg.TelemetryDropEmptyPartitions)
	require.Equal(t, "http://localhost:4566", cfg.AWSEndpointURL)
}

func TestLoadArchiver_invalidParsersFallback(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://u:p@localhost:5432/db")
	t.Setenv("TRACKING_S3_BUCKET", "b")
	t.Setenv("TELEMETRY_ARCHIVE_AFTER_DAYS", "0")
	t.Setenv("TELEMETRY_ARCHIVE_BATCH_ROWS", "50")
	t.Setenv("TELEMETRY_DROP_EMPTY_PARTITIONS", "off")

	cfg := LoadArchiver()
	require.Equal(t, 30, cfg.TelemetryArchiveAfterDays)
	require.Equal(t, 50_000, cfg.TelemetryArchiveBatchRows)
	require.False(t, cfg.TelemetryDropEmptyPartitions)
}

func TestArchiverConfig_ArchiveCutoff(t *testing.T) {
	cfg := &ArchiverConfig{TelemetryArchiveAfterDays: 30}
	now := time.Date(2026, 6, 7, 15, 30, 0, 0, time.UTC)
	cutoff := cfg.ArchiveCutoff(now)
	want := time.Date(2026, 5, 8, 0, 0, 0, 0, time.UTC)
	require.Equal(t, want, cutoff)
}

package config

import (
	"strconv"
	"strings"
	"time"
)

// ArchiverConfig holds runtime configuration for cmd/telemetry-archiver.
type ArchiverConfig struct {
	DatabaseURL string
	Environment string

	TelemetryArchiveAfterDays    int
	TelemetryArchiveBatchRows    int
	TelemetryRetentionMonths     int
	TelemetryDropEmptyPartitions bool

	TrackingS3Bucket string
	AWSRegion        string
	AWSEndpointURL   string

	LogLevel string
}

// LoadArchiver reads archiver-specific configuration from environment variables.
func LoadArchiver() *ArchiverConfig {
	return &ArchiverConfig{
		DatabaseURL:                  NormalizeDatabaseURLForPgx(mustEnv("DATABASE_URL")),
		Environment:                  getEnv("ENV", "development"),
		TelemetryArchiveAfterDays:    parseTelemetryArchiveAfterDays(),
		TelemetryArchiveBatchRows:    parseTelemetryArchiveBatchRows(),
		TelemetryRetentionMonths:     parseTelemetryRetentionMonths(),
		TelemetryDropEmptyPartitions: parseTelemetryDropEmptyPartitions(),
		TrackingS3Bucket:             mustEnv("TRACKING_S3_BUCKET"),
		AWSRegion:                    getEnv("AWS_REGION", "us-east-1"),
		AWSEndpointURL:               trimTrailingInlineComment(getEnv("AWS_ENDPOINT_URL", "")),
		LogLevel:                     getEnv("LOG_LEVEL", "info"),
	}
}

// ArchiveCutoff returns the UTC instant before which rows are eligible for archive
// (start of UTC day at now - archiveAfterDays).
func (c *ArchiverConfig) ArchiveCutoff(now time.Time) time.Time {
	utc := now.UTC()
	dayStart := time.Date(utc.Year(), utc.Month(), utc.Day(), 0, 0, 0, 0, time.UTC)
	return dayStart.AddDate(0, 0, -c.TelemetryArchiveAfterDays)
}

func parseTelemetryArchiveAfterDays() int {
	raw := strings.TrimSpace(getEnv("TELEMETRY_ARCHIVE_AFTER_DAYS", "30"))
	v, err := strconv.Atoi(raw)
	if err != nil || v < 1 || v > 3650 {
		return 30
	}
	return v
}

func parseTelemetryArchiveBatchRows() int {
	raw := strings.TrimSpace(getEnv("TELEMETRY_ARCHIVE_BATCH_ROWS", "50000"))
	v, err := strconv.Atoi(raw)
	if err != nil || v < 100 || v > 5_000_000 {
		return 50_000
	}
	return v
}

func parseTelemetryDropEmptyPartitions() bool {
	raw := strings.TrimSpace(strings.ToLower(getEnv("TELEMETRY_DROP_EMPTY_PARTITIONS", "true")))
	switch raw {
	case "0", "false", "no", "off":
		return false
	default:
		return true
	}
}

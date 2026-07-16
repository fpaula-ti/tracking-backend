package main

import (
	"context"
	"flag"
	"io"
	"log/slog"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/platform/config"
	"github.com/FlavioVilaca/tracking/internal/platform/observability"
	platforms3 "github.com/FlavioVilaca/tracking/internal/platform/storage/s3"
	"github.com/FlavioVilaca/tracking/internal/telemetry/infrastructure"
	archiveapp "github.com/FlavioVilaca/tracking/internal/telemetryarchive/application"
	tadomain "github.com/FlavioVilaca/tracking/internal/telemetryarchive/domain"
	archiveinfra "github.com/FlavioVilaca/tracking/internal/telemetryarchive/infrastructure"
)

func main() {
	dryRun := flag.Bool("dry-run", false, "count eligible rows without S3 upload or purge")
	tenantID := flag.String("tenant-id", "", "optional tenant UUID filter")
	flag.Parse()

	cfg := config.LoadArchiver()

	logger := observability.NewLogger(os.Stdout, observability.Options{
		Service:      "telemetry-archiver",
		Environment:  cfg.Environment,
		LogLevel:     cfg.LogLevel,
		SampleRate:   1,
		IsProduction: cfg.Environment == "production",
	})
	slog.SetDefault(logger)

	ctx := context.Background()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("db pool", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	var store tadomain.ObjectStore
	if *dryRun {
		store = &noopObjectStore{}
	} else {
		s3Client, err := platforms3.NewClient(ctx, platforms3.Options{
			Region:      cfg.AWSRegion,
			Bucket:      cfg.TrackingS3Bucket,
			EndpointURL: cfg.AWSEndpointURL,
		})
		if err != nil {
			slog.Error("s3 client", "err", err)
			os.Exit(1)
		}
		store = s3Client
	}

	reader := archiveinfra.NewPostgresTrailReader(pool)
	purge := archiveinfra.NewPostgresTrailPurge(pool)
	encoder := archiveinfra.NewParquetEncoder()

	var tenantFilter *uuid.UUID
	if *tenantID != "" {
		id, err := uuid.Parse(*tenantID)
		if err != nil {
			slog.Error("invalid tenant-id", "err", err)
			os.Exit(1)
		}
		tenantFilter = &id
	}

	partitionMgr := infrastructure.NewPartitionManager(pool, cfg.TelemetryRetentionMonths)
	partitionDropper := archiveinfra.NewTelemetryPartitionDropper(partitionMgr)

	archiveDay := &archiveapp.ArchiveDay{
		Reader:         reader,
		Purge:          purge,
		Store:          store,
		Encoder:        encoder,
		MaxRowsPerPart: cfg.TelemetryArchiveBatchRows,
		DryRun:         *dryRun,
	}

	run := &archiveapp.ArchiveRun{
		ArchiveDay:            archiveDay,
		Reader:                reader,
		EmptyPartitionDropper: partitionDropper,
		Cutoff:                cfg.ArchiveCutoff(time.Now()),
		TenantFilter:          tenantFilter,
		DropEmptyPartitions:   cfg.TelemetryDropEmptyPartitions,
		RunID:                 uuid.New(),
	}

	if _, err := run.Run(ctx); err != nil {
		slog.Error("archive run failed", "err", err)
		os.Exit(1)
	}
}

type noopObjectStore struct{}

func (n *noopObjectStore) Put(_ context.Context, _ string, _ io.Reader, _ string) (string, error) {
	return "", nil
}

func (n *noopObjectStore) Head(_ context.Context, _ string) (bool, string, error) {
	return false, "", nil
}

func (n *noopObjectStore) Get(_ context.Context, _ string) ([]byte, error) {
	return nil, nil
}

//go:build integration

package infrastructure

import (
	"context"
	"fmt"
	"log"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"

	platformintegrationtest "github.com/FlavioVilaca/tracking/internal/platform/integrationtest"
	platforms3 "github.com/FlavioVilaca/tracking/internal/platform/storage/s3"
	archiveapp "github.com/FlavioVilaca/tracking/internal/telemetryarchive/application"
	"github.com/FlavioVilaca/tracking/internal/telemetryarchive/domain"
	telemetryinfra "github.com/FlavioVilaca/tracking/internal/telemetry/infrastructure"
	"github.com/FlavioVilaca/tracking/internal/routeexecution/testfixtures"
)

var (
	archivePool        *pgxpool.Pool
	archivePGContainer testcontainers.Container
)

func TestMain(m *testing.M) {
	ctx := context.Background()
	pool, pgContainer, err := platformintegrationtest.StartPostgresContainer(ctx)
	if err != nil {
		log.Printf("skipping telemetry archive integration tests: %v", err)
		os.Exit(0)
	}
	archivePGContainer = pgContainer
	if err := platformintegrationtest.ApplyMigrations(ctx, pool, testfixtures.MigrationPathsRelative()); err != nil {
		pool.Close()
		_ = pgContainer.Terminate(ctx)
		log.Fatalf("migrations: %v", err)
	}
	archivePool = pool
	code := m.Run()
	pool.Close()
	_ = pgContainer.Terminate(ctx)
	os.Exit(code)
}

func TestArchiveDay_Integration_PurgesPostgreSQL(t *testing.T) {
	pool := archivePool
	if pool == nil {
		t.Skip("postgres not available")
	}
	ctx := context.Background()

	tenantID := uuid.New()
	vehicleID := uuid.New()
	journeyID := uuid.New()
	day := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	recordedAt := day.Add(3 * time.Hour)

	require.NoError(t, ensureTelemetryPartition(ctx, pool, day))

	_, err := pool.Exec(ctx, `
INSERT INTO vehicle_telemetry_points (
    tenant_id, vehicle_id, journey_id, recorded_at, received_at, lat, lng
) VALUES ($1, $2, $3, $4, $4, -23.5, -46.6)`,
		tenantID, vehicleID, journeyID, recordedAt)
	require.NoError(t, err)

	store := platforms3.NewMemoryStore()
	reader := NewPostgresTrailReader(pool)
	purge := NewPostgresTrailPurge(pool)
	encoder := NewParquetEncoder()

	uc := &archiveapp.ArchiveDay{
		Reader:         reader,
		Purge:          purge,
		Store:          store,
		Encoder:        encoder,
		MaxRowsPerPart: 10_000,
	}

	res, err := uc.Run(ctx, tenantID, day)
	require.NoError(t, err)
	require.Equal(t, int64(1), res.RowCount)

	var count int64
	err = pool.QueryRow(ctx, `
SELECT COUNT(*) FROM vehicle_telemetry_points WHERE tenant_id = $1`, tenantID).Scan(&count)
	require.NoError(t, err)
	require.Equal(t, int64(0), count)

	manifestKey := domain.ManifestObjectKey(tenantID, day)
	exists, _, err := store.Head(ctx, manifestKey)
	require.NoError(t, err)
	require.True(t, exists)

	res2, err := uc.Run(ctx, tenantID, day)
	require.NoError(t, err)
	require.True(t, res2.Skipped)
}

func TestPartitionManager_RunOnce_DoesNotDropDataPartitions(t *testing.T) {
	pool := archivePool
	if pool == nil {
		t.Skip("postgres not available")
	}
	ctx := context.Background()

	tenantID := uuid.New()
	oldDay := time.Date(2025, 6, 15, 0, 0, 0, 0, time.UTC)
	require.NoError(t, ensureTelemetryPartition(ctx, pool, oldDay))
	_, err := pool.Exec(ctx, `
INSERT INTO vehicle_telemetry_points (
    tenant_id, vehicle_id, journey_id, recorded_at, received_at, lat, lng
) VALUES ($1, $2, $3, $4, $4, 1, 2)`,
		tenantID, uuid.New(), uuid.New(), oldDay)
	require.NoError(t, err)

	mgr := telemetryinfra.NewPartitionManager(pool, 1)
	require.NoError(t, mgr.RunOnce(ctx))

	var count int64
	err = pool.QueryRow(ctx, `SELECT COUNT(*) FROM vehicle_telemetry_points WHERE tenant_id = $1`, tenantID).Scan(&count)
	require.NoError(t, err)
	require.Equal(t, int64(1), count)
}

func TestPostgresTrailReader_ListEligibleDaysAndCount(t *testing.T) {
	pool := archivePool
	if pool == nil {
		t.Skip("postgres not available")
	}
	ctx := context.Background()
	cutoff := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)

	tenantA := uuid.New()
	tenantB := uuid.New()
	dayOld := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	dayRecent := time.Date(2026, 1, 25, 12, 0, 0, 0, time.UTC)

	for _, tc := range []struct {
		tenant uuid.UUID
		at     time.Time
	}{
		{tenantA, dayOld},
		{tenantA, dayOld.Add(time.Hour)},
		{tenantB, dayOld},
		{tenantA, dayRecent},
	} {
		require.NoError(t, ensureTelemetryPartition(ctx, pool, tc.at))
		_, err := pool.Exec(ctx, `
INSERT INTO vehicle_telemetry_points (tenant_id, vehicle_id, journey_id, recorded_at, received_at, lat, lng)
VALUES ($1, $2, $3, $4, $4, 1, 2)`,
			tc.tenant, uuid.New(), uuid.New(), tc.at)
		require.NoError(t, err)
	}

	reader := NewPostgresTrailReader(pool)
	days, err := reader.ListEligibleDays(ctx, cutoff, nil)
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(days), 2)

	filter := tenantA
	daysA, err := reader.ListEligibleDays(ctx, cutoff, &filter)
	require.NoError(t, err)
	for _, d := range daysA {
		require.Equal(t, tenantA, d.TenantID)
	}

	dayStart := time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)
	count, err := reader.CountDayRows(ctx, tenantA, dayStart)
	require.NoError(t, err)
	require.Equal(t, int64(2), count)

	rows, err := reader.FetchAllDayRows(ctx, tenantA, dayStart)
	require.NoError(t, err)
	require.Len(t, rows, 2)
}

func TestPostgresTrailPurge_DeleteDayRows(t *testing.T) {
	pool := archivePool
	if pool == nil {
		t.Skip("postgres not available")
	}
	ctx := context.Background()
	tenantID := uuid.New()
	day := time.Date(2026, 1, 8, 0, 0, 0, 0, time.UTC)
	require.NoError(t, ensureTelemetryPartition(ctx, pool, day))
	_, err := pool.Exec(ctx, `
INSERT INTO vehicle_telemetry_points (tenant_id, vehicle_id, journey_id, recorded_at, received_at, lat, lng)
VALUES ($1, $2, $3, $4, $4, 1, 2)`,
		tenantID, uuid.New(), uuid.New(), day.Add(2*time.Hour))
	require.NoError(t, err)

	purge := NewPostgresTrailPurge(pool)
	deleted, err := purge.DeleteDayRows(ctx, tenantID, day, day.AddDate(0, 0, 1))
	require.NoError(t, err)
	require.Equal(t, int64(1), deleted)
}

func TestArchiveRun_Integration_EndToEnd(t *testing.T) {
	pool := archivePool
	if pool == nil {
		t.Skip("postgres not available")
	}
	ctx := context.Background()
	tenantID := uuid.New()
	day := time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC)
	require.NoError(t, ensureTelemetryPartition(ctx, pool, day))
	_, err := pool.Exec(ctx, `
INSERT INTO vehicle_telemetry_points (tenant_id, vehicle_id, journey_id, recorded_at, received_at, lat, lng)
VALUES ($1, $2, $3, $4, $4, -1, -2)`,
		tenantID, uuid.New(), uuid.New(), day.Add(4*time.Hour))
	require.NoError(t, err)

	store := platforms3.NewMemoryStore()
	reader := NewPostgresTrailReader(pool)
	purge := NewPostgresTrailPurge(pool)
	encoder := NewParquetEncoder()
	partitionMgr := telemetryinfra.NewPartitionManager(pool, 6)

	archiveDay := &archiveapp.ArchiveDay{
		Reader: reader, Purge: purge, Store: store, Encoder: encoder, MaxRowsPerPart: 1,
	}
	run := &archiveapp.ArchiveRun{
		ArchiveDay:            archiveDay,
		Reader:                reader,
		EmptyPartitionDropper: NewTelemetryPartitionDropper(partitionMgr),
		Cutoff:                time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC),
		TenantFilter:          &tenantID,
		DropEmptyPartitions:   true,
	}
	res, err := run.Run(ctx)
	require.NoError(t, err)
	require.Equal(t, int64(1), res.RowsArchived)
	require.Equal(t, 1, res.DaysProcessed)
}

func TestPartitionManager_DropEmptyPartitions(t *testing.T) {
	pool := archivePool
	if pool == nil {
		t.Skip("postgres not available")
	}
	ctx := context.Background()
	emptyMonth := time.Date(2024, 3, 15, 0, 0, 0, 0, time.UTC)
	require.NoError(t, ensureTelemetryPartition(ctx, pool, emptyMonth))

	mgr := telemetryinfra.NewPartitionManager(pool, 6)
	require.NoError(t, mgr.RunOnce(ctx))

	cutoff := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	require.NoError(t, mgr.DropEmptyPartitions(ctx, cutoff))
}

func ensureTelemetryPartition(ctx context.Context, pool *pgxpool.Pool, ref time.Time) error {
	start := time.Date(ref.Year(), ref.Month(), 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0)
	name := fmt.Sprintf("vehicle_telemetry_points_%04d_%02d", start.Year(), int(start.Month()))
	sql := fmt.Sprintf(
		`CREATE TABLE IF NOT EXISTS %s PARTITION OF vehicle_telemetry_points FOR VALUES FROM ('%s') TO ('%s')`,
		name, start.Format("2006-01-02"), end.Format("2006-01-02"),
	)
	_, err := pool.Exec(ctx, sql)
	return err
}

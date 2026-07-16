package infrastructure

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// PartitionManager ensures monthly partitions exist for vehicle_telemetry_points.
// Data retention and purge are handled by telemetry-archiver; optional DropEmptyPartitions
// removes empty partition shells after archival.
type PartitionManager struct {
	Pool            *pgxpool.Pool
	RetentionMonths int
	now             func() time.Time
}

func NewPartitionManager(pool *pgxpool.Pool, retentionMonths int) *PartitionManager {
	if retentionMonths < 1 {
		retentionMonths = 6
	}
	return &PartitionManager{
		Pool:            pool,
		RetentionMonths: retentionMonths,
		now:             time.Now,
	}
}

// RunOnce creates current and next-month partitions if missing.
func (m *PartitionManager) RunOnce(ctx context.Context) error {
	if m == nil || m.Pool == nil {
		return nil
	}
	now := m.now().UTC()
	if err := m.ensurePartition(ctx, now); err != nil {
		return err
	}
	return m.ensurePartition(ctx, now.AddDate(0, 1, 0))
}

// StartBackground runs partition maintenance at startup and on a daily ticker.
func (m *PartitionManager) StartBackground(ctx context.Context) {
	if m == nil || m.Pool == nil {
		return
	}
	run := func() {
		if err := m.RunOnce(ctx); err != nil {
			slog.Warn("telemetry partition maintenance", "err", err)
		}
	}
	run()
	go func() {
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				run()
			}
		}
	}()
}

func (m *PartitionManager) ensurePartition(ctx context.Context, ref time.Time) error {
	return m.EnsurePartitionFor(ctx, ref)
}

// EnsurePartitionFor creates the monthly partition containing ref if missing.
func (m *PartitionManager) EnsurePartitionFor(ctx context.Context, ref time.Time) error {
	if m == nil || m.Pool == nil {
		return nil
	}
	start := time.Date(ref.Year(), ref.Month(), 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0)
	name := fmt.Sprintf("vehicle_telemetry_points_%04d_%02d", start.Year(), int(start.Month()))
	sql := fmt.Sprintf(
		`CREATE TABLE IF NOT EXISTS %s PARTITION OF vehicle_telemetry_points FOR VALUES FROM ('%s') TO ('%s')`,
		name, start.Format("2006-01-02"), end.Format("2006-01-02"),
	)
	_, err := m.Pool.Exec(ctx, sql)
	if err != nil {
		return fmt.Errorf("ensure partition %s: %w", name, err)
	}
	return nil
}

// DropEmptyPartitions drops monthly partitions that are wholly before cutoff and contain no rows.
func (m *PartitionManager) DropEmptyPartitions(ctx context.Context, cutoff time.Time) error {
	if m == nil || m.Pool == nil {
		return nil
	}
	cutoff = cutoff.UTC()

	rows, err := m.Pool.Query(ctx, `
SELECT c.relname
FROM pg_inherits i
JOIN pg_class c ON c.oid = i.inhrelid
JOIN pg_class p ON p.oid = i.inhparent
WHERE p.relname = 'vehicle_telemetry_points'
`)
	if err != nil {
		return fmt.Errorf("list telemetry partitions: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return err
		}
		var y, mo int
		if _, err := fmt.Sscanf(name, "vehicle_telemetry_points_%d_%d", &y, &mo); err != nil {
			continue
		}
		partStart := time.Date(y, time.Month(mo), 1, 0, 0, 0, 0, time.UTC)
		partEnd := partStart.AddDate(0, 1, 0)
		if partEnd.After(cutoff) {
			continue
		}

		var hasRows bool
		q := fmt.Sprintf("SELECT EXISTS(SELECT 1 FROM %s LIMIT 1)", name)
		if err := m.Pool.QueryRow(ctx, q).Scan(&hasRows); err != nil {
			return fmt.Errorf("check partition %s: %w", name, err)
		}
		if hasRows {
			continue
		}
		if _, err := m.Pool.Exec(ctx, fmt.Sprintf("DROP TABLE IF EXISTS %s", name)); err != nil {
			return fmt.Errorf("drop empty partition %s: %w", name, err)
		}
		slog.Info("dropped empty telemetry partition", "partition", name)
	}
	return rows.Err()
}

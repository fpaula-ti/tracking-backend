package application

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/telemetryarchive/domain"
)

// ArchiveRun orchestrates archival for all eligible tenant/days.
type ArchiveRun struct {
	ArchiveDay           *ArchiveDay
	Reader               domain.TrailReader
	EmptyPartitionDropper domain.EmptyPartitionDropper
	Cutoff               time.Time
	TenantFilter         *uuid.UUID
	DropEmptyPartitions  bool
	RunID                uuid.UUID
}

// RunResult aggregates one archiver execution.
type RunResult struct {
	RunID        uuid.UUID
	DaysProcessed int
	DaysSkipped   int
	DaysFailed    int
	RowsArchived  int64
}

func (r *ArchiveRun) Run(ctx context.Context) (*RunResult, error) {
	if r.RunID == uuid.Nil {
		r.RunID = uuid.New()
	}
	cutoff := r.Cutoff.UTC()
	slog.Info("telemetry archive run started",
		"run_id", r.RunID,
		"cutoff", cutoff.Format(time.RFC3339),
	)

	days, err := r.Reader.ListEligibleDays(ctx, cutoff, r.TenantFilter)
	if err != nil {
		return nil, err
	}

	result := &RunResult{RunID: r.RunID}
	var firstErr error

	for _, d := range days {
		res, err := r.ArchiveDay.Run(ctx, d.TenantID, d.Day)
		if err != nil {
			result.DaysFailed++
			slog.Error("telemetry archive day failed",
				"run_id", r.RunID,
				"tenant_id", d.TenantID,
				"day", domain.DayLabel(d.Day),
				"err", err,
			)
			if firstErr == nil {
				firstErr = fmt.Errorf("archive %s %s: %w", d.TenantID, domain.DayLabel(d.Day), err)
			}
			continue
		}
		if res.Skipped {
			result.DaysSkipped++
		} else {
			result.DaysProcessed++
			result.RowsArchived += res.RowCount
		}
	}

	if r.DropEmptyPartitions && r.EmptyPartitionDropper != nil && !r.ArchiveDay.DryRun {
		if err := r.EmptyPartitionDropper.DropEmptyPartitions(ctx, cutoff); err != nil {
			slog.Warn("telemetry drop empty partitions", "run_id", r.RunID, "err", err)
			if firstErr == nil {
				firstErr = err
			}
		}
	}

	slog.Info("telemetry archive run finished",
		"run_id", r.RunID,
		"days_processed", result.DaysProcessed,
		"days_skipped", result.DaysSkipped,
		"days_failed", result.DaysFailed,
		"rows_archived", result.RowsArchived,
	)

	if firstErr != nil {
		return result, firstErr
	}
	return result, nil
}

package infrastructure

import (
	"context"
	"time"

	telemetryinfra "github.com/FlavioVilaca/tracking/internal/telemetry/infrastructure"
)

// TelemetryPartitionDropper adapts telemetry PartitionManager for the archiver.
type TelemetryPartitionDropper struct {
	Manager *telemetryinfra.PartitionManager
}

func NewTelemetryPartitionDropper(manager *telemetryinfra.PartitionManager) *TelemetryPartitionDropper {
	return &TelemetryPartitionDropper{Manager: manager}
}

func (d *TelemetryPartitionDropper) DropEmptyPartitions(ctx context.Context, cutoff time.Time) error {
	if d == nil || d.Manager == nil {
		return nil
	}
	return d.Manager.DropEmptyPartitions(ctx, cutoff)
}

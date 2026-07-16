package application

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"

	tdomain "github.com/FlavioVilaca/tracking/internal/telemetry/domain"
)

// IngestBatchUseCase orchestrates telemetry ingest (RN-11.x).
type IngestBatchUseCase struct {
	ctxReader tdomain.OperationalContextReader
	affinity  tdomain.ExecutionAffinityChecker
	live      tdomain.LivePositionStore
	trail     tdomain.TrailStore
	trailGap  tdomain.TrailGapReader
	minGap    time.Duration
	now       func() time.Time
}

func NewIngestBatchUseCase(
	ctxReader tdomain.OperationalContextReader,
	affinity tdomain.ExecutionAffinityChecker,
	live tdomain.LivePositionStore,
	trail tdomain.TrailStore,
	trailGap tdomain.TrailGapReader,
	minGapMs int64,
) *IngestBatchUseCase {
	gap := time.Duration(minGapMs) * time.Millisecond
	if gap <= 0 {
		gap = 9 * time.Second
	}
	return &IngestBatchUseCase{
		ctxReader: ctxReader,
		affinity:  affinity,
		live:      live,
		trail:     trail,
		trailGap:  trailGap,
		minGap:    gap,
		now:       time.Now,
	}
}

// Execute persists points after resolving operational vehicle context.
// Preconditions: caller validated batch size/coords (HTTP layer).
func (uc *IngestBatchUseCase) Execute(ctx context.Context, tenantID, driverID uuid.UUID, points []tdomain.TelemetryPoint) (tdomain.IngestResult, error) {
	opCtx, err := uc.ctxReader.ResolveOperationalContext(ctx, tenantID, driverID)
	if err != nil {
		return tdomain.IngestResult{}, err
	}

	ordered := append([]tdomain.TelemetryPoint(nil), points...)
	sort.Slice(ordered, func(i, j int) bool {
		ti := ordered[i].RecordedAt
		tj := ordered[j].RecordedAt
		if ti.Equal(tj) {
			return i < j
		}
		return ti.Before(tj)
	})

	var accepted, dropped int
	receivedBase := uc.now().UTC()
	var acceptedPts []tdomain.TelemetryPoint
	var receivedAts []time.Time

	var lastTrailAt *time.Time
	if opCtx.Mode == tdomain.IngestModeTrailOnly && uc.trailGap != nil {
		lastTrailAt, err = uc.trailGap.LastTrailRecordedAt(ctx, tenantID, opCtx.VehicleID)
		if err != nil {
			return tdomain.IngestResult{}, err
		}
	}

	for idx := range ordered {
		pt := ordered[idx]
		if opCtx.IgnoreTrailAtOrBefore != nil && !pt.RecordedAt.After(*opCtx.IgnoreTrailAtOrBefore) {
			dropped++
			continue
		}
		pt = sanitizeRouteExecutionID(ctx, uc.affinity, tenantID, driverID, opCtx.JourneyID, pt)

		receivedAt := receivedBase.Add(time.Duration(idx) * time.Nanosecond)

		switch opCtx.Mode {
		case tdomain.IngestModeTrailOnly:
			ok := uc.acceptTrailPoint(pt, lastTrailAt)
			if !ok {
				dropped++
				continue
			}
			lastTrailAt = &pt.RecordedAt
		default:
			ok, err := uc.live.UpsertIfNewer(ctx, tenantID, opCtx.VehicleID, opCtx.JourneyID, pt, receivedAt, uc.minGap)
			if err != nil {
				return tdomain.IngestResult{}, err
			}
			if !ok {
				dropped++
				continue
			}
		}

		acceptedPts = append(acceptedPts, pt)
		receivedAts = append(receivedAts, receivedAt)
		accepted++
	}

	if len(acceptedPts) > 0 {
		if err := uc.trail.AppendBatch(ctx, tenantID, opCtx.VehicleID, opCtx.JourneyID, acceptedPts, receivedAts); err != nil {
			return tdomain.IngestResult{}, err
		}
	}

	return tdomain.IngestResult{
		VehicleID:     opCtx.VehicleID,
		JourneyID:     opCtx.JourneyID,
		AcceptedCount: accepted,
		DroppedCount:  dropped,
	}, nil
}

func (uc *IngestBatchUseCase) acceptTrailPoint(pt tdomain.TelemetryPoint, last *time.Time) bool {
	if last == nil {
		return true
	}
	return !pt.RecordedAt.Before(last.Add(uc.minGap))
}

func sanitizeRouteExecutionID(ctx context.Context, aff tdomain.ExecutionAffinityChecker, tenantID, driverID, journeyID uuid.UUID, pt tdomain.TelemetryPoint) tdomain.TelemetryPoint {
	if pt.RouteExecutionID == nil {
		return pt
	}
	id := *pt.RouteExecutionID
	if aff == nil || !aff.ExecutionBelongsToDriverJourney(ctx, tenantID, driverID, journeyID, id) {
		pt.RouteExecutionID = nil
	}
	return pt
}

package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	tdomain "github.com/FlavioVilaca/tracking/internal/telemetry/domain"
)

var (
	ErrExecutionNotEligibleForKm = errors.New("route execution not eligible for gps km computation")
	ErrExecutionWindowIncomplete = errors.New("route execution missing time window")
)

// ComputeRouteExecutionKmUseCase aggregates trail distance for one execution.
type ComputeRouteExecutionKmUseCase struct {
	ctxReader tdomain.ExecutionContextReader
	trail     tdomain.TrailQueryReader
	metrics   tdomain.RouteExecutionGpsMetricsStore
	live      tdomain.LivePositionStore
	cfg       tdomain.DistanceConfig
	now       func() time.Time
}

func NewComputeRouteExecutionKmUseCase(
	ctxReader tdomain.ExecutionContextReader,
	trail tdomain.TrailQueryReader,
	metrics tdomain.RouteExecutionGpsMetricsStore,
	live tdomain.LivePositionStore,
) *ComputeRouteExecutionKmUseCase {
	return &ComputeRouteExecutionKmUseCase{
		ctxReader: ctxReader,
		trail:     trail,
		metrics:   metrics,
		live:      live,
		cfg:       tdomain.DefaultDistanceConfig(),
		now:       time.Now,
	}
}

func (uc *ComputeRouteExecutionKmUseCase) Execute(ctx context.Context, tenantID, routeExecutionID uuid.UUID) error {
	if uc == nil || uc.ctxReader == nil || uc.trail == nil || uc.metrics == nil {
		return errors.New("compute route execution km: nil dependencies")
	}
	w, err := uc.ctxReader.GetExecutionTrailWindow(ctx, tenantID, routeExecutionID)
	if err != nil {
		return err
	}
	if !executionEligibleForKm(w.Status) {
		return ErrExecutionNotEligibleForKm
	}
	if w.StartedAt.IsZero() || w.EndedAt.IsZero() {
		return ErrExecutionWindowIncomplete
	}

	points, err := uc.trail.ListTrailPoints(ctx, tenantID, w.VehicleID, w.StartedAt, w.EndedAt)
	if err != nil {
		return err
	}

	km, pointCount, quality := tdomain.ComputeTrailKm(points, uc.cfg)
	estimated := false
	var usefulKm *float64

	switch quality {
	case tdomain.GpsQualityUnavailable:
		estimated = true
		if w.EstimatedKm != nil {
			v := *w.EstimatedKm
			usefulKm = &v
		} else {
			zero := 0.0
			usefulKm = &zero
		}
	default:
		usefulKm = &km
	}

	computedAt := uc.now().UTC()
	pc := pointCount
	row := tdomain.RouteExecutionGpsMetrics{
		RouteExecutionID:  routeExecutionID,
		TenantID:          tenantID,
		UsefulKm:          usefulKm,
		UsefulKmEstimated: estimated,
		PointCount:        &pc,
		Quality:           quality,
		AlgorithmVersion:  tdomain.AlgorithmVersionHaversineV1,
		ComputedAt:        &computedAt,
		FinalizedAt:       nil,
	}
	if err := uc.metrics.UpsertRouteExecutionMetrics(ctx, row); err != nil {
		return fmt.Errorf("persist execution gps metrics: %w", err)
	}
	if uc.live != nil {
		if err := uc.live.Delete(ctx, tenantID, w.VehicleID); err != nil {
			return fmt.Errorf("clear live position after route_end: %w", err)
		}
	}
	return nil
}

func executionEligibleForKm(status string) bool {
	return status == "completed" || status == "interrupted_contingency"
}

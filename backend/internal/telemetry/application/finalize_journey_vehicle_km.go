package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	tdomain "github.com/FlavioVilaca/tracking/internal/telemetry/domain"
)

var ErrJourneyNotClosed = errors.New("journey not closed")

// FinalizeJourneyVehicleKmUseCase computes dead km per vehicle when the driver journey ends.
type FinalizeJourneyVehicleKmUseCase struct {
	ctxReader   tdomain.ExecutionContextReader
	trail       tdomain.TrailQueryReader
	execMetrics tdomain.RouteExecutionGpsMetricsStore
	journeyMetrics tdomain.JourneyVehicleGpsMetricsStore
	computeExec *ComputeRouteExecutionKmUseCase
	cfg         tdomain.DistanceConfig
	now         func() time.Time
}

func NewFinalizeJourneyVehicleKmUseCase(
	ctxReader tdomain.ExecutionContextReader,
	trail tdomain.TrailQueryReader,
	execMetrics tdomain.RouteExecutionGpsMetricsStore,
	journeyMetrics tdomain.JourneyVehicleGpsMetricsStore,
	computeExec *ComputeRouteExecutionKmUseCase,
) *FinalizeJourneyVehicleKmUseCase {
	return &FinalizeJourneyVehicleKmUseCase{
		ctxReader:      ctxReader,
		trail:          trail,
		execMetrics:    execMetrics,
		journeyMetrics: journeyMetrics,
		computeExec:    computeExec,
		cfg:            tdomain.DefaultDistanceConfig(),
		now:            time.Now,
	}
}

func (uc *FinalizeJourneyVehicleKmUseCase) Execute(ctx context.Context, tenantID, journeyID uuid.UUID) error {
	if uc == nil || uc.ctxReader == nil || uc.trail == nil || uc.journeyMetrics == nil {
		return errors.New("finalize journey vehicle km: nil dependencies")
	}
	jw, err := uc.ctxReader.GetJourneyTrailWindow(ctx, tenantID, journeyID)
	if err != nil {
		return err
	}
	if jw.EndedAt.IsZero() {
		return ErrJourneyNotClosed
	}

	execs, err := uc.ctxReader.ListExecutionTrailWindowsForJourney(ctx, tenantID, journeyID)
	if err != nil {
		return err
	}

	finalizedAt := uc.now().UTC()
	if uc.computeExec != nil {
		for _, ex := range execs {
			if err := uc.computeExec.Execute(ctx, tenantID, ex.RouteExecutionID); err != nil {
				return fmt.Errorf("recompute execution %s: %w", ex.RouteExecutionID, err)
			}
			if uc.execMetrics != nil {
				_ = uc.execMetrics.FinalizeRouteExecutionMetrics(ctx, tenantID, ex.RouteExecutionID, finalizedAt)
			}
		}
	}

	usefulByVehicle := map[uuid.UUID]float64{}
	vehicles := map[uuid.UUID]struct{}{}
	for _, ex := range execs {
		vehicles[ex.VehicleID] = struct{}{}
		km := 0.0
		if uc.execMetrics != nil {
			if m, mErr := uc.execMetrics.GetRouteExecutionMetrics(ctx, tenantID, ex.RouteExecutionID); mErr == nil && m.UsefulKm != nil {
				km = *m.UsefulKm
			}
		}
		usefulByVehicle[ex.VehicleID] += km
	}

	for vid := range vehicles {
		points, err := uc.trail.ListTrailPoints(ctx, tenantID, vid, jw.StartedAt, jw.EndedAt)
		if err != nil {
			return err
		}
		totalKm, pointCount, quality := tdomain.ComputeTrailKm(points, uc.cfg)
		useful := usefulByVehicle[vid]
		dead := totalKm - useful
		if dead < 0 {
			dead = 0
		}
		pc := pointCount
		row := tdomain.JourneyVehicleGpsMetrics{
			TenantID:         tenantID,
			JourneyID:        journeyID,
			VehicleID:        vid,
			UsefulKm:         useful,
			DeadKm:           dead,
			PointCount:       &pc,
			Quality:          quality,
			AlgorithmVersion: tdomain.AlgorithmVersionHaversineV1,
			ComputedAt:       &finalizedAt,
			FinalizedAt:      &finalizedAt,
		}
		if err := uc.journeyMetrics.UpsertJourneyVehicleMetrics(ctx, row); err != nil {
			return err
		}
	}
	return nil
}

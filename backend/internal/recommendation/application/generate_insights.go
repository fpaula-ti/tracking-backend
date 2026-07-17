package application

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/recommendation/domain"
)

// GenerateInsightsUseCase runs batch insight generation per tenant (RN-15.1, D5).
type GenerateInsightsUseCase struct {
	fuelEfficiency domain.FuelEfficiencyReader
	occupancy      domain.OccupancyReader
	routes         domain.RouteReader
	repo           domain.InsightRepository
	tenants        domain.TenantLister
	thresholds     domain.Thresholds
	clock          domain.Clock
}

func NewGenerateInsightsUseCase(
	fuelEfficiency domain.FuelEfficiencyReader,
	occupancy domain.OccupancyReader,
	routes domain.RouteReader,
	repo domain.InsightRepository,
	tenants domain.TenantLister,
	thresholds domain.Thresholds,
	clock domain.Clock,
) *GenerateInsightsUseCase {
	if thresholds == (domain.Thresholds{}) {
		thresholds = domain.DefaultThresholds()
	}
	return &GenerateInsightsUseCase{
		fuelEfficiency: fuelEfficiency,
		occupancy:      occupancy,
		routes:         routes,
		repo:           repo,
		tenants:        tenants,
		thresholds:     thresholds,
		clock:          clock,
	}
}

func (uc *GenerateInsightsUseCase) RunForAllTenants(ctx context.Context, now time.Time) (int, error) {
	if uc.tenants == nil {
		return 0, nil
	}
	tenantIDs, err := uc.tenants.ActiveTenantIDs(ctx)
	if err != nil {
		return 0, err
	}
	total := 0
	for _, tenantID := range tenantIDs {
		n, err := uc.Run(ctx, tenantID, now)
		if err != nil {
			slog.Error("recommendation generation failed for tenant", "tenant_id", tenantID, "err", err)
			continue
		}
		total += n
	}
	return total, nil
}

func (uc *GenerateInsightsUseCase) Run(ctx context.Context, tenantID uuid.UUID, now time.Time) (int, error) {
	if uc.repo == nil {
		return 0, nil
	}
	if uc.clock != nil {
		now = uc.clock.Now().UTC()
	}
	validFrom := now
	validUntil := now.Add(24 * time.Hour)
	jobID := fmt.Sprintf("rec-gen-%s", now.Format("20060102T150405"))
	windowFrom := now.Add(-time.Duration(uc.thresholds.WindowDays) * 24 * time.Hour)

	var insights []domain.Insight

	if uc.occupancy != nil {
		occ, err := uc.occupancy.GetActiveRouteOccupancy(ctx, tenantID)
		if err != nil {
			return 0, err
		}
		insights = append(insights, domain.DetectLowOccupancy(tenantID, occ, uc.thresholds, validFrom, validUntil, jobID)...)
		insights = append(insights, domain.DetectOversizedVehicle(tenantID, occ, uc.thresholds, validFrom, validUntil, jobID)...)
	}

	if uc.fuelEfficiency != nil {
		metrics, err := uc.fuelEfficiency.ListRouteKmPerLiter(ctx, tenantID, windowFrom, validUntil)
		if err != nil {
			return 0, err
		}
		insights = append(insights, domain.DetectLowKmPerLiter(tenantID, metrics, uc.thresholds, validFrom, validUntil, jobID)...)
	}

	if uc.routes != nil {
		routes, err := uc.routes.GetActiveRoutesWithPickups(ctx, tenantID)
		if err != nil {
			return 0, err
		}
		insights = append(insights, domain.DetectGeoOverlap(tenantID, routes, uc.thresholds, validFrom, validUntil, jobID)...)
	}

	if len(insights) == 0 {
		return 0, nil
	}

	if err := uc.repo.CarryForwardState(ctx, tenantID, insights); err != nil {
		return 0, err
	}
	if err := uc.repo.InsertBatch(ctx, insights); err != nil {
		return 0, err
	}
	return len(insights), nil
}

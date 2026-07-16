package application

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"

	auditdomain "github.com/FlavioVilaca/tracking/internal/audit/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
	"github.com/FlavioVilaca/tracking/internal/tenant/domain"
)

// GetTenantConfigUseCase retrieves the operational config for a tenant.
type GetTenantConfigUseCase struct {
	repo domain.TenantRepository
}

func NewGetTenantConfigUseCase(repo domain.TenantRepository) *GetTenantConfigUseCase {
	return &GetTenantConfigUseCase{repo: repo}
}

func (uc *GetTenantConfigUseCase) Execute(ctx context.Context, tenantID uuid.UUID) (*domain.TenantConfig, error) {
	return uc.repo.GetConfig(ctx, tenantID)
}

// UpdateTenantConfigInput holds the new config values.
// All fields are required — the client sends the full config, not a partial patch.
type UpdateTenantConfigInput struct {
	TenantID                uuid.UUID
	MaxRouteDurationMin     int
	DefaultArrivalBufferMin int
	MinStopDistanceM        int
	GPSIntervalRouteS       int
	GPSIntervalIdleS        int
}

// UpdateTenantConfigUseCase validates and persists new config values.
type UpdateTenantConfigUseCase struct {
	repo  domain.TenantRepository
	audit auditdomain.Recorder
}

func NewUpdateTenantConfigUseCase(repo domain.TenantRepository, audit auditdomain.Recorder) *UpdateTenantConfigUseCase {
	return &UpdateTenantConfigUseCase{repo: repo, audit: audit}
}

func (uc *UpdateTenantConfigUseCase) Execute(ctx context.Context, in UpdateTenantConfigInput) (*domain.TenantConfig, error) {
	// Validate ranges (DB CHECK constraints are the last line of defence; validate here for 400 vs 500).
	if err := validateConfigRanges(in); err != nil {
		return nil, err
	}

	// Verify tenant exists.
	if _, err := uc.repo.GetByID(ctx, in.TenantID); err != nil {
		return nil, err
	}

	cfg := &domain.TenantConfig{
		TenantID:                in.TenantID,
		MaxRouteDurationMin:     in.MaxRouteDurationMin,
		DefaultArrivalBufferMin: in.DefaultArrivalBufferMin,
		MinStopDistanceM:        in.MinStopDistanceM,
		GPSIntervalRouteS:       in.GPSIntervalRouteS,
		GPSIntervalIdleS:        in.GPSIntervalIdleS,
	}

	if err := uc.repo.UpdateConfig(ctx, cfg); err != nil {
		return nil, err
	}

	if uc.audit != nil {
		uid := middleware.UserIDFromContext(ctx)
		role := middleware.UserRoleFromContext(ctx)
		tid := in.TenantID
		diff, _ := json.Marshal(map[string]any{
			"max_route_duration_min":     in.MaxRouteDurationMin,
			"default_arrival_buffer_min": in.DefaultArrivalBufferMin,
			"min_stop_distance_m":        in.MinStopDistanceM,
			"gps_interval_route_s":       in.GPSIntervalRouteS,
			"gps_interval_idle_s":        in.GPSIntervalIdleS,
		})
		uc.audit.Record(ctx, auditdomain.Event{
			TenantID:      &tid,
			ActorUserID:   uid,
			ActorRole:     role,
			Action:        "update",
			EntityType:    "tenant_config",
			EntityID:      &tid,
			DiffJSON:      diff,
			CorrelationID: middleware.CorrelationIDFromContext(ctx),
		})
	}

	return cfg, nil
}

func validateConfigRanges(in UpdateTenantConfigInput) error {
	type check struct {
		field    string
		value    int
		min, max int
	}
	checks := []check{
		{"max_route_duration_min", in.MaxRouteDurationMin, 30, 480},
		{"default_arrival_buffer_min", in.DefaultArrivalBufferMin, 0, 120},
		{"min_stop_distance_m", in.MinStopDistanceM, 0, 5000},
		{"gps_interval_route_s", in.GPSIntervalRouteS, 5, 60},
		{"gps_interval_idle_s", in.GPSIntervalIdleS, 10, 120},
	}
	for _, c := range checks {
		if c.value < c.min || c.value > c.max {
			return &domain.InvalidConfigRangeError{
				Field: c.field,
				Min:   c.min,
				Max:   c.max,
				Value: c.value,
			}
		}
	}
	return nil
}

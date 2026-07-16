package handler

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	dashapp "github.com/FlavioVilaca/tracking/internal/dashboard/application"
	dashdomain "github.com/FlavioVilaca/tracking/internal/dashboard/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/apierror"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
)

const (
	recommendationsType = "dashboard_recommendations_snapshot"
	cnhAlertsType       = "dashboard_cnh_alerts"
	fuelEfficiencyType  = "dashboard_fuel_efficiency"
)

// Handler exposes operational `/dashboard/*` read APIs (module 19, fork scope).
type Handler struct {
	recommendationsUC *dashapp.GetRecommendationsSnapshotUseCase
	cnhAlertsUC       *dashapp.GetCnhAlertsUseCase
	fuelEfficiencyUC  *dashapp.GetFuelEfficiencyUseCase
}

func New(
	recommendationsUC *dashapp.GetRecommendationsSnapshotUseCase,
	cnhAlertsUC *dashapp.GetCnhAlertsUseCase,
	fuelEfficiencyUC *dashapp.GetFuelEfficiencyUseCase,
) *Handler {
	return &Handler{
		recommendationsUC: recommendationsUC,
		cnhAlertsUC:       cnhAlertsUC,
		fuelEfficiencyUC:  fuelEfficiencyUC,
	}
}

// Routes mounts dashboard endpoints relative to `/api/v1/dashboard`.
func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Get("/recommendations-snapshot", h.getRecommendationsSnapshot)
	r.Get("/cnh-alerts", h.getCnhAlerts)
	r.Get("/fuel-efficiency", h.getFuelEfficiency)
	return r
}

type periodQuery struct {
	start                 time.Time
	end                   time.Time
	includeLowReliability bool
}

func parsePeriodQuery(r *http.Request) (periodQuery, error) {
	psRaw := r.URL.Query().Get("period_start")
	peRaw := r.URL.Query().Get("period_end")
	if psRaw == "" || peRaw == "" {
		return periodQuery{}, errPeriodRequired
	}
	ps, err := time.Parse("2006-01-02", psRaw)
	if err != nil {
		return periodQuery{}, errPeriodInvalid
	}
	pe, err := time.Parse("2006-01-02", peRaw)
	if err != nil {
		return periodQuery{}, errPeriodInvalid
	}
	includeLR := r.URL.Query().Get("include_low_reliability") == "true" || r.URL.Query().Get("include_low_reliability") == "1"
	return periodQuery{start: ps, end: pe, includeLowReliability: includeLR}, nil
}

var (
	errPeriodRequired = errors.New("period_start and period_end are required")
	errPeriodInvalid  = errors.New("period_start and period_end must be YYYY-MM-DD")
)

func writePeriodQueryError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, errPeriodRequired), errors.Is(err, errPeriodInvalid):
		apierror.BadRequest(w, err.Error(), nil)
		return true
	case errors.Is(err, dashdomain.ErrInvalidPeriod):
		apierror.UnprocessableEntityWithCode(w, "INVALID_PERIOD", err.Error(), nil)
		return true
	default:
		return false
	}
}

func (h *Handler) getRecommendationsSnapshot(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.recommendationsUC == nil {
		apierror.InternalServerError(w)
		return
	}
	tenantID := middleware.TenantIDFromContext(r.Context())
	counts, err := h.recommendationsUC.Execute(r.Context(), tenantID)
	if err != nil {
		apierror.Handle(w, err)
		return
	}
	if counts.OpenBySeverity == nil {
		counts.OpenBySeverity = map[string]int{}
	}
	apierror.JSONData(w, http.StatusOK, map[string]any{
		"type": recommendationsType,
		"attributes": map[string]any{
			"open_by_severity": counts.OpenBySeverity,
		},
	})
}

func parseLimit(raw string, def, max int) int {
	if raw == "" {
		return def
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < 1 {
		return def
	}
	if v > max {
		return max
	}
	return v
}

func (h *Handler) getCnhAlerts(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.cnhAlertsUC == nil {
		apierror.InternalServerError(w)
		return
	}
	limit := parseLimit(r.URL.Query().Get("limit"), 10, 50)
	tenantID := middleware.TenantIDFromContext(r.Context())
	snap, err := h.cnhAlertsUC.Execute(r.Context(), tenantID, limit)
	if err != nil {
		apierror.Handle(w, err)
		return
	}
	drivers := make([]map[string]any, 0, len(snap.Drivers))
	for _, d := range snap.Drivers {
		item := map[string]any{
			"driver_id":             d.DriverID.String(),
			"name":                  d.Name,
			"cnh_number":            d.CNHNumber,
			"cnh_expiry":            d.CNHExpiry,
			"cnh_status":            d.CNHStatus,
			"cnh_days_until_expiry": d.CNHDaysUntilExpiry,
		}
		drivers = append(drivers, item)
	}
	apierror.JSONData(w, http.StatusOK, map[string]any{
		"type": cnhAlertsType,
		"attributes": map[string]any{
			"expired_count":  snap.ExpiredCount,
			"expiring_count": snap.ExpiringCount,
			"drivers":        drivers,
		},
	})
}

func (h *Handler) getFuelEfficiency(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.fuelEfficiencyUC == nil {
		apierror.InternalServerError(w)
		return
	}
	pq, err := parsePeriodQuery(r)
	if err != nil {
		if writePeriodQueryError(w, err) {
			return
		}
		apierror.BadRequest(w, err.Error(), nil)
		return
	}
	limit := parseLimit(r.URL.Query().Get("limit"), 5, 20)
	tenantID := middleware.TenantIDFromContext(r.Context())
	snap, err := h.fuelEfficiencyUC.Execute(r.Context(), dashapp.GetFuelEfficiencyInput{
		TenantID:              tenantID,
		PeriodStart:           pq.start,
		PeriodEnd:             pq.end,
		Limit:                 limit,
		IncludeLowReliability: pq.includeLowReliability,
	})
	if err != nil {
		if writePeriodQueryError(w, err) {
			return
		}
		apierror.Handle(w, err)
		return
	}
	routes := make([]map[string]any, 0, len(snap.TopDeviationRoutes))
	for _, rt := range snap.TopDeviationRoutes {
		routes = append(routes, map[string]any{
			"route_id":                 rt.RouteID.String(),
			"route_name":               rt.RouteName,
			"consumption_km_per_liter": rt.ConsumptionKmPerLiter,
			"real_vs_planned_km_pct":     rt.RealVsPlannedKmPct,
			"deviation_from_100_pct":   rt.DeviationFrom100Pct,
			"rank":                     rt.Rank,
		})
	}
	attrs := map[string]any{
		"period_start":            snap.PeriodStart.Format("2006-01-02"),
		"period_end":              snap.PeriodEnd.Format("2006-01-02"),
		"include_low_reliability": snap.IncludeLowReliability,
		"fleet_avg_km_per_liter":  snap.FleetAvgKmPerLiter,
		"total_liters_allocated":  snap.TotalLitersAllocated,
		"total_useful_km":         snap.TotalUsefulKm,
		"top_deviation_routes":    routes,
	}
	apierror.JSONData(w, http.StatusOK, map[string]any{
		"type":       fuelEfficiencyType,
		"attributes": attrs,
	})
}

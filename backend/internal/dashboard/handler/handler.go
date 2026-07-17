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
	fuelEfficiencyType  = "dashboard_fuel_efficiency"
	savingsSourceType   = "dashboard_savings_source"
)

// Handler exposes operational `/dashboard/*` read APIs (module 19, fork scope).
type Handler struct {
	recommendationsUC *dashapp.GetRecommendationsSnapshotUseCase
	fuelEfficiencyUC  *dashapp.GetFuelEfficiencyUseCase
	savingsUC         *dashapp.ListPotentialSavingsSourcesUseCase
}

func New(
	recommendationsUC *dashapp.GetRecommendationsSnapshotUseCase,
	fuelEfficiencyUC *dashapp.GetFuelEfficiencyUseCase,
	savingsUC ...*dashapp.ListPotentialSavingsSourcesUseCase,
) *Handler {
	h := &Handler{
		recommendationsUC: recommendationsUC,
		fuelEfficiencyUC:  fuelEfficiencyUC,
	}
	if len(savingsUC) > 0 {
		h.savingsUC = savingsUC[0]
	}
	return h
}

// Routes mounts dashboard endpoints relative to `/api/v1/dashboard`.
func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Get("/recommendations-snapshot", h.getRecommendationsSnapshot)
	r.Get("/fuel-efficiency", h.getFuelEfficiency)
	r.Get("/potential-savings-sources", h.getPotentialSavingsSources)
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

func (h *Handler) getPotentialSavingsSources(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.savingsUC == nil {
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
	page := 1
	perPage := 25
	if v := r.URL.Query().Get("page"); v != "" {
		if n, e := strconv.Atoi(v); e == nil && n > 0 {
			page = n
		}
	}
	if v := r.URL.Query().Get("per_page"); v != "" {
		if n, e := strconv.Atoi(v); e == nil && n > 0 && n <= 100 {
			perPage = n
		}
	}
	tenantID := middleware.TenantIDFromContext(r.Context())
	pageResult, err := h.savingsUC.Execute(r.Context(), dashapp.ListPotentialSavingsSourcesInput{
		TenantID:    tenantID,
		PeriodStart: pq.start,
		PeriodEnd:   pq.end,
		Page:        page,
		PerPage:     perPage,
	})
	if err != nil {
		if writePeriodQueryError(w, err) {
			return
		}
		apierror.Handle(w, err)
		return
	}
	items := make([]map[string]any, 0, len(pageResult.Items))
	for _, item := range pageResult.Items {
		attrs := map[string]any{
			"simulation_id":   item.SimulationID.String(),
			"title":           item.Title,
			"created_at":      item.CreatedAt.UTC().Format(time.RFC3339),
			"assumptions_ref": item.AssumptionsRef,
		}
		if item.EstimatedLitersSaved != nil {
			attrs["estimated_liters_saved"] = *item.EstimatedLitersSaved
		}
		if item.DeltaKm != nil {
			attrs["delta_km"] = *item.DeltaKm
		}
		items = append(items, map[string]any{
			"type":       savingsSourceType,
			"attributes": attrs,
		})
	}
	apierror.JSON(w, http.StatusOK, map[string]any{
		"data": items,
		"pagination": map[string]any{
			"page":        pageResult.Pagination.Page,
			"per_page":    pageResult.Pagination.PerPage,
			"total":       pageResult.Pagination.Total,
			"total_pages": pageResult.Pagination.TotalPages,
		},
	})
}

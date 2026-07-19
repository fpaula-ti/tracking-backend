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
	summaryType           = "executive_dashboard_summary"
	topRouteType          = "dashboard_top_route"
	recommendationsType   = "dashboard_recommendations_snapshot"
	savingsSourceType     = "dashboard_delta_km_source"
	routeKmDeviationType  = "dashboard_route_km_deviation"
)

// Handler exposes operational `/dashboard/*` read APIs (module 19).
type Handler struct {
	summaryUC         *dashapp.GetSummaryUseCase
	topRoutesUC       *dashapp.GetTopRoutesUseCase
	recommendationsUC *dashapp.GetRecommendationsSnapshotUseCase
	routeKmDevUC      *dashapp.GetFuelEfficiencyUseCase
	savingsUC         *dashapp.ListPotentialSavingsSourcesUseCase
}

func New(
	summaryUC *dashapp.GetSummaryUseCase,
	topRoutesUC *dashapp.GetTopRoutesUseCase,
	recommendationsUC *dashapp.GetRecommendationsSnapshotUseCase,
	routeKmDevUC *dashapp.GetFuelEfficiencyUseCase,
	savingsUC *dashapp.ListPotentialSavingsSourcesUseCase,
) *Handler {
	return &Handler{
		summaryUC:         summaryUC,
		topRoutesUC:       topRoutesUC,
		recommendationsUC: recommendationsUC,
		routeKmDevUC:      routeKmDevUC,
		savingsUC:         savingsUC,
	}
}

// Routes mounts dashboard endpoints relative to `/api/v1/dashboard`.
func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Get("/summary", h.getSummary)
	r.Get("/top-routes-by-km", h.getTopRoutesByKm)
	r.Get("/recommendations-snapshot", h.getRecommendationsSnapshot)
	r.Get("/route-km-deviation", h.getRouteKmDeviation)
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

func (h *Handler) getSummary(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.summaryUC == nil {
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
	tenantID := middleware.TenantIDFromContext(r.Context())
	summary, err := h.summaryUC.Execute(r.Context(), dashapp.GetSummaryInput{
		TenantID:              tenantID,
		PeriodStart:           pq.start,
		PeriodEnd:             pq.end,
		IncludeLowReliability: pq.includeLowReliability,
	})
	if err != nil {
		if writePeriodQueryError(w, err) {
			return
		}
		apierror.Handle(w, err)
		return
	}
	totalKm := summary.TotalKm
	attrs := map[string]any{
		"period_start":            summary.PeriodStart.Format("2006-01-02"),
		"period_end":              summary.PeriodEnd.Format("2006-01-02"),
		"include_low_reliability": summary.IncludeLowReliability,
		"total_km":                totalKm,
		"avg_km_per_route":        summary.AvgKmPerRoute,
	}
	if summary.FleetAvgOccupancyPct != nil {
		attrs["fleet_avg_occupancy_pct"] = *summary.FleetAvgOccupancyPct
	}
	apierror.JSONData(w, http.StatusOK, map[string]any{
		"type":       summaryType,
		"attributes": attrs,
	})
}

func (h *Handler) getTopRoutesByKm(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.topRoutesUC == nil {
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
	routes, err := h.topRoutesUC.Execute(r.Context(), dashapp.GetTopRoutesInput{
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
	items := make([]map[string]any, 0, len(routes))
	for _, rt := range routes {
		items = append(items, map[string]any{
			"type": topRouteType,
			"attributes": map[string]any{
				"route_id":   rt.RouteID.String(),
				"route_name": rt.RouteName,
				"total_km":   rt.TotalKm,
				"rank":       rt.Rank,
			},
		})
	}
	apierror.JSON(w, http.StatusOK, map[string]any{"data": items})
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

func (h *Handler) getRouteKmDeviation(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.routeKmDevUC == nil {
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
	snap, err := h.routeKmDevUC.Execute(r.Context(), dashapp.GetFuelEfficiencyInput{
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
		realKm := rt.ConsumptionKmPerLiter
		plannedKm := 0.0
		if rt.RealVsPlannedKmPct > 0 {
			plannedKm = realKm * 100 / rt.RealVsPlannedKmPct
		}
		routes = append(routes, map[string]any{
			"route_id":               rt.RouteID.String(),
			"route_name":             rt.RouteName,
			"real_km":                realKm,
			"planned_km":             plannedKm,
			"real_vs_planned_km_pct": rt.RealVsPlannedKmPct,
			"deviation_from_100_pct": rt.DeviationFrom100Pct,
			"rank":                   rt.Rank,
		})
	}
	attrs := map[string]any{
		"period_start":            snap.PeriodStart.Format("2006-01-02"),
		"period_end":              snap.PeriodEnd.Format("2006-01-02"),
		"include_low_reliability": snap.IncludeLowReliability,
		"total_real_km":           snap.TotalUsefulKm,
		"top_deviation_routes":    routes,
	}
	apierror.JSONData(w, http.StatusOK, map[string]any{
		"type":       routeKmDeviationType,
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

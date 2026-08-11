package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	dashdomain "github.com/FlavioVilaca/tracking/internal/dashboard/domain"
)

const activeInsightFilter = `
	AND i.dismissed_at IS NULL
	AND i.valid_until > now()
	AND (i.snooze_until IS NULL OR i.snooze_until < now())
	AND NOT EXISTS (
		SELECT 1 FROM recommendation_snoozes rs
		WHERE rs.tenant_id = i.tenant_id
		  AND rs.insight_type = i.insight_type
		  AND rs.route_id = ANY(i.related_route_ids)
		  AND rs.snooze_until > now()
	)
`

// PostgresDashboardRepository implements dashboard read queries against PostgreSQL.
type PostgresDashboardRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresDashboardRepository(pool *pgxpool.Pool) *PostgresDashboardRepository {
	return &PostgresDashboardRepository{pool: pool}
}

func (r *PostgresDashboardRepository) poolOrErr() (*pgxpool.Pool, error) {
	if r == nil || r.pool == nil {
		return nil, errors.New("nil dashboard repository")
	}
	return r.pool, nil
}

func (r *PostgresDashboardRepository) GetExecutiveSummary(
	ctx context.Context,
	tenantID uuid.UUID,
	from, to time.Time,
	includeLowReliability bool,
) (dashdomain.ExecutiveSummary, error) {
	pool, err := r.poolOrErr()
	if err != nil {
		return dashdomain.ExecutiveSummary{}, err
	}
	out := dashdomain.ExecutiveSummary{
		PeriodStart:           from,
		PeriodEnd:             to,
		IncludeLowReliability: includeLowReliability,
		Currency:              dashdomain.CurrencyBRL,
	}
	row := pool.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(regm.useful_km), 0)::text,
			COALESCE(COUNT(DISTINCT re.route_id), 0)::bigint,
			AVG(
				CASE WHEN v.passenger_capacity > 0 THEN
					(SELECT COUNT(*)::float
					 FROM passengers p
					 WHERE p.route_id = re.route_id
					   AND p.tenant_id = re.tenant_id
					   AND p.status = 'active') / v.passenger_capacity * 100
				END
			)::text
		FROM route_executions re
		INNER JOIN route_execution_gps_metrics regm
			ON regm.route_execution_id = re.id AND regm.tenant_id = re.tenant_id
		LEFT JOIN vehicles v
			ON v.id = re.effective_vehicle_id AND v.tenant_id = re.tenant_id
		WHERE re.tenant_id = $1
		  AND re.started_at >= $2::date
		  AND re.started_at < ($3::date + interval '1 day')
		  AND re.status IN ('completed', 'interrupted_contingency')
		  AND ($4::bool OR regm.quality <> 'sparse')
	`, tenantID, from, to, includeLowReliability)

	var usefulKmStr, avgOccStr *string
	var routeCount int64
	if err := row.Scan(&usefulKmStr, &routeCount, &avgOccStr); err != nil {
		return dashdomain.ExecutiveSummary{}, err
	}
	usefulKm := parseDec(usefulKmStr)
	out.TotalKm = usefulKm
	if routeCount > 0 {
		out.AvgKmPerRoute = usefulKm / float64(routeCount)
	}
	out.TotalCost = 0
	out.AvgCostPerKm = out.AvgKmPerRoute
	if avgOccStr != nil && *avgOccStr != "" {
		v, e := strconv.ParseFloat(*avgOccStr, 64)
		if e == nil {
			out.FleetAvgOccupancyPct = &v
		}
	}
	return out, nil
}

func (r *PostgresDashboardRepository) GetTopRoutesByCost(
	ctx context.Context,
	tenantID uuid.UUID,
	from, to time.Time,
	limit int,
	includeLowReliability bool,
) ([]dashdomain.RouteRanking, error) {
	pool, err := r.poolOrErr()
	if err != nil {
		return nil, err
	}
	rows, err := pool.Query(ctx, `
		SELECT
			re.route_id,
			COALESCE(NULLIF(r.code, ''), NULLIF(r.internal_code, ''), r.name),
			COALESCE(SUM(regm.useful_km), 0)::text
		FROM route_executions re
		INNER JOIN route_execution_gps_metrics regm
			ON regm.route_execution_id = re.id AND regm.tenant_id = re.tenant_id
		INNER JOIN routes r ON r.id = re.route_id AND r.tenant_id = re.tenant_id
		WHERE re.tenant_id = $1
		  AND re.started_at >= $2::date
		  AND re.started_at < ($3::date + interval '1 day')
		  AND re.status IN ('completed', 'interrupted_contingency')
		  AND ($4::bool OR regm.quality <> 'sparse')
		GROUP BY re.route_id, r.code, r.internal_code, r.name
		ORDER BY SUM(regm.useful_km) DESC
		LIMIT $5
	`, tenantID, from, to, includeLowReliability, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []dashdomain.RouteRanking
	rank := 1
	for rows.Next() {
		var item dashdomain.RouteRanking
		var costStr string
		if err := rows.Scan(&item.RouteID, &item.RouteName, &costStr); err != nil {
			return nil, err
		}
		item.TotalKm = parseDec(&costStr)
		item.TotalCost = item.TotalKm
		item.Rank = rank
		rank++
		out = append(out, item)
	}
	return out, rows.Err()
}

func (r *PostgresDashboardRepository) GetRecommendationCounts(
	ctx context.Context,
	tenantID uuid.UUID,
) (dashdomain.RecommendationCounts, error) {
	pool, err := r.poolOrErr()
	if err != nil {
		return dashdomain.RecommendationCounts{}, err
	}
	query := fmt.Sprintf(`
		SELECT i.severity, count(*)::bigint
		FROM recommendation_insights i
		WHERE i.tenant_id = $1
		%s
		GROUP BY i.severity
	`, activeInsightFilter)
	rows, err := pool.Query(ctx, query, tenantID)
	if err != nil {
		return dashdomain.RecommendationCounts{}, err
	}
	defer rows.Close()
	counts := dashdomain.RecommendationCounts{OpenBySeverity: map[string]int{}}
	for rows.Next() {
		var severity string
		var n int64
		if err := rows.Scan(&severity, &n); err != nil {
			return dashdomain.RecommendationCounts{}, err
		}
		counts.OpenBySeverity[severity] = int(n)
	}
	if err := rows.Err(); err != nil {
		return dashdomain.RecommendationCounts{}, err
	}
	return counts, nil
}

func (r *PostgresDashboardRepository) GetPotentialSavingsSources(
	ctx context.Context,
	tenantID uuid.UUID,
	from, to time.Time,
	limit, offset int,
) (dashdomain.SavingsSourcesPage, error) {
	pool, err := r.poolOrErr()
	if err != nil {
		return dashdomain.SavingsSourcesPage{}, err
	}
	var total int64
	if err := pool.QueryRow(ctx, `
		SELECT count(*)::bigint
		FROM route_optimization_studies s
		INNER JOIN route_optimization_results r ON r.study_id = s.id
		WHERE s.tenant_id = $1
		  AND s.status IN ('completed', 'approved')
		  AND s.created_at::date >= $2::date
		  AND s.created_at::date <= $3::date
	`, tenantID, from, to).Scan(&total); err != nil {
		return dashdomain.SavingsSourcesPage{}, err
	}
	page := offset/limit + 1
	totalPages := int(total) / limit
	if int(total)%limit != 0 {
		totalPages++
	}
	if totalPages == 0 {
		totalPages = 1
	}

	rows, err := pool.Query(ctx, `
		SELECT s.id, s.name, s.created_at,
			((NULLIF(s.baseline_metrics->>'distance_meters', '')::numeric - r.proposed_distance_meters::numeric) / 1000)::text,
			(NULLIF(s.baseline_metrics->>'distance_meters', '')::numeric / 1000)::text,
			(r.proposed_distance_meters::numeric / 1000)::text,
			COALESCE(s.solver_version, 'vroom')
		FROM route_optimization_studies s
		INNER JOIN route_optimization_results r ON r.study_id = s.id
		WHERE s.tenant_id = $1
		  AND s.status IN ('completed', 'approved')
		  AND s.created_at::date >= $2::date
		  AND s.created_at::date <= $3::date
		ORDER BY s.created_at DESC
		LIMIT $4 OFFSET $5
	`, tenantID, from, to, limit, offset)
	if err != nil {
		return dashdomain.SavingsSourcesPage{}, err
	}
	defer rows.Close()
	var items []dashdomain.SavingsSource
	for rows.Next() {
		var item dashdomain.SavingsSource
		var deltaKmStr, kmBeforeStr, kmAfterStr *string
		var algo string
		if err := rows.Scan(&item.StudyID, &item.Title, &item.CreatedAt, &deltaKmStr, &kmBeforeStr, &kmAfterStr, &algo); err != nil {
			return dashdomain.SavingsSourcesPage{}, err
		}
		if deltaKmStr != nil && *deltaKmStr != "" {
			v := parseDec(deltaKmStr)
			item.DeltaKm = &v
		} else if kmBeforeStr != nil && kmAfterStr != nil {
			delta := parseDec(kmBeforeStr) - parseDec(kmAfterStr)
			item.DeltaKm = &delta
		}
		item.AssumptionsRef = fmt.Sprintf("route_optimization_study:%s;solver:%s", item.StudyID, algo)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return dashdomain.SavingsSourcesPage{}, err
	}
	return dashdomain.SavingsSourcesPage{
		Items: items,
		Pagination: dashdomain.PaginationResult{
			Page:       page,
			PerPage:    limit,
			Total:      total,
			TotalPages: totalPages,
		},
	}, nil
}

func (r *PostgresDashboardRepository) GetFuelEfficiency(
	ctx context.Context,
	tenantID uuid.UUID,
	from, to time.Time,
	limit int,
	includeLowReliability bool,
) (dashdomain.FuelEfficiencySnapshot, error) {
	_ = includeLowReliability
	pool, err := r.poolOrErr()
	if err != nil {
		return dashdomain.FuelEfficiencySnapshot{}, err
	}
	out := dashdomain.FuelEfficiencySnapshot{
		PeriodStart:           from,
		PeriodEnd:             to,
		IncludeLowReliability: includeLowReliability,
	}

	var litersStr, usefulKmStr *string
	row := pool.QueryRow(ctx, `
		SELECT
			0::text,
			COALESCE(SUM(regm.useful_km), 0)::text
		FROM route_executions re
		INNER JOIN route_execution_gps_metrics regm
			ON regm.route_execution_id = re.id AND regm.tenant_id = re.tenant_id
		WHERE re.tenant_id = $1
		  AND re.started_at >= $2::date
		  AND re.started_at < ($3::date + interval '1 day')
		  AND re.status IN ('completed', 'interrupted_contingency')
		  AND ($4::bool OR regm.quality <> 'sparse')
	`, tenantID, from, to, includeLowReliability)
	if err := row.Scan(&litersStr, &usefulKmStr); err != nil {
		return dashdomain.FuelEfficiencySnapshot{}, err
	}
	out.TotalLitersAllocated = parseDec(litersStr)
	out.TotalUsefulKm = parseDec(usefulKmStr)
	if out.TotalLitersAllocated > 0 {
		out.FleetAvgKmPerLiter = out.TotalUsefulKm / out.TotalLitersAllocated
	}

	rows, err := pool.Query(ctx, `
		SELECT
			r.id,
			COALESCE(NULLIF(r.code, ''), NULLIF(r.internal_code, ''), r.name),
			COALESCE(SUM(regm.useful_km), 0)::text,
			COALESCE(SUM(r.estimated_distance_km), 0)::text
		FROM routes r
		LEFT JOIN route_executions re ON re.route_id = r.id AND re.tenant_id = r.tenant_id
			AND re.started_at >= $2::date
			AND re.started_at < ($3::date + interval '1 day')
			AND re.status IN ('completed', 'interrupted_contingency')
		LEFT JOIN route_execution_gps_metrics regm
			ON regm.route_execution_id = re.id AND regm.tenant_id = re.tenant_id
			AND ($4::bool OR regm.quality <> 'sparse')
		WHERE r.tenant_id = $1
		GROUP BY r.id, r.code, r.internal_code, r.name
		HAVING COALESCE(SUM(regm.useful_km), 0) > 0
		ORDER BY
			CASE WHEN COALESCE(SUM(r.estimated_distance_km), 0) > 0
				THEN ABS(COALESCE(SUM(regm.useful_km), 0) - COALESCE(SUM(r.estimated_distance_km), 0))
					/ COALESCE(SUM(r.estimated_distance_km), 0)
				ELSE COALESCE(SUM(regm.useful_km), 0)
			END DESC
		LIMIT $5
	`, tenantID, from, to, includeLowReliability, limit)
	if err != nil {
		return dashdomain.FuelEfficiencySnapshot{}, err
	}
	defer rows.Close()
	rank := 1
	for rows.Next() {
		var rt dashdomain.FuelEfficiencyRouteDeviation
		var usefulRouteStr, plannedRouteStr string
		if err := rows.Scan(&rt.RouteID, &rt.RouteName, &usefulRouteStr, &plannedRouteStr); err != nil {
			return dashdomain.FuelEfficiencySnapshot{}, err
		}
		useful := parseDec(&usefulRouteStr)
		planned := parseDec(&plannedRouteStr)
		if planned > 0 {
			rt.RealVsPlannedKmPct = useful / planned * 100
			rt.DeviationFrom100Pct = rt.RealVsPlannedKmPct - 100
		}
		rt.Rank = rank
		rank++
		out.TopDeviationRoutes = append(out.TopDeviationRoutes, rt)
	}
	return out, rows.Err()
}

var _ dashdomain.DashboardRepository = (*PostgresDashboardRepository)(nil)

func parseDec(s *string) float64 {
	if s == nil || *s == "" {
		return 0
	}
	v, err := strconv.ParseFloat(*s, 64)
	if err != nil {
		return 0
	}
	return v
}

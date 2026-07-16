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
			COALESCE(SUM(crr.total_cost), 0)::text,
			COALESCE(SUM(crr.useful_km), 0)::text,
			AVG(crr.occupancy_pct)::text,
			(
				SELECT cs2.id
				FROM consolidation_snapshots cs2
				WHERE cs2.tenant_id = $1
				  AND cs2.period_start >= $2::date
				  AND cs2.period_end <= $3::date
				  AND cs2.status = 'completed'
				ORDER BY cs2.completed_at DESC NULLS LAST
				LIMIT 1
			)
		FROM consolidation_route_results crr
		INNER JOIN consolidation_snapshots cs
			ON cs.id = crr.snapshot_id AND cs.tenant_id = crr.tenant_id
		WHERE crr.tenant_id = $1
		  AND cs.period_start >= $2::date
		  AND cs.period_end <= $3::date
		  AND cs.status = 'completed'
		  AND ($4::bool OR crr.low_reliability_flag = false)
	`, tenantID, from, to, includeLowReliability)

	var totalCostStr, usefulKmStr, avgOccStr *string
	var snapshotID *uuid.UUID
	if err := row.Scan(&totalCostStr, &usefulKmStr, &avgOccStr, &snapshotID); err != nil {
		return dashdomain.ExecutiveSummary{}, err
	}
	out.TotalCost = parseDec(totalCostStr)
	usefulKm := parseDec(usefulKmStr)
	if usefulKm > 0 {
		out.AvgCostPerKm = out.TotalCost / usefulKm
	}
	if avgOccStr != nil && *avgOccStr != "" {
		v, e := strconv.ParseFloat(*avgOccStr, 64)
		if e == nil {
			out.FleetAvgOccupancyPct = &v
		}
	}
	out.ConsolidationSnapshotID = snapshotID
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
			crr.route_id,
			COALESCE(NULLIF(r.code, ''), NULLIF(r.internal_code, ''), r.name),
			SUM(crr.total_cost)::text
		FROM consolidation_route_results crr
		INNER JOIN consolidation_snapshots cs
			ON cs.id = crr.snapshot_id AND cs.tenant_id = crr.tenant_id
		INNER JOIN routes r ON r.id = crr.route_id AND r.tenant_id = crr.tenant_id
		WHERE crr.tenant_id = $1
		  AND cs.period_start >= $2::date
		  AND cs.period_end <= $3::date
		  AND cs.status = 'completed'
		  AND ($4::bool OR crr.low_reliability_flag = false)
		GROUP BY crr.route_id, r.code, r.internal_code, r.name
		ORDER BY SUM(crr.total_cost) DESC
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
		item.TotalCost = parseDec(&costStr)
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
		FROM route_simulations rs
		INNER JOIN route_simulation_results rsr
			ON rsr.simulation_id = rs.id AND rsr.tenant_id = rs.tenant_id
		WHERE rs.tenant_id = $1
		  AND rs.status IN ('proposed', 'pending_factory_approval', 'approved', 'scheduled', 'implemented')
		  AND rs.created_at::date >= $2::date
		  AND rs.created_at::date <= $3::date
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
		SELECT rs.id, rs.name, rs.created_at, rsr.estimated_savings::text, rs.algorithm_version
		FROM route_simulations rs
		INNER JOIN route_simulation_results rsr
			ON rsr.simulation_id = rs.id AND rsr.tenant_id = rs.tenant_id
		WHERE rs.tenant_id = $1
		  AND rs.status IN ('proposed', 'pending_factory_approval', 'approved', 'scheduled', 'implemented')
		  AND rs.created_at::date >= $2::date
		  AND rs.created_at::date <= $3::date
		ORDER BY rs.created_at DESC
		LIMIT $4 OFFSET $5
	`, tenantID, from, to, limit, offset)
	if err != nil {
		return dashdomain.SavingsSourcesPage{}, err
	}
	defer rows.Close()
	var items []dashdomain.SavingsSource
	for rows.Next() {
		var item dashdomain.SavingsSource
		var savingsStr string
		var algo string
		if err := rows.Scan(&item.SimulationID, &item.Title, &item.CreatedAt, &savingsStr, &algo); err != nil {
			return dashdomain.SavingsSourcesPage{}, err
		}
		item.EstimatedSavingsAmount = parseDec(&savingsStr)
		item.CurrencyCode = dashdomain.CurrencyBRL
		item.AssumptionsRef = fmt.Sprintf("simulation:%s;algorithm:%s", item.SimulationID, algo)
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

func (r *PostgresDashboardRepository) GetCnhAlerts(
	ctx context.Context,
	tenantID uuid.UUID,
	limit int,
) (dashdomain.CnhAlertsSnapshot, error) {
	pool, err := r.poolOrErr()
	if err != nil {
		return dashdomain.CnhAlertsSnapshot{}, err
	}
	out := dashdomain.CnhAlertsSnapshot{}
	const countQ = `
		SELECT
			COUNT(*) FILTER (WHERE cnh_expiry IS NOT NULL AND cnh_expiry < CURRENT_DATE)::int,
			COUNT(*) FILTER (WHERE cnh_expiry IS NOT NULL AND cnh_expiry >= CURRENT_DATE AND cnh_expiry <= CURRENT_DATE + INTERVAL '30 days')::int
		FROM drivers
		WHERE tenant_id = $1 AND status = 'active'`
	if err := pool.QueryRow(ctx, countQ, tenantID).Scan(&out.ExpiredCount, &out.ExpiringCount); err != nil {
		return dashdomain.CnhAlertsSnapshot{}, err
	}

	const listQ = `
		SELECT id, name, cnh_number, cnh_expiry,
		       CASE
		         WHEN cnh_expiry < CURRENT_DATE THEN 'expired'
		         ELSE 'expiring'
		       END AS cnh_status,
		       (cnh_expiry - CURRENT_DATE)::int AS days_until
		FROM drivers
		WHERE tenant_id = $1
		  AND status = 'active'
		  AND cnh_expiry IS NOT NULL
		  AND cnh_expiry <= CURRENT_DATE + INTERVAL '30 days'
		ORDER BY cnh_expiry ASC, name ASC
		LIMIT $2`
	rows, err := pool.Query(ctx, listQ, tenantID, limit)
	if err != nil {
		return dashdomain.CnhAlertsSnapshot{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var d dashdomain.CnhAlertDriver
		var cnhNum *string
		var expiry time.Time
		var days int
		if err := rows.Scan(&d.DriverID, &d.Name, &cnhNum, &expiry, &d.CNHStatus, &days); err != nil {
			return dashdomain.CnhAlertsSnapshot{}, err
		}
		d.CNHNumber = cnhNum
		d.CNHExpiry = expiry.Format("2006-01-02")
		d.CNHDaysUntilExpiry = &days
		out.Drivers = append(out.Drivers, d)
	}
	return out, rows.Err()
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
			COALESCE(SUM((oce.payload->>'liters')::double precision), 0)::text,
			COALESCE((
				SELECT SUM(regm.useful_km)
				FROM route_execution_gps_metrics regm
				INNER JOIN route_executions re ON re.id = regm.route_execution_id AND re.tenant_id = regm.tenant_id
				WHERE regm.tenant_id = $1
				  AND re.started_at >= $2::date
				  AND re.started_at < ($3::date + interval '1 day')
			), 0)::text
		FROM operational_cost_events oce
		WHERE oce.tenant_id = $1
		  AND oce.event_type = 'fuel_supply'
		  AND oce.occurred_at >= $2::date
		  AND oce.occurred_at < ($3::date + interval '1 day')
	`, tenantID, from, to)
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
			COALESCE(SUM((oce.payload->>'liters')::double precision), 0)::text,
			COALESCE(SUM(regm.useful_km), 0)::text
		FROM routes r
		LEFT JOIN route_executions re ON re.route_id = r.id AND re.tenant_id = r.tenant_id
			AND re.started_at >= $2::date
			AND re.started_at < ($3::date + interval '1 day')
		LEFT JOIN route_execution_gps_metrics regm ON regm.route_execution_id = re.id AND regm.tenant_id = re.tenant_id
		LEFT JOIN operational_cost_events oce ON oce.vehicle_id = r.vehicle_id AND oce.tenant_id = r.tenant_id
			AND oce.event_type = 'fuel_supply'
			AND oce.occurred_at >= $2::date
			AND oce.occurred_at < ($3::date + interval '1 day')
		WHERE r.tenant_id = $1
		GROUP BY r.id, r.code, r.internal_code, r.name
		HAVING COALESCE(SUM((oce.payload->>'liters')::double precision), 0) > 0
		ORDER BY COALESCE(SUM(regm.useful_km), 0) / NULLIF(SUM((oce.payload->>'liters')::double precision), 0) ASC NULLS LAST
		LIMIT $4
	`, tenantID, from, to, limit)
	if err != nil {
		return dashdomain.FuelEfficiencySnapshot{}, err
	}
	defer rows.Close()
	rank := 1
	for rows.Next() {
		var rt dashdomain.FuelEfficiencyRouteDeviation
		var litersRouteStr, usefulRouteStr string
		if err := rows.Scan(&rt.RouteID, &rt.RouteName, &litersRouteStr, &usefulRouteStr); err != nil {
			return dashdomain.FuelEfficiencySnapshot{}, err
		}
		liters := parseDec(&litersRouteStr)
		useful := parseDec(&usefulRouteStr)
		if liters > 0 {
			rt.ConsumptionKmPerLiter = useful / liters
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

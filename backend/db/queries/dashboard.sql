// Documental mirror of inline SQL in internal/dashboard/infrastructure/postgres_dashboard_repo.go

-- name: GetDashboardExecutiveSummary :one
SELECT
    COALESCE(SUM(regm.useful_km), 0)::text AS useful_km,
    COALESCE(SUM(regm.dead_km), 0)::text AS dead_km,
    AVG(
        CASE WHEN v.passenger_capacity > 0 THEN
            (SELECT COUNT(*)::float
             FROM passengers p
             WHERE p.route_id = re.route_id
               AND p.tenant_id = re.tenant_id
               AND p.status = 'active') / v.passenger_capacity * 100
        END
    )::text AS fleet_avg_occupancy_pct
FROM route_executions re
INNER JOIN route_execution_gps_metrics regm
    ON regm.route_execution_id = re.id AND regm.tenant_id = re.tenant_id
LEFT JOIN vehicles v
    ON v.id = re.effective_vehicle_id AND v.tenant_id = re.tenant_id
WHERE re.tenant_id = $1
  AND re.started_at >= $2::date
  AND re.started_at < ($3::date + interval '1 day')
  AND re.status IN ('completed', 'interrupted_contingency')
  AND ($4::bool OR regm.quality <> 'sparse');

-- name: ListDashboardTopRoutesByCost :many
SELECT
    re.route_id,
    COALESCE(NULLIF(r.code, ''), NULLIF(r.internal_code, ''), r.name) AS route_name,
    COALESCE(SUM(regm.useful_km), 0)::text AS useful_km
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
LIMIT $5;

-- name: CountDashboardActiveInsightsBySeverity :many
SELECT i.severity, count(*)::bigint
FROM recommendation_insights i
WHERE i.tenant_id = $1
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
GROUP BY i.severity;

-- name: CountDashboardPotentialSavingsSources :one
SELECT count(*)::bigint
FROM route_simulations rs
INNER JOIN route_simulation_results rsr
    ON rsr.simulation_id = rs.id AND rsr.tenant_id = rs.tenant_id
WHERE rs.tenant_id = $1
  AND rs.status IN ('proposed', 'pending_factory_approval', 'approved', 'scheduled', 'implemented')
  AND rs.created_at::date >= $2::date
  AND rs.created_at::date <= $3::date;

-- name: ListDashboardPotentialSavingsSources :many
SELECT rs.id, rs.name, rs.created_at, rsr.estimated_liters_saved::text, rs.algorithm_version
FROM route_simulations rs
INNER JOIN route_simulation_results rsr
    ON rsr.simulation_id = rs.id AND rsr.tenant_id = rs.tenant_id
WHERE rs.tenant_id = $1
  AND rs.status IN ('proposed', 'pending_factory_approval', 'approved', 'scheduled', 'implemented')
  AND rs.created_at::date >= $2::date
  AND rs.created_at::date <= $3::date
ORDER BY rs.created_at DESC
LIMIT $4 OFFSET $5;

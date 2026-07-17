// Documental mirror of inline SQL in internal/dashboard/infrastructure/postgres_dashboard_repo.go

-- name: GetDashboardExecutiveSummary :one
SELECT
    COALESCE(SUM(crr.total_cost), 0)::text AS total_cost,
    COALESCE(SUM(crr.useful_km), 0)::text AS useful_km,
    AVG(crr.occupancy_pct)::text AS fleet_avg_occupancy_pct,
    (
        SELECT cs2.id
        FROM consolidation_snapshots cs2
        WHERE cs2.tenant_id = $1
          AND cs2.period_start >= $2::date
          AND cs2.period_end <= $3::date
          AND cs2.status = 'completed'
        ORDER BY cs2.completed_at DESC NULLS LAST
        LIMIT 1
    ) AS consolidation_snapshot_id
FROM consolidation_route_results crr
INNER JOIN consolidation_snapshots cs
    ON cs.id = crr.snapshot_id AND cs.tenant_id = crr.tenant_id
WHERE crr.tenant_id = $1
  AND cs.period_start >= $2::date
  AND cs.period_end <= $3::date
  AND cs.status = 'completed'
  AND ($4::bool OR crr.low_reliability_flag = false);

-- name: ListDashboardTopRoutesByCost :many
SELECT
    crr.route_id,
    COALESCE(NULLIF(r.code, ''), NULLIF(r.internal_code, ''), r.name) AS route_name,
    SUM(crr.total_cost)::text AS total_cost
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

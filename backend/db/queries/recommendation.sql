-- Documental mirror of inline SQL in internal/recommendation/infrastructure/postgres_insight_repo.go

-- name: ListActiveInsights :many
-- Active = not dismissed, not snoozed, valid, no active type+route snooze
SELECT i.*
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
ORDER BY i.estimated_impact_score DESC NULLS LAST, i.created_at DESC
LIMIT $2 OFFSET $3;

-- name: CountActiveInsights :one
SELECT count(*)::bigint FROM recommendation_insights i
WHERE i.tenant_id = $1
  AND i.dismissed_at IS NULL
  AND i.valid_until > now()
  AND (i.snooze_until IS NULL OR i.snooze_until < now());

-- name: GetInsightByID :one
SELECT * FROM recommendation_insights WHERE tenant_id = $1 AND id = $2;

-- name: InsertInsightsBatch :exec
INSERT INTO recommendation_insights (
  id, tenant_id, insight_type, severity, title, summary, context,
  related_route_ids, estimated_impact_score, valid_from, valid_until,
  dismissed_at, dismissed_by, snooze_until, snoozed_by, batch_job_id
) VALUES (...);

-- name: DismissInsight :one
UPDATE recommendation_insights
SET dismissed_at = now(), dismissed_by = $3, context = $4
WHERE tenant_id = $1 AND id = $2
RETURNING *;

-- name: SnoozeInsight :one
UPDATE recommendation_insights
SET snooze_until = $3, snoozed_by = $4
WHERE tenant_id = $1 AND id = $2
RETURNING *;

-- name: UpsertTypeRouteSnooze :exec
INSERT INTO recommendation_snoozes (...)
ON CONFLICT (tenant_id, insight_type, route_id) DO UPDATE SET snooze_until = EXCLUDED.snooze_until;

-- name: GetActiveTypeRouteSnoozes :many
SELECT * FROM recommendation_snoozes WHERE tenant_id = $1 AND snooze_until > now();

-- name: GetActiveInsightCarryForward :one
SELECT dismissed_at, dismissed_by, snooze_until, snoozed_by
FROM recommendation_insights
WHERE tenant_id = $1 AND insight_type = $2 AND related_route_ids = $3::uuid[]
  AND (dismissed_at IS NOT NULL OR (snooze_until IS NOT NULL AND snooze_until > now()))
ORDER BY created_at DESC LIMIT 1;

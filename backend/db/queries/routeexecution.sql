-- Module 09 — route execution (reference SQL for repositories; mirrored in Go via pgx)
-- Tables: driver_journeys, route_executions, execution_events

-- name: InsertDriverJourney :one
-- INSERT INTO driver_journeys ... RETURNING *;

-- name: UpdateDriverJourneyClosed :one
-- UPDATE driver_journeys SET status='closed', ended_at=$..., end_lat=$..., end_lng=$..., updated_at=now()
--   WHERE id=$ AND tenant_id=$ AND status='active' RETURNING *;

-- name: InsertRouteExecution :one
-- INSERT INTO route_executions ... RETURNING *;

-- name: UpdateRouteExecutionStatus :one
-- UPDATE route_executions SET status=$..., updated_at=now(), ... conditional columns

-- name: InsertExecutionEvent :one
-- INSERT INTO execution_events ... RETURNING *;

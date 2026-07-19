-- sqlc queries for module 08: Routes
-- Must mirror internal/route/infrastructure/repository.go (Etapa 2 — docs/arquitetura/09-padroes-engenharia.md §3).
-- Run: (cd backend && sqlc generate) when sqlc is available in the environment.

-- name: InsertRoute :one
INSERT INTO routes (
    id, tenant_id, carrier_id, vehicle_id, driver_id, name, code, arrival_deadline, unit_cost,
    status, published_version
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8::time, $9, $10, $11
)
RETURNING created_at, updated_at;

-- name: GetRouteByID :one
SELECT id, tenant_id, carrier_id, vehicle_id, driver_id, name, code, arrival_deadline, unit_cost,
       encoded_polyline, estimated_distance_km, estimated_travel_duration_min, geometry_calculated_at,
       status, published_version, last_published_at, parameters_snapshot,
       duration_override_approved, duration_override_approved_by, duration_override_approved_at,
       created_at, updated_at
FROM routes WHERE tenant_id = $1 AND id = $2;

-- name: CountRoutes :one
SELECT COUNT(*)::int FROM routes WHERE tenant_id = $1;

-- name: UpdateRoute :one
UPDATE routes SET
    carrier_id = $3,
    vehicle_id = $4,
    driver_id = $5,
    name = $6,
    code = $7,
    arrival_deadline = $8::time,
    unit_cost = $9,
    updated_at = now()
WHERE tenant_id = $1 AND id = $2
RETURNING updated_at;

-- name: UpdateRouteGeometryClearOverride :exec
UPDATE routes SET
    encoded_polyline = $3,
    estimated_distance_km = $4,
    estimated_travel_duration_min = $5,
    geometry_calculated_at = now(),
    duration_override_approved = false,
    duration_override_approved_by = NULL,
    duration_override_approved_at = NULL,
    updated_at = now()
WHERE tenant_id = $1 AND id = $2;

-- name: UpdateRouteGeometryKeepOverride :exec
UPDATE routes SET
    encoded_polyline = $3,
    estimated_distance_km = $4,
    estimated_travel_duration_min = $5,
    geometry_calculated_at = now(),
    updated_at = now()
WHERE tenant_id = $1 AND id = $2;

-- name: UpdateRouteStatus :exec
UPDATE routes SET status = $3, updated_at = now() WHERE tenant_id = $1 AND id = $2;

-- name: ApproveRouteDurationOverride :exec
UPDATE routes SET
    duration_override_approved = true,
    duration_override_approved_by = $3,
    duration_override_approved_at = now(),
    updated_at = now()
WHERE tenant_id = $1 AND id = $2;

-- name: PublishRoute :exec
UPDATE routes SET
    status = 'published',
    published_version = published_version + 1,
    last_published_at = now(),
    parameters_snapshot = $3,
    updated_at = now()
WHERE tenant_id = $1 AND id = $2 AND status <> 'archived';

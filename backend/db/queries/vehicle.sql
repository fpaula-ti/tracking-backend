-- sqlc queries for module 05: Vehicles / Fleet
-- Must mirror internal/vehicle/infrastructure/repository.go (Etapa 2 — docs/arquitetura/09-padroes-engenharia.md §3).
-- Run: (cd backend && sqlc generate) when sqlc is available in the environment.

-- name: InsertVehicle :one
INSERT INTO vehicles (
    id, tenant_id, license_plate, internal_code, brand, model,
    manufacture_year, passenger_capacity, status, notes
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10
)
RETURNING id, tenant_id, license_plate, internal_code, brand, model,
    manufacture_year, passenger_capacity, status, notes, created_at, updated_at;

-- name: InsertVehicleStatusChangeBootstrap :exec
INSERT INTO vehicle_status_changes (
    id, tenant_id, vehicle_id, from_status, to_status, changed_by, reason, notes
) VALUES ($1, $2, $3, NULL, $4, $5, NULL, NULL);

-- name: GetVehicleByID :one
SELECT id, tenant_id, license_plate, internal_code, brand, model,
       manufacture_year, passenger_capacity, status, notes, created_at, updated_at
FROM vehicles
WHERE tenant_id = $1 AND id = $2;

-- name: CountVehicles :one
SELECT COUNT(*)::bigint FROM vehicles
WHERE tenant_id = $1
  AND ($2::varchar IS NULL OR status = $2)
  AND (
    $3::text IS NULL OR $3 = '' OR license_plate ILIKE '%' || $3 || '%'
    OR internal_code ILIKE '%' || $3 || '%'
    OR model ILIKE '%' || $3 || '%'
  );

-- name: ListVehiclesPage :many
SELECT id, tenant_id, license_plate, internal_code, brand, model,
       manufacture_year, passenger_capacity, status, notes, created_at, updated_at
FROM vehicles
WHERE tenant_id = $1
  AND ($2::varchar IS NULL OR status = $2)
  AND (
    $3::text IS NULL OR $3 = '' OR license_plate ILIKE '%' || $3 || '%'
    OR internal_code ILIKE '%' || $3 || '%'
    OR model ILIKE '%' || $3 || '%'
  )
ORDER BY created_at DESC, id DESC
LIMIT $4 OFFSET $5;

-- name: UpdateVehicle :one
UPDATE vehicles SET
    license_plate = $3,
    internal_code = $4,
    brand = $5,
    model = $6,
    manufacture_year = $7,
    passenger_capacity = $8,
    notes = $9,
    updated_at = now()
WHERE tenant_id = $1 AND id = $2
RETURNING id, tenant_id, license_plate, internal_code, brand, model,
    manufacture_year, passenger_capacity, status, notes, created_at, updated_at;

-- name: LockVehicleStatus :one
SELECT status FROM vehicles WHERE tenant_id = $1 AND id = $2 FOR UPDATE;

-- name: InsertVehicleStatusChange :exec
INSERT INTO vehicle_status_changes (
    id, tenant_id, vehicle_id, from_status, to_status, changed_by, reason, notes
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: UpdateVehicleStatus :exec
UPDATE vehicles SET status = $3, updated_at = now() WHERE tenant_id = $1 AND id = $2;

-- name: CountVehicleStatusHistory :one
SELECT COUNT(*)::bigint FROM vehicle_status_changes
WHERE tenant_id = $1 AND vehicle_id = $2
  AND ($3::timestamptz IS NULL OR changed_at >= $3)
  AND ($4::timestamptz IS NULL OR changed_at <= $4);

-- name: ListVehicleStatusHistoryPage :many
SELECT id, tenant_id, vehicle_id, from_status, to_status, changed_at, changed_by, reason, notes
FROM vehicle_status_changes
WHERE tenant_id = $1 AND vehicle_id = $2
  AND ($3::timestamptz IS NULL OR changed_at >= $3)
  AND ($4::timestamptz IS NULL OR changed_at <= $4)
ORDER BY changed_at DESC, id DESC
LIMIT $5 OFFSET $6;

-- name: VehicleExists :one
SELECT COUNT(*)::bigint FROM vehicles WHERE tenant_id = $1 AND id = $2;

-- name: HasActiveFixedCosts :one
SELECT EXISTS(
    SELECT 1 FROM vehicle_fixed_costs
    WHERE tenant_id = $1 AND vehicle_id = $2 AND effective_until IS NULL
) AS has_active;

-- name: InsertVehicleFixedCost :one
INSERT INTO vehicle_fixed_costs (
    id, tenant_id, vehicle_id, category, description, amount, periodicity,
    effective_from, effective_until, created_by
) VALUES ($1, $2, $3, $4, $5, $6::numeric, $7, $8, $9, $10)
RETURNING id, tenant_id, vehicle_id, category, description, amount::text, periodicity,
    effective_from, effective_until, created_by, created_at, updated_at;

-- name: GetVehicleFixedCostByID :one
SELECT id, tenant_id, vehicle_id, category, description, amount::text, periodicity,
       effective_from, effective_until, created_by, created_at, updated_at
FROM vehicle_fixed_costs
WHERE tenant_id = $1 AND id = $2;

-- name: ListVehicleFixedCosts :many
SELECT id, tenant_id, vehicle_id, category, description, amount::text, periodicity,
       effective_from, effective_until, created_by, created_at, updated_at
FROM vehicle_fixed_costs
WHERE tenant_id = $1 AND vehicle_id = $2
  AND ($3::bool = false OR effective_until IS NULL)
ORDER BY effective_from DESC, id DESC;

-- name: UpdateVehicleFixedCost :one
UPDATE vehicle_fixed_costs SET
    category = $3,
    description = $4,
    amount = $5::numeric,
    periodicity = $6,
    effective_from = $7,
    updated_at = now()
WHERE tenant_id = $1 AND id = $2 AND effective_until IS NULL
RETURNING id, tenant_id, vehicle_id, category, description, amount::text, periodicity,
    effective_from, effective_until, created_by, created_at, updated_at;

-- name: TerminateVehicleFixedCost :exec
UPDATE vehicle_fixed_costs SET effective_until = $3, updated_at = now()
WHERE tenant_id = $1 AND id = $2 AND effective_until IS NULL;

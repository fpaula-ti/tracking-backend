-- sqlc queries for module 05: Vehicles / Fleet
-- Must mirror internal/vehicle/infrastructure/repository.go (Etapa 2 — docs/arquitetura/09-padroes-engenharia.md §3).
-- Run: (cd backend && sqlc generate) when sqlc is available in the environment.

-- name: InsertVehicle :one
INSERT INTO vehicles (
    id, tenant_id, carrier_id, license_plate, internal_code, brand, model,
    manufacture_year, passenger_capacity, status, notes
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11
)
RETURNING id, tenant_id, carrier_id, license_plate, internal_code, brand, model,
    manufacture_year, passenger_capacity, status, notes, created_at, updated_at;

-- name: GetVehicleByID :one
SELECT id, tenant_id, carrier_id, license_plate, internal_code, brand, model,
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
SELECT id, tenant_id, carrier_id, license_plate, internal_code, brand, model,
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
    carrier_id = $3,
    license_plate = $4,
    internal_code = $5,
    brand = $6,
    model = $7,
    manufacture_year = $8,
    passenger_capacity = $9,
    notes = $10,
    updated_at = now()
WHERE tenant_id = $1 AND id = $2
RETURNING id, tenant_id, carrier_id, license_plate, internal_code, brand, model,
    manufacture_year, passenger_capacity, status, notes, created_at, updated_at;

-- name: UpdateVehicleStatus :exec
UPDATE vehicles SET status = $3, updated_at = now() WHERE tenant_id = $1 AND id = $2;

-- name: GetCarrierStatusInTenant :one
SELECT status FROM carriers WHERE tenant_id = $1 AND id = $2;

-- name: VehicleExists :one
SELECT COUNT(*)::bigint FROM vehicles WHERE tenant_id = $1 AND id = $2;

-- sqlc queries for module 06: Drivers / driver_monthly_costs
-- Must mirror internal/driver/infrastructure/repository.go (Etapa 2 — docs/arquitetura/09-padroes-engenharia.md §3).
-- Run: (cd backend && sqlc generate) when sqlc is available in the environment.

-- name: InsertDriverWithUserBootstrap :exec
-- (Orchestrated in Go via CreateDriverWithAuth — listed for parity with repository transaction.)

-- name: GetDriverByID :one
SELECT id, tenant_id, user_id, name, document, cnh_number, cnh_expiry,
       email, phone, address_street, address_number, address_neighborhood,
       address_city, address_state, base_lat, base_lng, status, notes, created_at, updated_at
FROM drivers
WHERE tenant_id = $1 AND id = $2;

-- name: CountDrivers :one
SELECT COUNT(*)::int FROM drivers
WHERE tenant_id = $1
  AND ($2::varchar IS NULL OR status = $2)
  AND (
    $3::text IS NULL OR $3 = '' OR name ILIKE '%' || $3 || '%'
    OR document ILIKE '%' || $3 || '%'
    OR cnh_number ILIKE '%' || $3 || '%'
  );

-- name: ListDriversPage :many
SELECT id, tenant_id, user_id, name, document, cnh_number, cnh_expiry,
       email, phone, address_street, address_number, address_neighborhood,
       address_city, address_state, base_lat, base_lng, status, notes, created_at, updated_at
FROM drivers
WHERE tenant_id = $1
  AND ($2::varchar IS NULL OR status = $2)
  AND (
    $3::text IS NULL OR $3 = '' OR name ILIKE '%' || $3 || '%'
    OR document ILIKE '%' || $3 || '%'
    OR cnh_number ILIKE '%' || $3 || '%'
  )
ORDER BY created_at DESC, id DESC
LIMIT $4 OFFSET $5;

-- name: InsertDriverMonthlyCost :one
INSERT INTO driver_monthly_costs (id, tenant_id, driver_id, year_month, amount, notes, created_by)
VALUES ($1, $2, $3, $4, $5::decimal, $6, $7)
RETURNING id, tenant_id, driver_id, year_month, amount::text, notes, created_by, created_at, superseded_by_id;

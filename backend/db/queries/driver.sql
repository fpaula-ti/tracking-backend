-- sqlc queries for module 06: Drivers
-- Must mirror internal/driver/infrastructure/repository.go (Etapa 2 — docs/arquitetura/09-padroes-engenharia.md §3).
-- Run: (cd backend && sqlc generate) when sqlc is available in the environment.

-- name: InsertDriverWithUserBootstrap :exec
-- (Orchestrated in Go via CreateDriverWithAuth — listed for parity with repository transaction.)

-- name: GetDriverByID :one
SELECT id, tenant_id, user_id, name, document, email, phone,
       base_lat, base_lng, status, created_at, updated_at
FROM drivers
WHERE tenant_id = $1 AND id = $2;

-- name: CountDrivers :one
SELECT COUNT(*)::int FROM drivers
WHERE tenant_id = $1
  AND ($2::varchar IS NULL OR status = $2)
  AND (
    $3::text IS NULL OR $3 = '' OR name ILIKE '%' || $3 || '%'
    OR document ILIKE '%' || $3 || '%'
    OR email ILIKE '%' || $3 || '%'
  );

-- name: ListDriversPage :many
SELECT id, tenant_id, user_id, name, document, email, phone,
       base_lat, base_lng, status, created_at, updated_at
FROM drivers
WHERE tenant_id = $1
  AND ($2::varchar IS NULL OR status = $2)
  AND (
    $3::text IS NULL OR $3 = '' OR name ILIKE '%' || $3 || '%'
    OR document ILIKE '%' || $3 || '%'
    OR email ILIKE '%' || $3 || '%'
  )
ORDER BY created_at DESC, id DESC
LIMIT $4 OFFSET $5;

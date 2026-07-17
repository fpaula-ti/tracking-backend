-- sqlc queries for module 01: Tenant
-- Keep aligned with internal/tenant/infrastructure/repository.go (pgx until sqlc is wired).

-- name: CreateTenant :one
INSERT INTO tenants (
    id, name, legal_name, document, email, phone, slug,
    address_street, address_number, address_complement, address_neighborhood,
    address_city, address_state, address_zip, lat, lng, notes,
    status, timezone, ibge_municipio_id
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20)
RETURNING created_at, updated_at;

-- name: CreateTenantConfig :one
INSERT INTO tenant_configs (tenant_id)
VALUES ($1)
RETURNING *;

-- name: GetTenantByID :one
SELECT t.id, t.name, t.legal_name, t.document, t.email, t.phone, t.slug,
       t.address_street, t.address_number, t.address_complement, t.address_neighborhood,
       t.address_city, t.address_state, t.address_zip, t.lat, t.lng, t.notes,
       t.status, t.timezone,
       t.ibge_municipio_id, m.nome, m.uf, t.created_at, t.updated_at
FROM tenants t
INNER JOIN ibge_municipios m ON m.codigo_ibge = t.ibge_municipio_id
WHERE t.id = $1;

-- name: GetTenantByDocument :one
SELECT t.id, t.name, t.legal_name, t.document, t.email, t.phone, t.slug,
       t.address_street, t.address_number, t.address_complement, t.address_neighborhood,
       t.address_city, t.address_state, t.address_zip, t.lat, t.lng, t.notes,
       t.status, t.timezone,
       t.ibge_municipio_id, m.nome, m.uf, t.created_at, t.updated_at
FROM tenants t
INNER JOIN ibge_municipios m ON m.codigo_ibge = t.ibge_municipio_id
WHERE t.document = $1;

-- name: ListTenants :many
SELECT t.id, t.name, t.legal_name, t.document, t.email, t.phone, t.slug,
       t.address_street, t.address_number, t.address_complement, t.address_neighborhood,
       t.address_city, t.address_state, t.address_zip, t.lat, t.lng, t.notes,
       t.status, t.timezone,
       t.ibge_municipio_id, m.nome, m.uf, t.created_at, t.updated_at
FROM tenants t
INNER JOIN ibge_municipios m ON m.codigo_ibge = t.ibge_municipio_id
WHERE ($1::varchar IS NULL OR t.status = $1)
ORDER BY t.created_at DESC
LIMIT $2 OFFSET $3;

-- name: CountTenants :one
SELECT COUNT(*) FROM tenants
WHERE ($1::varchar IS NULL OR status = $1);

-- name: UpdateTenant :one
UPDATE tenants
SET name                 = $2,
    legal_name           = $3,
    email                = $4,
    phone                = $5,
    slug                 = $6,
    address_street       = $7,
    address_number       = $8,
    address_complement   = $9,
    address_neighborhood = $10,
    address_city         = $11,
    address_state        = $12,
    address_zip          = $13,
    lat                  = $14,
    lng                  = $15,
    notes                = $16,
    timezone             = $17,
    ibge_municipio_id    = $18,
    updated_at           = now()
WHERE id = $1
RETURNING updated_at;

-- name: UpdateTenantStatus :one
UPDATE tenants t
SET status = $2, updated_at = now()
FROM ibge_municipios m
WHERE t.id = $1
  AND m.codigo_ibge = t.ibge_municipio_id
RETURNING t.id, t.name, t.legal_name, t.document, t.email, t.phone, t.slug,
          t.address_street, t.address_number, t.address_complement, t.address_neighborhood,
          t.address_city, t.address_state, t.address_zip, t.lat, t.lng, t.notes,
          t.status, t.timezone,
          t.ibge_municipio_id, m.nome, m.uf, t.created_at, t.updated_at;

-- name: GetTenantConfig :one
SELECT * FROM tenant_configs
WHERE tenant_id = $1;

-- name: UpdateTenantConfig :one
UPDATE tenant_configs
SET max_route_duration_min     = $2,
    default_arrival_buffer_min = $3,
    min_stop_distance_m        = $4,
    gps_interval_route_s       = $5,
    gps_interval_idle_s        = $6,
    updated_at                 = now()
WHERE tenant_id = $1
RETURNING *;

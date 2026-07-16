-- name: InsertOperationalCostEvent :one
INSERT INTO operational_cost_events (
    id, tenant_id, vehicle_id, event_type, occurred_at, amount, currency, source, created_by,
    refers_to_event_id, reason, payload, client_event_id
) VALUES (
    $1, $2, $3, $4, $5, $6::decimal, $7, $8, $9,
    $10, $11, $12::jsonb, $13
)
RETURNING id, tenant_id, vehicle_id, event_type, occurred_at,
    amount::text, currency, source, created_by, created_at,
    refers_to_event_id, reason, payload::text, client_event_id;

-- name: GetOperationalCostEventByClientEvent :one
SELECT id, tenant_id, vehicle_id, event_type, occurred_at,
    amount::text, currency, source, created_by, created_at,
    refers_to_event_id, reason, payload::text, client_event_id
FROM operational_cost_events
WHERE tenant_id = $1 AND client_event_id = $2;

-- name: GetOperationalCostEventByID :one
SELECT id, tenant_id, vehicle_id, event_type, occurred_at,
    amount::text, currency, source, created_by, created_at,
    refers_to_event_id, reason, payload::text, client_event_id
FROM operational_cost_events
WHERE tenant_id = $1 AND id = $2;

-- name: GetLastFuelOdometerKm :one
SELECT (payload->>'odometer_km')::double precision AS odometer_km
FROM operational_cost_events
WHERE tenant_id = $1 AND vehicle_id = $2 AND event_type = 'fuel_supply'
ORDER BY occurred_at DESC, created_at DESC
LIMIT 1;

-- name: ListOperationalCostEvents :many
SELECT id, tenant_id, vehicle_id, event_type, occurred_at,
    amount::text, currency, source, created_by, created_at,
    refers_to_event_id, reason, payload::text, client_event_id
FROM operational_cost_events
WHERE tenant_id = $1
  AND ($2::uuid IS NULL OR vehicle_id = $2)
  AND ($3::text IS NULL OR $3 = '' OR event_type = $3)
  AND ($4::timestamptz IS NULL OR occurred_at >= $4)
  AND ($5::timestamptz IS NULL OR occurred_at <= $5)
ORDER BY occurred_at DESC, created_at DESC
LIMIT $6 OFFSET $7;

-- name: CountOperationalCostEvents :one
SELECT count(*)::bigint
FROM operational_cost_events
WHERE tenant_id = $1
  AND ($2::uuid IS NULL OR vehicle_id = $2)
  AND ($3::text IS NULL OR $3 = '' OR event_type = $3)
  AND ($4::timestamptz IS NULL OR occurred_at >= $4)
  AND ($5::timestamptz IS NULL OR occurred_at <= $5);

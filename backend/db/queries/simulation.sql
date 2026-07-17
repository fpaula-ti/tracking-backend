-- name: InsertRouteSimulation :one
INSERT INTO route_simulations (
    id, tenant_id, client_id, name, description, simulation_type,
    input_route_ids, parameters, status, algorithm_version, created_by
) VALUES (
    $1, $2, $3, $4, $5, $6,
    $7::uuid[], $8::jsonb, $9, $10, $11
)
RETURNING
    id, tenant_id, client_id, name, description, simulation_type,
    input_route_ids, parameters, status, algorithm_version, created_by,
    created_at, updated_at, scheduled_implement_on, implemented_at, implemented_by,
    notifications_sent_at, rejection_reason, discard_reason, factory_approval_notes;

-- name: GetRouteSimulation :one
SELECT
    id, tenant_id, client_id, name, description, simulation_type,
    input_route_ids, parameters, status, algorithm_version, created_by,
    created_at, updated_at, scheduled_implement_on, implemented_at, implemented_by,
    notifications_sent_at, rejection_reason, discard_reason, factory_approval_notes
FROM route_simulations
WHERE tenant_id = $1 AND id = $2;

-- name: ListRouteSimulations :many
SELECT
    id, tenant_id, client_id, name, description, simulation_type,
    input_route_ids, parameters, status, algorithm_version, created_by,
    created_at, updated_at, scheduled_implement_on, implemented_at, implemented_by,
    notifications_sent_at, rejection_reason, discard_reason, factory_approval_notes
FROM route_simulations
WHERE tenant_id = $1
  AND ($2::uuid IS NULL OR client_id = $2)
  AND ($3::text IS NULL OR $3 = '' OR status = $3)
ORDER BY created_at DESC
LIMIT $4 OFFSET $5;

-- name: CountRouteSimulations :one
SELECT count(*)::bigint
FROM route_simulations
WHERE tenant_id = $1
  AND ($2::uuid IS NULL OR client_id = $2)
  AND ($3::text IS NULL OR $3 = '' OR status = $3);

-- name: UpdateRouteSimulationStatus :one
UPDATE route_simulations
SET
    status = $3,
    name = COALESCE($4, name),
    description = COALESCE($5, description),
    scheduled_implement_on = COALESCE($6, scheduled_implement_on),
    rejection_reason = COALESCE($7, rejection_reason),
    discard_reason = COALESCE($8, discard_reason),
    factory_approval_notes = COALESCE($9, factory_approval_notes),
    updated_at = now()
WHERE tenant_id = $1 AND id = $2
RETURNING
    id, tenant_id, client_id, name, description, simulation_type,
    input_route_ids, parameters, status, algorithm_version, created_by,
    created_at, updated_at, scheduled_implement_on, implemented_at, implemented_by,
    notifications_sent_at, rejection_reason, discard_reason, factory_approval_notes;

-- name: MarkRouteSimulationImplemented :one
UPDATE route_simulations
SET
    status = 'implemented',
    implemented_at = $3,
    implemented_by = $4,
    notifications_sent_at = COALESCE($5, notifications_sent_at),
    updated_at = now()
WHERE tenant_id = $1 AND id = $2 AND status = 'scheduled'
RETURNING
    id, tenant_id, client_id, name, description, simulation_type,
    input_route_ids, parameters, status, algorithm_version, created_by,
    created_at, updated_at, scheduled_implement_on, implemented_at, implemented_by,
    notifications_sent_at, rejection_reason, discard_reason, factory_approval_notes;

-- name: GetScheduledDueRouteSimulations :many
SELECT
    id, tenant_id, client_id, name, description, simulation_type,
    input_route_ids, parameters, status, algorithm_version, created_by,
    created_at, updated_at, scheduled_implement_on, implemented_at, implemented_by,
    notifications_sent_at, rejection_reason, discard_reason, factory_approval_notes
FROM route_simulations
WHERE status = 'scheduled'
  AND scheduled_implement_on IS NOT NULL
  AND scheduled_implement_on <= $1::date
ORDER BY scheduled_implement_on ASC, created_at ASC;

-- name: UpsertRouteSimulationResult :one
INSERT INTO route_simulation_results (
    id, tenant_id, simulation_id,
    km_before, km_after,
    estimated_liters_before, estimated_liters_after,
    estimated_liters_saved, confidence_interval_pct,
    proposed_routes, map_comparative_data, disclaimers
) VALUES (
    $1, $2, $3,
    $4, $5,
    $6, $7,
    $8, $9,
    $10::jsonb, $11::jsonb, $12::jsonb
)
ON CONFLICT (simulation_id) DO UPDATE SET
    km_before = EXCLUDED.km_before,
    km_after = EXCLUDED.km_after,
    estimated_liters_before = EXCLUDED.estimated_liters_before,
    estimated_liters_after = EXCLUDED.estimated_liters_after,
    estimated_liters_saved = EXCLUDED.estimated_liters_saved,
    confidence_interval_pct = EXCLUDED.confidence_interval_pct,
    proposed_routes = EXCLUDED.proposed_routes,
    map_comparative_data = EXCLUDED.map_comparative_data,
    disclaimers = EXCLUDED.disclaimers
RETURNING
    id, tenant_id, simulation_id,
    km_before, km_after,
    estimated_liters_before, estimated_liters_after,
    estimated_liters_saved, confidence_interval_pct,
    proposed_routes, map_comparative_data, disclaimers,
    proposal_pdf_internal_s3_key, proposal_pdf_factory_s3_key,
    created_at;

-- name: GetRouteSimulationResult :one
SELECT
    id, tenant_id, simulation_id,
    km_before, km_after,
    estimated_liters_before, estimated_liters_after,
    estimated_liters_saved, confidence_interval_pct,
    proposed_routes, map_comparative_data, disclaimers,
    proposal_pdf_internal_s3_key, proposal_pdf_factory_s3_key,
    created_at
FROM route_simulation_results
WHERE tenant_id = $1 AND simulation_id = $2;

-- name: SetRouteSimulationProposalPdfKeys :exec
UPDATE route_simulation_results
SET
    proposal_pdf_internal_s3_key = $3,
    proposal_pdf_factory_s3_key = $4
WHERE tenant_id = $1 AND simulation_id = $2;

-- name: InsertRouteSimulationInputSnapshot :exec
INSERT INTO route_simulation_input_snapshots (
    id, tenant_id, simulation_id, entity_type, entity_id, captured_entity_updated_at
) VALUES (
    $1, $2, $3, $4, $5, $6
)
ON CONFLICT (simulation_id, entity_type, entity_id) DO UPDATE SET
    captured_entity_updated_at = EXCLUDED.captured_entity_updated_at;

-- name: ListRouteSimulationInputSnapshots :many
SELECT
    id, tenant_id, simulation_id, entity_type, entity_id, captured_entity_updated_at, created_at
FROM route_simulation_input_snapshots
WHERE simulation_id = $1
ORDER BY entity_type, entity_id;

-- name: GetEntityUpdatedAtRoutes :many
SELECT id, updated_at
FROM routes
WHERE tenant_id = $1 AND id = ANY($2::uuid[]);

-- name: GetEntityUpdatedAtPassengers :many
SELECT id, updated_at
FROM passengers
WHERE tenant_id = $1 AND id = ANY($2::uuid[]);

-- name: GetEntityUpdatedAtVehicles :many
SELECT id, updated_at
FROM vehicles
WHERE tenant_id = $1 AND id = ANY($2::uuid[]);

-- name: GetEntityUpdatedAtPickupPoints :many
SELECT id, updated_at
FROM pickup_points
WHERE tenant_id = $1 AND id = ANY($2::uuid[]);

-- name: CountRoutesForClient :one
SELECT count(*)::bigint
FROM routes
WHERE tenant_id = $1 AND client_id = $2 AND id = ANY($3::uuid[]);

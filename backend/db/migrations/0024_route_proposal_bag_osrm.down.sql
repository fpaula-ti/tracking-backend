-- Rollback 0024

DELETE FROM role_permissions
WHERE permission_id IN (
    SELECT id FROM permissions WHERE code IN (
        'route.generate',
        'route.approve_proposal',
        'route.reject_proposal',
        'route.reorder_stops',
        'passenger.bag.read',
        'passenger.move_route'
    )
);

DELETE FROM permissions WHERE code IN (
    'route.generate',
    'route.approve_proposal',
    'route.reject_proposal',
    'route.reorder_stops',
    'passenger.bag.read',
    'passenger.move_route'
);

ALTER TABLE tenant_configs DROP COLUMN IF EXISTS pickup_point_snap_max_meters;

-- Revert pickup_points.reference_name NOT NULL only if no NULLs (safe rollback)
UPDATE pickup_points SET reference_name = COALESCE(NULLIF(trim(reference_name), ''), 'Parada') WHERE reference_name IS NULL;
ALTER TABLE pickup_points ALTER COLUMN reference_name SET NOT NULL;

-- Bag rows cannot satisfy NOT NULL on pickup_point_id; remove them on rollback (dev-only expectation).
DELETE FROM passengers WHERE pickup_point_id IS NULL;

ALTER TABLE passengers ALTER COLUMN pickup_point_id SET NOT NULL;

DROP TABLE IF EXISTS route_generation_execution_routes;
DROP TABLE IF EXISTS route_generation_executions;

DROP INDEX IF EXISTS idx_routes_tenant_approval_status;
ALTER TABLE routes DROP COLUMN IF EXISTS approval_status;

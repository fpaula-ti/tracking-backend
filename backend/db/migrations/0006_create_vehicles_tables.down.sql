DELETE FROM role_permissions
WHERE permission_id IN (
    SELECT id FROM permissions WHERE code IN (
        'vehicle.manage', 'cost.fixed.read', 'cost.fixed.update', 'cost.fixed.manage'
    )
);

DELETE FROM permissions WHERE code IN (
    'vehicle.manage', 'cost.fixed.read', 'cost.fixed.update', 'cost.fixed.manage'
);

DROP TRIGGER IF EXISTS tr_vehicle_status_changes_append_only ON vehicle_status_changes;
DROP FUNCTION IF EXISTS forbid_vehicle_status_changes_mutation();

DROP TABLE IF EXISTS vehicle_fixed_costs;
DROP TABLE IF EXISTS vehicle_status_changes;
DROP TABLE IF EXISTS vehicles;

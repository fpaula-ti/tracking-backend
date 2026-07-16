DELETE FROM role_permissions
WHERE permission_id IN (
    SELECT id FROM permissions WHERE code IN (
        'driver.update', 'cost.driver.read', 'cost.driver.create', 'cost.driver.correct'
    )
);

DELETE FROM permissions WHERE code IN (
    'driver.update', 'cost.driver.read', 'cost.driver.create', 'cost.driver.correct'
);

DROP TABLE IF EXISTS driver_monthly_costs;
DROP TABLE IF EXISTS drivers;

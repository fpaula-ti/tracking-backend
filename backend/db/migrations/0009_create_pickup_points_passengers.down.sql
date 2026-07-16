-- Rollback module 07

DELETE FROM role_permissions
WHERE permission_id IN (SELECT id FROM permissions WHERE code IN ('passenger.update', 'passenger.manage'));

DELETE FROM permissions WHERE code IN ('passenger.update', 'passenger.manage');

DROP TABLE IF EXISTS passengers;
DROP TABLE IF EXISTS pickup_points;

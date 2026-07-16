DELETE FROM role_permissions
WHERE permission_id IN (SELECT id FROM permissions WHERE code = 'route.publish');

DELETE FROM permissions WHERE code = 'route.publish';

DROP TABLE IF EXISTS route_internal_code_counters;
DROP TABLE IF EXISTS routes;

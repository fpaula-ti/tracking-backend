DELETE FROM role_permissions
WHERE permission_id IN (SELECT id FROM permissions WHERE code = 'simulation.request');

DELETE FROM permissions WHERE code = 'simulation.request';

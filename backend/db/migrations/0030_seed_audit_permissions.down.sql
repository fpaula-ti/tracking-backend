DELETE FROM role_permissions
WHERE permission_id IN (SELECT id FROM permissions WHERE code IN ('audit.read', 'audit.export'));

DELETE FROM permissions WHERE code IN ('audit.read', 'audit.export');

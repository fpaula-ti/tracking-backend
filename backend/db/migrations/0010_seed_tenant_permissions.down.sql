-- Revert tenant.create / tenant.manage seed.

DELETE FROM role_permissions
WHERE permission_id IN (
    SELECT id FROM permissions WHERE code IN ('tenant.create', 'tenant.manage')
);

DELETE FROM permissions WHERE code IN ('tenant.create', 'tenant.manage');

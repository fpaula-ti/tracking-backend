DELETE FROM role_permissions
WHERE permission_id IN (
    SELECT id FROM permissions WHERE code IN ('occurrence.read', 'occurrence.manage')
);

DELETE FROM permissions WHERE code IN ('occurrence.read', 'occurrence.manage');

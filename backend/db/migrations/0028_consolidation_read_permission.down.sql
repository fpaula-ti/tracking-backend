DELETE FROM role_permissions WHERE permission_id = (SELECT id FROM permissions WHERE code = 'consolidation.read');
DELETE FROM permissions WHERE code = 'consolidation.read';

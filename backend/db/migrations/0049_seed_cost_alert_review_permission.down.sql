DELETE FROM role_permissions
WHERE permission_id IN (SELECT id FROM permissions WHERE code = 'cost.alert.review');

DELETE FROM permissions WHERE code = 'cost.alert.review';

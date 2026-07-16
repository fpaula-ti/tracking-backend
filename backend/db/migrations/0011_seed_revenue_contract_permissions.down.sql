DELETE FROM role_permissions
WHERE permission_id = (SELECT id FROM permissions WHERE code = 'revenue_contract.values.read');

DELETE FROM permissions WHERE code = 'revenue_contract.values.read';

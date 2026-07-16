-- Reverse of 0016_seed_client_permissions.up.sql

DELETE FROM role_permissions
WHERE permission_id IN (
  SELECT id FROM permissions WHERE code IN ('client.read', 'client.create', 'client.update', 'client.manage')
);

DELETE FROM permissions
WHERE code IN ('client.read', 'client.create', 'client.update', 'client.manage');


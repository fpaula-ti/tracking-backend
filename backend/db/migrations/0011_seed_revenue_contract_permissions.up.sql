-- B3 / RN-03.7: atomic permission for viewing monetary fields on revenue contracts (RN-02.8).
-- Granted to tenant_admin, finance — not route_manager, operations, viewer, platform_*.

INSERT INTO permissions (code, description) VALUES
    ('revenue_contract.values.read', 'Ver valores monetários do contrato de receita (unit_value / global_value)')
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name IN ('tenant_admin', 'finance')
  AND p.code = 'revenue_contract.values.read'
ON CONFLICT (role_id, permission_id) DO NOTHING;

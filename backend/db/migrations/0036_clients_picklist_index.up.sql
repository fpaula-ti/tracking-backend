-- Dropdown de clientes (ORDER BY name com filtro por tenant).
CREATE INDEX IF NOT EXISTS idx_clients_tenant_name
    ON clients (tenant_id, name ASC, id ASC);

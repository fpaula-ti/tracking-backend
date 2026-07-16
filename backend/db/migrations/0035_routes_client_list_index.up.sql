-- Listagem paginada por cliente (ORDER BY created_at DESC).
CREATE INDEX IF NOT EXISTS idx_routes_tenant_client_created_at
    ON routes (tenant_id, client_id, created_at DESC, id DESC);

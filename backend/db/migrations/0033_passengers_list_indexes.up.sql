-- Listagem paginada de passageiros (tenant + ordenação por created_at).
CREATE INDEX IF NOT EXISTS idx_passengers_tenant_created_at
    ON passengers (tenant_id, created_at DESC, id DESC);

-- Filtro has_route=false (bolsa): sem JOIN em pickup_points.
CREATE INDEX IF NOT EXISTS idx_passengers_bag_created_at
    ON passengers (tenant_id, created_at DESC, id DESC)
    WHERE pickup_point_id IS NULL;

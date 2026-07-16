-- Module 08/07: route human approval (Proposta de Rota), motor executions, bolsa (passenger sem pickup), snap config.
-- Docs: docs/arquitetura/levantamento-tecnico-rotas-importacao-aprovacao.md · modulo-rotas.md RN-08.14+

-- 1) routes.approval_status — bloqueia execução (módulo 09) até aprovação humana
ALTER TABLE routes
    ADD COLUMN approval_status VARCHAR(30) NOT NULL DEFAULT 'approved'
        CHECK (approval_status IN ('approved', 'awaiting_approval'));

COMMENT ON COLUMN routes.approval_status IS 'Human approval for motor/manual composition changes: approved = operável para revisão de produto; awaiting_approval = Proposta de Rota.';

CREATE INDEX IF NOT EXISTS idx_routes_tenant_approval_status ON routes (tenant_id, approval_status);

-- 2) Execuções do motor (lista «Propostas automáticas»)
CREATE TABLE route_generation_executions (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID NOT NULL REFERENCES tenants(id),
    client_id   UUID REFERENCES clients(id),
    created_by  UUID NOT NULL REFERENCES users(id),
    status      VARCHAR(20) NOT NULL DEFAULT 'pending'
                CHECK (status IN ('pending', 'closed')),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_route_gen_exec_tenant_status ON route_generation_executions (tenant_id, status);
CREATE INDEX idx_route_gen_exec_tenant_created ON route_generation_executions (tenant_id, created_at DESC);

CREATE TABLE route_generation_execution_routes (
    execution_id UUID NOT NULL REFERENCES route_generation_executions(id) ON DELETE CASCADE,
    route_id     UUID NOT NULL REFERENCES routes(id) ON DELETE CASCADE,
    link_status  VARCHAR(20) NOT NULL DEFAULT 'pending'
                 CHECK (link_status IN ('pending', 'approved', 'rejected')),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (execution_id, route_id)
);

CREATE INDEX idx_route_gen_exec_routes_route ON route_generation_execution_routes (route_id);

-- 3) Bolsa: passageiro ativo pode existir sem pickup_point (sem rota)
ALTER TABLE passengers
    ALTER COLUMN pickup_point_id DROP NOT NULL;

COMMENT ON COLUMN passengers.pickup_point_id IS 'NULL = colaborador na bolsa (sem rota / sem paragem). Ativo com rota exige FK válido (regra de aplicação).';

-- 4) Paragem sem nome obrigatório na UI — persistência pode omitir
ALTER TABLE pickup_points
    ALTER COLUMN reference_name DROP NOT NULL;

-- 5) Snap to road — raio máximo (metros) por tenant
ALTER TABLE tenant_configs
    ADD COLUMN IF NOT EXISTS pickup_point_snap_max_meters INTEGER NOT NULL DEFAULT 50
        CHECK (pickup_point_snap_max_meters BETWEEN 10 AND 500);

COMMENT ON COLUMN tenant_configs.pickup_point_snap_max_meters IS 'Max distance (m) from map click to snapped road point (OSRM nearest).';

-- 6) RBAC — motores e propostas: apenas route_manager (matriz módulo 02)
INSERT INTO permissions (code, description) VALUES
    ('route.generate', 'Disparar motor de geração/encaixe de rotas e regenerar propostas'),
    ('route.approve_proposal', 'Aprovar rota em estado de proposta (Proposta de Rota → operacional)'),
    ('route.reject_proposal', 'Rejeitar rota em estado de proposta (sem persistência de motivo)'),
    ('route.reorder_stops', 'Reordenar paradas na rota (motor 6.2)'),
    ('passenger.bag.read', 'Listar e filtrar colaboradores sem rota (bolsa)'),
    ('passenger.move_route', 'Mover colaborador entre rotas / da bolsa para rota')
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'route_manager'
  AND p.code IN (
      'route.generate',
      'route.approve_proposal',
      'route.reject_proposal',
      'route.reorder_stops',
      'passenger.bag.read',
      'passenger.move_route'
  )
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- tenant_admin: same route/proposal/bolsa permissions (full tenant scope)
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'tenant_admin'
  AND p.code IN (
      'route.generate',
      'route.approve_proposal',
      'route.reject_proposal',
      'route.reorder_stops',
      'passenger.bag.read',
      'passenger.move_route'
  )
ON CONFLICT (role_id, permission_id) DO NOTHING;

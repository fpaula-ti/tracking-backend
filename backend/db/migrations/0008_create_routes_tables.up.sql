-- Module 08 v3.0: routes (planeamento + publicação) com códigos duais e operational_status.
-- Docs: docs/modulos/08-gestao-rotas/dados-gestao-rotas.md v2.0 · docs/modulos/08-gestao-rotas/modulo-rotas.md v3.0
-- Skill: .cursor/skills/module-08-route/SKILL.md v3.0
--
-- Breaking changes vs v2 (sem dados em produção — reescrita direta):
--   * code: passa a NOT NULL + UNIQUE por tenant (editável pelo operador).
--   * internal_code: NOVO, NOT NULL + UNIQUE por tenant; formato R-<slug-cliente>-<seq>;
--     gerado pelo serviço e imutável após criação.
--   * operational_status: NOVO; governado exclusivamente pelo módulo 03 via adapter
--     (active | inactive_pending | inactive).
--   * operational_status_changed_at: timestamp da última transição.

CREATE TABLE routes (
    id                              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id                       UUID NOT NULL REFERENCES tenants(id),
    client_id                       UUID NOT NULL REFERENCES clients(id),
    vehicle_id                      UUID NOT NULL REFERENCES vehicles(id),
    driver_id                       UUID NOT NULL REFERENCES drivers(id),

    internal_code                   VARCHAR(80)  NOT NULL,
    code                            VARCHAR(50)  NOT NULL,
    name                            VARCHAR(200) NOT NULL,
    arrival_deadline                TIME         NOT NULL,

    status                          VARCHAR(20)  NOT NULL DEFAULT 'draft'
                                    CHECK (status IN ('draft', 'published', 'archived')),

    operational_status              VARCHAR(20)  NOT NULL DEFAULT 'inactive'
                                    CHECK (operational_status IN ('active', 'inactive_pending', 'inactive')),
    operational_status_changed_at   TIMESTAMPTZ  NOT NULL DEFAULT now(),

    encoded_polyline                TEXT,
    estimated_distance_km           DECIMAL(10,3)
                                    CHECK (estimated_distance_km IS NULL OR estimated_distance_km >= 0),
    estimated_travel_duration_min   INTEGER
                                    CHECK (estimated_travel_duration_min IS NULL OR estimated_travel_duration_min >= 0),
    geometry_calculated_at          TIMESTAMPTZ,

    published_version               INTEGER      NOT NULL DEFAULT 0
                                    CHECK (published_version >= 0),
    last_published_at               TIMESTAMPTZ,
    parameters_snapshot             JSONB,

    duration_override_approved      BOOLEAN      NOT NULL DEFAULT FALSE,
    duration_override_approved_by   UUID         REFERENCES users(id),
    duration_override_approved_at   TIMESTAMPTZ,

    created_at                      TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at                      TIMESTAMPTZ  NOT NULL DEFAULT now(),

    CONSTRAINT uq_routes_tenant_internal_code UNIQUE (tenant_id, internal_code),
    CONSTRAINT uq_routes_tenant_code          UNIQUE (tenant_id, code)
);

COMMENT ON COLUMN routes.internal_code IS 'Código interno imutável (R-<slug-cliente>-<seq>) gerado pelo sistema na criação. Identidade técnica para auditoria.';
COMMENT ON COLUMN routes.code IS 'Código comercial editável pelo operador, único por tenant.';
COMMENT ON COLUMN routes.operational_status IS 'Governado pelo módulo 03 via RouteOperationalStatusPort. API pública não aceita mutação direta.';

CREATE INDEX idx_routes_tenant              ON routes (tenant_id);
CREATE INDEX idx_routes_tenant_status       ON routes (tenant_id, status);
CREATE INDEX idx_routes_tenant_operational  ON routes (tenant_id, operational_status);
CREATE INDEX idx_routes_tenant_client       ON routes (tenant_id, client_id);
CREATE INDEX idx_routes_vehicle             ON routes (tenant_id, vehicle_id);
CREATE INDEX idx_routes_driver              ON routes (tenant_id, driver_id);

-- Contador por (tenant, cliente) para geração atômica de internal_code.
-- Alternativa mais simples que advisory lock + MAX+1, e resistente a concorrência.
CREATE TABLE route_internal_code_counters (
    tenant_id   UUID    NOT NULL REFERENCES tenants(id),
    client_id   UUID    NOT NULL REFERENCES clients(id),
    next_seq    INTEGER NOT NULL DEFAULT 1 CHECK (next_seq >= 1),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),

    PRIMARY KEY (tenant_id, client_id)
);

COMMENT ON TABLE route_internal_code_counters IS
    'Contador sequencial de internal_code por (tenant, cliente). Serviço GenerateInternalCode faz UPSERT ... RETURNING next_seq e incrementa.';

-- Publicação e aprovação de excedente de duração (RN-08.3; skill módulo 08 §5)
INSERT INTO permissions (code, description) VALUES
    ('route.publish', 'Publicar rotas e aprovar excedente de duração estimada')
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'tenant_admin' AND p.code = 'route.publish'
ON CONFLICT (role_id, permission_id) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'route_manager' AND p.code = 'route.publish'
ON CONFLICT (role_id, permission_id) DO NOTHING;

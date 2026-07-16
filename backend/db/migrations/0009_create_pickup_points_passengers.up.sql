-- Module 07: pickup_points + passengers (docs/modulos/07-gestao-passageiros/dados-gestao-passageiros.md)
-- Preconditions: tenants, users, roles, clients (03), routes (08)

CREATE TABLE pickup_points (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID NOT NULL REFERENCES tenants(id),
    route_id            UUID NOT NULL REFERENCES routes(id),
    sequence_order      INTEGER NOT NULL CHECK (sequence_order >= 1),
    reference_name      VARCHAR(200) NOT NULL,
    address_description VARCHAR(500),
    lat                 DECIMAL(10,7) NOT NULL,
    lng                 DECIMAL(10,7) NOT NULL,
    status              VARCHAR(20) NOT NULL DEFAULT 'active'
                        CHECK (status IN ('active', 'inactive')),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT uq_pickup_points_route_sequence UNIQUE (tenant_id, route_id, sequence_order)
);

CREATE INDEX idx_pickup_points_route ON pickup_points (tenant_id, route_id);
CREATE INDEX idx_pickup_points_route_status ON pickup_points (tenant_id, route_id, status);

CREATE TABLE passengers (
    id                        UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id                 UUID NOT NULL REFERENCES tenants(id),
    user_id                   UUID NOT NULL REFERENCES users(id),
    client_id                 UUID NOT NULL REFERENCES clients(id),
    pickup_point_id           UUID NOT NULL REFERENCES pickup_points(id),
    name                      VARCHAR(200) NOT NULL,
    document                  VARCHAR(20),
    residential_street        VARCHAR(300) NOT NULL,
    residential_number        VARCHAR(20),
    residential_neighborhood  VARCHAR(100),
    residential_city          VARCHAR(100) NOT NULL,
    residential_state         VARCHAR(2) NOT NULL,
    residential_zip           VARCHAR(8),
    residential_lat           DECIMAL(10,7),
    residential_lng           DECIMAL(10,7),
    geocode_quality           VARCHAR(20) NOT NULL DEFAULT 'none'
                              CHECK (geocode_quality IN ('none', 'partial', 'ok')),
    photo_url                 VARCHAR(500),
    status                    VARCHAR(20) NOT NULL DEFAULT 'active'
                              CHECK (status IN ('active', 'inactive')),
    notes                     TEXT,
    created_at                TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at                TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT uq_passengers_user UNIQUE (user_id),
    CONSTRAINT uq_passengers_tenant_document UNIQUE (tenant_id, document)
);

CREATE INDEX idx_passengers_tenant ON passengers (tenant_id);
CREATE INDEX idx_passengers_tenant_status ON passengers (tenant_id, status);
CREATE INDEX idx_passengers_pickup_point ON passengers (tenant_id, pickup_point_id);
CREATE INDEX idx_passengers_client ON passengers (tenant_id, client_id);

-- Permissões adicionais (skill módulo 07 §5; contracts/module-07-passenger.yaml)
INSERT INTO permissions (code, description) VALUES
    ('passenger.update', 'Atualizar passageiros e mover entre pontos de coleta'),
    ('passenger.manage', 'Gerir ativação, reordenar pontos e estado de pontos de coleta')
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'tenant_admin' AND p.code IN ('passenger.update', 'passenger.manage')
ON CONFLICT (role_id, permission_id) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'route_manager' AND p.code IN ('passenger.update', 'passenger.manage')
ON CONFLICT (role_id, permission_id) DO NOTHING;

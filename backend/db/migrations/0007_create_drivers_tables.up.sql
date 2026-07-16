-- Module 06: drivers + driver_monthly_costs (immutable monthly cost ledger)
-- DDL: docs/modulos/06-gestao-motoristas/dados-gestao-motoristas.md

CREATE TABLE drivers (
    id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id               UUID NOT NULL REFERENCES tenants(id),
    user_id                 UUID NOT NULL REFERENCES users(id),
    name                    VARCHAR(200) NOT NULL,
    document                VARCHAR(20),
    cnh_number              VARCHAR(20),
    cnh_expiry              DATE,
    email                   VARCHAR(255),
    phone                   VARCHAR(20),
    address_street          VARCHAR(300),
    address_number          VARCHAR(20),
    address_neighborhood    VARCHAR(100),
    address_city            VARCHAR(100),
    address_state           VARCHAR(2),
    base_lat                DECIMAL(10,7),
    base_lng                DECIMAL(10,7),
    status                  VARCHAR(20) NOT NULL DEFAULT 'active'
                            CHECK (status IN ('active', 'inactive')),
    notes                   TEXT,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT uq_drivers_user    UNIQUE (user_id),
    CONSTRAINT uq_drivers_tenant_document
        UNIQUE (tenant_id, document)
);

CREATE INDEX idx_drivers_tenant        ON drivers (tenant_id);
CREATE INDEX idx_drivers_tenant_status ON drivers (tenant_id, status);

CREATE TABLE driver_monthly_costs (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID NOT NULL REFERENCES tenants(id),
    driver_id         UUID NOT NULL REFERENCES drivers(id) ON DELETE CASCADE,
    year_month        VARCHAR(7) NOT NULL
                      CHECK (year_month ~ '^\d{4}-(0[1-9]|1[0-2])$'),
    amount            DECIMAL(12,2) NOT NULL
                      CHECK (amount >= 0),
    notes             VARCHAR(500),
    created_by        UUID NOT NULL REFERENCES users(id),
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    superseded_by_id  UUID REFERENCES driver_monthly_costs(id)
        DEFERRABLE INITIALLY DEFERRED
);

-- At most one "active" row per driver/month: active rows key by year_month;
-- superseded rows key by id::text so the slot frees before INSERT of the replacement (RN-06.8, dados-gestao-motoristas.md).
CREATE UNIQUE INDEX uq_driver_monthly_cost_slot
    ON driver_monthly_costs (
        tenant_id,
        driver_id,
        (CASE WHEN superseded_by_id IS NULL THEN year_month ELSE id::text END)
    );

CREATE INDEX idx_driver_monthly_costs_driver
    ON driver_monthly_costs (tenant_id, driver_id);

-- Atomic permissions (module 06 + RN-06.8 ledger)
INSERT INTO permissions (code, description) VALUES
    ('driver.update',            'Editar dados cadastrais do motorista'),
    ('cost.driver.read',         'Ver custos mensais do motorista'),
    ('cost.driver.create',       'Lançar custo mensal do motorista'),
    ('cost.driver.correct',      'Corrigir custo mensal (ledger)')
ON CONFLICT (code) DO NOTHING;

-- tenant_admin: full driver + monthly cost permissions
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'tenant_admin'
  AND p.code IN ('driver.update', 'cost.driver.read', 'cost.driver.create', 'cost.driver.correct')
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- route_manager: edit drivers + read driver monthly costs (modulo-motoristas.md §3 — sem lançar custo)
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'route_manager'
  AND p.code IN ('driver.update', 'cost.driver.read')
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- operations: read drivers + launch monthly costs (modulo-motoristas.md §3)
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'operations'
  AND p.code IN ('cost.driver.read', 'cost.driver.create')
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- finance: read drivers + full monthly cost CRUD (modulo-motoristas.md §3)
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'finance'
  AND p.code IN ('cost.driver.read', 'cost.driver.create', 'cost.driver.correct')
ON CONFLICT (role_id, permission_id) DO NOTHING;

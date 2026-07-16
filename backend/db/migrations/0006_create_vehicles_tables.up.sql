-- Module 05: vehicles, immutable status history, fixed costs + RBAC extensions

CREATE TABLE vehicles (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID NOT NULL REFERENCES tenants(id),
    license_plate       VARCHAR(10) NOT NULL,
    internal_code       VARCHAR(30),
    brand               VARCHAR(50),
    model               VARCHAR(100),
    manufacture_year    INTEGER
                        CHECK (manufacture_year IS NULL OR (manufacture_year BETWEEN 1990 AND 2100)),
    passenger_capacity  INTEGER NOT NULL
                        CHECK (passenger_capacity BETWEEN 1 AND 200),
    status              VARCHAR(20) NOT NULL DEFAULT 'active'
                        CHECK (status IN ('active', 'maintenance', 'inactive')),
    notes               TEXT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT uq_vehicles_tenant_plate UNIQUE (tenant_id, license_plate)
);

CREATE INDEX idx_vehicles_tenant        ON vehicles (tenant_id);
CREATE INDEX idx_vehicles_tenant_status ON vehicles (tenant_id, status);

CREATE TABLE vehicle_status_changes (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id),
    vehicle_id      UUID NOT NULL REFERENCES vehicles(id) ON DELETE CASCADE,
    from_status     VARCHAR(20)
                    CHECK (from_status IS NULL OR from_status IN ('active', 'maintenance', 'inactive')),
    to_status       VARCHAR(20) NOT NULL
                    CHECK (to_status IN ('active', 'maintenance', 'inactive')),
    changed_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    changed_by      UUID REFERENCES users(id),
    reason          TEXT,
    notes           TEXT,

    CONSTRAINT ck_vehicle_status_transition
        CHECK (from_status IS NULL OR from_status IS DISTINCT FROM to_status)
);

CREATE INDEX idx_vehicle_status_changes_vehicle_time
    ON vehicle_status_changes (tenant_id, vehicle_id, changed_at DESC);
CREATE INDEX idx_vehicle_status_changes_tenant_time
    ON vehicle_status_changes (tenant_id, changed_at DESC);

CREATE TABLE vehicle_fixed_costs (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id),
    vehicle_id      UUID NOT NULL REFERENCES vehicles(id) ON DELETE CASCADE,
    category        VARCHAR(30) NOT NULL
                    CHECK (category IN (
                        'insurance', 'ipva', 'leasing', 'depreciation', 'other'
                    )),
    description     VARCHAR(200),
    amount          DECIMAL(12,2) NOT NULL
                    CHECK (amount > 0),
    periodicity     VARCHAR(10) NOT NULL
                    CHECK (periodicity IN ('monthly', 'yearly')),
    effective_from  DATE NOT NULL,
    effective_until DATE,
    created_by      UUID NOT NULL REFERENCES users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT ck_vehicle_fixed_costs_dates CHECK (
        effective_until IS NULL OR effective_until >= effective_from
    )
);

CREATE INDEX idx_vehicle_fixed_costs_vehicle ON vehicle_fixed_costs (tenant_id, vehicle_id);
CREATE INDEX idx_vehicle_fixed_costs_active ON vehicle_fixed_costs (tenant_id, vehicle_id)
    WHERE effective_until IS NULL;

-- RN-05.12 — append-only: bloquear UPDATE/DELETE em `vehicle_status_changes` pelo fluxo normal (PostgreSQL).
CREATE OR REPLACE FUNCTION forbid_vehicle_status_changes_mutation()
RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'vehicle_status_changes is append-only (RN-05.12)';
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER tr_vehicle_status_changes_append_only
    BEFORE UPDATE OR DELETE ON vehicle_status_changes
    FOR EACH ROW EXECUTE FUNCTION forbid_vehicle_status_changes_mutation();

-- New atomic permissions (module 05 + fixed cost lifecycle)
INSERT INTO permissions (code, description) VALUES
    ('vehicle.manage',           'Alterar status operacional do veículo'),
    ('cost.fixed.read',          'Ver custos fixos por veículo'),
    ('cost.fixed.update',        'Editar custos fixos'),
    ('cost.fixed.manage',        'Encerrar custos fixos')
ON CONFLICT (code) DO NOTHING;

-- tenant_admin: add new vehicle/cost permissions
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'tenant_admin'
  AND p.code IN ('vehicle.manage', 'cost.fixed.read', 'cost.fixed.update', 'cost.fixed.manage')
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- operations: fleet write + fixed costs full
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'operations'
  AND p.code IN (
    'vehicle.create', 'vehicle.update', 'vehicle.deactivate', 'vehicle.manage',
    'cost.fixed.create', 'cost.fixed.read', 'cost.fixed.update', 'cost.fixed.manage'
  )
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- finance: create/read/update/terminate fixed costs (vehicle.read already)
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'finance'
  AND p.code IN ('cost.fixed.create', 'cost.fixed.read', 'cost.fixed.update', 'cost.fixed.manage')
ON CONFLICT (role_id, permission_id) DO NOTHING;

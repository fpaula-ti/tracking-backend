CREATE TABLE occurrences (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      UUID NOT NULL REFERENCES tenants(id),
    code           VARCHAR(32) NOT NULL,
    title          VARCHAR(200) NOT NULL,
    description    TEXT NOT NULL,
    severity       VARCHAR(20) NOT NULL CHECK (severity IN ('low', 'medium', 'high', 'critical')),
    category       VARCHAR(40) NOT NULL,
    status         VARCHAR(20) NOT NULL CHECK (status IN ('open', 'in_progress', 'resolved', 'closed')),
    vehicle_id     UUID REFERENCES vehicles(id),
    driver_id      UUID REFERENCES drivers(id),
    reported_at    TIMESTAMPTZ NOT NULL,
    final_report   TEXT,
    closed_at      TIMESTAMPTZ,
    created_by     UUID NOT NULL REFERENCES users(id),
    updated_by     UUID NOT NULL REFERENCES users(id),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_occurrences_tenant_code UNIQUE (tenant_id, code)
);

CREATE INDEX idx_occurrences_tenant_status_reported
    ON occurrences (tenant_id, status, reported_at DESC);

CREATE INDEX idx_occurrences_tenant_vehicle
    ON occurrences (tenant_id, vehicle_id);

CREATE INDEX idx_occurrences_tenant_driver
    ON occurrences (tenant_id, driver_id);

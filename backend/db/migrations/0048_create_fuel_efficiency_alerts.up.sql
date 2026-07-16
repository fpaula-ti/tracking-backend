CREATE TABLE fuel_efficiency_alerts (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID NOT NULL REFERENCES tenants(id),
    vehicle_id          UUID NOT NULL REFERENCES vehicles(id),
    cost_event_id       UUID NOT NULL REFERENCES operational_cost_events(id),
    km_per_liter        DOUBLE PRECISION NOT NULL,
    baseline_km_per_liter DOUBLE PRECISION NOT NULL,
    deviation_pct       DOUBLE PRECISION NOT NULL,
    severity            VARCHAR(20) NOT NULL CHECK (severity IN ('warning', 'critical')),
    status              VARCHAR(20) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'reviewed', 'corrected')),
    reviewed_by         UUID REFERENCES users(id),
    reviewed_at         TIMESTAMPTZ,
    review_note         TEXT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_fuel_efficiency_alerts_tenant_status
    ON fuel_efficiency_alerts (tenant_id, status, created_at DESC);

CREATE INDEX idx_fuel_efficiency_alerts_cost_event
    ON fuel_efficiency_alerts (cost_event_id);

CREATE UNIQUE INDEX uq_fuel_efficiency_alerts_cost_event
    ON fuel_efficiency_alerts (cost_event_id);

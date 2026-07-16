-- Module 13 — financial consolidation snapshots and per-route / per-vehicle results.

CREATE TABLE consolidation_snapshots (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID NOT NULL REFERENCES tenants(id),
    period_start        DATE NOT NULL,
    period_end          DATE NOT NULL,
    engine_version      VARCHAR(20) NOT NULL,
    inputs_hash         VARCHAR(64) NOT NULL,
    status              VARCHAR(20) NOT NULL DEFAULT 'pending'
                        CHECK (status IN ('pending', 'running', 'completed', 'failed')),
    created_by          UUID NOT NULL REFERENCES users(id),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at        TIMESTAMPTZ,
    error_summary       TEXT,
    superseded_by_id    UUID REFERENCES consolidation_snapshots(id),

    CONSTRAINT ck_consolidation_snapshots_period CHECK (period_end >= period_start)
);

CREATE INDEX idx_consolidation_snapshots_tenant_period
    ON consolidation_snapshots (tenant_id, period_start DESC, period_end DESC);

CREATE INDEX idx_consolidation_snapshots_tenant_status
    ON consolidation_snapshots (tenant_id, status, created_at DESC);

CREATE TABLE consolidation_route_results (
    id                          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id                   UUID NOT NULL REFERENCES tenants(id),
    snapshot_id                 UUID NOT NULL REFERENCES consolidation_snapshots(id) ON DELETE CASCADE,
    route_id                    UUID NOT NULL REFERENCES routes(id),
    useful_km                   DECIMAL(12, 3),
    useful_km_estimated         BOOLEAN NOT NULL DEFAULT false,
    fuel_cost_allocated         DECIMAL(15, 2) NOT NULL DEFAULT 0,
    maintenance_cost_allocated  DECIMAL(15, 2) NOT NULL DEFAULT 0,
    driver_cost_allocated       DECIMAL(15, 2) NOT NULL DEFAULT 0,
    fixed_cost_allocated        DECIMAL(15, 2) NOT NULL DEFAULT 0,
    total_cost                  DECIMAL(15, 2) NOT NULL,
    revenue                     DECIMAL(15, 2),
    margin                      DECIMAL(15, 2),
    passengers_for_cost         INTEGER,
    low_reliability_flag        BOOLEAN NOT NULL DEFAULT false,
    metrics_extra               JSONB NOT NULL DEFAULT '{}'::jsonb,

    CONSTRAINT uq_consolidation_route_results_snapshot_route UNIQUE (snapshot_id, route_id)
);

CREATE INDEX idx_consolidation_route_results_tenant_snapshot
    ON consolidation_route_results (tenant_id, snapshot_id);

CREATE TABLE consolidation_vehicle_results (
    id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id               UUID NOT NULL REFERENCES tenants(id),
    snapshot_id             UUID NOT NULL REFERENCES consolidation_snapshots(id) ON DELETE CASCADE,
    vehicle_id              UUID NOT NULL REFERENCES vehicles(id),
    dead_km                 DECIMAL(12, 3),
    idle_fixed_cost_note    DECIMAL(15, 2),
    metrics_extra           JSONB NOT NULL DEFAULT '{}'::jsonb,

    CONSTRAINT uq_consolidation_vehicle_results_snapshot_vehicle UNIQUE (snapshot_id, vehicle_id)
);

CREATE INDEX idx_consolidation_vehicle_results_tenant_snapshot
    ON consolidation_vehicle_results (tenant_id, snapshot_id);

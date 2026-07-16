-- Module 14 — route simulations (lifecycle + results + input snapshots)

CREATE TABLE route_simulations (
    id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id               UUID NOT NULL REFERENCES tenants(id),
    client_id               UUID NOT NULL REFERENCES clients(id),
    name                    VARCHAR(200) NOT NULL,
    description             TEXT,
    simulation_type         VARCHAR(30) NOT NULL
                            CHECK (simulation_type IN (
                                'reorganization', 'merge', 'split',
                                'vehicle_change', 'fuel_price_scenario'
                            )),
    input_route_ids         UUID[] NOT NULL,
    parameters              JSONB NOT NULL DEFAULT '{}'::jsonb,
    status                  VARCHAR(40) NOT NULL DEFAULT 'generated'
                            CHECK (status IN (
                                'generated', 'proposed', 'pending_factory_approval',
                                'approved', 'scheduled', 'implemented',
                                'rejected', 'discarded'
                            )),
    algorithm_version       VARCHAR(30) NOT NULL,
    created_by              UUID NOT NULL REFERENCES users(id),
    created_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    scheduled_implement_on  DATE,
    implemented_at          TIMESTAMPTZ,
    implemented_by          UUID REFERENCES users(id),
    notifications_sent_at   TIMESTAMPTZ,
    rejection_reason        TEXT,
    discard_reason          TEXT,
    factory_approval_notes  TEXT,

    CONSTRAINT ck_route_simulations_input_routes_non_empty
        CHECK (cardinality(input_route_ids) >= 1)
);

CREATE INDEX idx_route_simulations_tenant_client
    ON route_simulations (tenant_id, client_id, created_at DESC);

CREATE INDEX idx_route_simulations_tenant_status
    ON route_simulations (tenant_id, status, scheduled_implement_on);

CREATE TABLE route_simulation_results (
    id                              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id                       UUID NOT NULL REFERENCES tenants(id),
    simulation_id                   UUID NOT NULL REFERENCES route_simulations(id) ON DELETE CASCADE,
    km_before                       DECIMAL(12, 3),
    km_after                        DECIMAL(12, 3),
    estimated_cost_before           DECIMAL(15, 2),
    estimated_cost_after            DECIMAL(15, 2),
    estimated_savings               DECIMAL(15, 2),
    confidence_interval_pct         DECIMAL(5, 2),
    proposed_routes                 JSONB NOT NULL,
    map_comparative_data            JSONB,
    disclaimers                     JSONB NOT NULL DEFAULT '[]'::jsonb,
    proposal_pdf_internal_s3_key    VARCHAR(500),
    proposal_pdf_factory_s3_key     VARCHAR(500),
    created_at                      TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT uq_route_simulation_results_simulation UNIQUE (simulation_id)
);

CREATE INDEX idx_route_simulation_results_tenant
    ON route_simulation_results (tenant_id);

CREATE TABLE route_simulation_input_snapshots (
    id                          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id                   UUID NOT NULL REFERENCES tenants(id),
    simulation_id               UUID NOT NULL REFERENCES route_simulations(id) ON DELETE CASCADE,
    entity_type                 VARCHAR(40) NOT NULL
                                CHECK (entity_type IN (
                                    'route', 'passenger', 'vehicle', 'pickup_point'
                                )),
    entity_id                   UUID NOT NULL,
    captured_entity_updated_at  TIMESTAMPTZ NOT NULL,
    created_at                  TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT uq_route_simulation_input_snapshots_key
        UNIQUE (simulation_id, entity_type, entity_id)
);

CREATE INDEX idx_route_simulation_input_snapshots_simulation
    ON route_simulation_input_snapshots (simulation_id);

-- Module 12 — operational cost ledger (immutable events)

CREATE TABLE operational_cost_events (
    id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id               UUID NOT NULL REFERENCES tenants(id),
    vehicle_id              UUID NOT NULL REFERENCES vehicles(id),
    event_type              VARCHAR(30) NOT NULL
                            CHECK (event_type IN (
                                'fuel_supply',
                                'maintenance',
                                'fixed_charge',
                                'reversal',
                                'adjustment'
                            )),
    occurred_at             TIMESTAMPTZ NOT NULL,
    amount                  DECIMAL(15, 2) NOT NULL,
    currency                VARCHAR(3) NOT NULL DEFAULT 'BRL',
    source                  VARCHAR(20) NOT NULL
                            CHECK (source IN ('web', 'app_driver', 'import')),
    created_by              UUID NOT NULL REFERENCES users(id),
    created_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    refers_to_event_id      UUID REFERENCES operational_cost_events(id),
    reason                  TEXT,
    payload                 JSONB NOT NULL DEFAULT '{}'::jsonb,
    client_event_id         UUID NOT NULL,

    CONSTRAINT ck_operational_cost_events_reversal_reason
        CHECK (
            event_type NOT IN ('reversal', 'adjustment')
            OR (refers_to_event_id IS NOT NULL AND reason IS NOT NULL AND length(trim(reason)) > 0)
        ),
    CONSTRAINT ck_operational_cost_events_fuel_supply
        CHECK (
            event_type <> 'fuel_supply'
            OR (
                amount > 0
                AND (payload ? 'liters')
                AND (payload ? 'odometer_km')
            )
        )
);

CREATE UNIQUE INDEX uq_operational_cost_events_tenant_client_event
    ON operational_cost_events (tenant_id, client_event_id);

CREATE INDEX idx_operational_cost_events_tenant_vehicle_time
    ON operational_cost_events (tenant_id, vehicle_id, occurred_at DESC);

CREATE INDEX idx_operational_cost_events_tenant_created
    ON operational_cost_events (tenant_id, created_at DESC);

CREATE INDEX idx_operational_cost_events_refers
    ON operational_cost_events (tenant_id, refers_to_event_id)
    WHERE refers_to_event_id IS NOT NULL;

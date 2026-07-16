-- Module 15 — operational recommendation insights and type+route snoozes.

CREATE TABLE recommendation_insights (
    id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id               UUID NOT NULL REFERENCES tenants(id),
    insight_type            VARCHAR(40) NOT NULL
                            CHECK (insight_type IN (
                                'low_occupancy', 'high_cost_per_km',
                                'geo_overlap', 'oversized_vehicle'
                            )),
    severity                VARCHAR(20) NOT NULL
                            CHECK (severity IN ('info', 'warning', 'critical')),
    title                   VARCHAR(200) NOT NULL,
    summary                 TEXT NOT NULL,
    context                 JSONB NOT NULL DEFAULT '{}'::jsonb,
    related_route_ids       UUID[],
    estimated_impact_score  DECIMAL(10, 4),
    valid_from              TIMESTAMPTZ NOT NULL,
    valid_until             TIMESTAMPTZ NOT NULL,
    dismissed_at            TIMESTAMPTZ,
    dismissed_by            UUID REFERENCES users(id),
    snooze_until            TIMESTAMPTZ,
    snoozed_by              UUID REFERENCES users(id),
    batch_job_id            VARCHAR(64),
    created_at              TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT ck_recommendation_insights_valid_window
        CHECK (valid_until >= valid_from)
);

CREATE INDEX idx_recommendation_insights_tenant_active
    ON recommendation_insights (tenant_id, valid_until DESC)
    WHERE dismissed_at IS NULL;

CREATE INDEX idx_recommendation_insights_tenant_type
    ON recommendation_insights (tenant_id, insight_type, created_at DESC);

CREATE INDEX idx_recommendation_insights_dedupe
    ON recommendation_insights (tenant_id, insight_type, related_route_ids, valid_from);

CREATE TABLE recommendation_snoozes (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id),
    insight_type    VARCHAR(40) NOT NULL,
    route_id        UUID NOT NULL,
    snooze_until    TIMESTAMPTZ NOT NULL,
    created_by      UUID NOT NULL REFERENCES users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT uq_recommendation_snoozes_key
        UNIQUE (tenant_id, insight_type, route_id)
);

CREATE INDEX idx_recommendation_snoozes_tenant_until
    ON recommendation_snoozes (tenant_id, snooze_until DESC);

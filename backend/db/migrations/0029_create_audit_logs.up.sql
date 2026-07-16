-- Module 20 — append-only audit trail (audit_logs).

CREATE TABLE audit_logs (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ts                TIMESTAMPTZ NOT NULL DEFAULT now(),
    tenant_id         UUID REFERENCES tenants(id),
    actor_user_id     UUID NOT NULL REFERENCES users(id),
    actor_role        VARCHAR(50) NOT NULL,
    action            VARCHAR(40) NOT NULL,
    entity_type       VARCHAR(60) NOT NULL,
    entity_id         UUID,
    diff_json         JSONB NOT NULL DEFAULT '{}'::jsonb,
    correlation_id    VARCHAR(64),
    ip_ua             VARCHAR(512),
    trace_id          VARCHAR(64),

    CONSTRAINT chk_audit_logs_tenant_platform
        CHECK (tenant_id IS NOT NULL OR actor_role LIKE 'platform%')
);

CREATE INDEX idx_audit_logs_tenant_ts ON audit_logs (tenant_id, ts DESC);
CREATE INDEX idx_audit_logs_entity ON audit_logs (entity_type, entity_id, ts DESC);
CREATE INDEX idx_audit_logs_actor_ts ON audit_logs (actor_user_id, ts DESC);

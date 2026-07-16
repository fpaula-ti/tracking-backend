CREATE TABLE occurrence_evidences (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     UUID NOT NULL REFERENCES tenants(id),
    occurrence_id UUID NOT NULL REFERENCES occurrences(id) ON DELETE CASCADE,
    kind          VARCHAR(20) NOT NULL CHECK (kind IN ('image', 'video', 'audio', 'document', 'link', 'other')),
    title         VARCHAR(200) NOT NULL,
    description   TEXT,
    s3_key        TEXT,
    url           TEXT,
    uploaded_by   UUID NOT NULL REFERENCES users(id),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_occurrence_evidences_tenant_occurrence
    ON occurrence_evidences (tenant_id, occurrence_id, created_at DESC);

CREATE TABLE occurrence_status_changes (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     UUID NOT NULL REFERENCES tenants(id),
    occurrence_id UUID NOT NULL REFERENCES occurrences(id) ON DELETE CASCADE,
    from_status   VARCHAR(20),
    to_status     VARCHAR(20) NOT NULL CHECK (to_status IN ('open', 'in_progress', 'resolved', 'closed')),
    reason        TEXT,
    changed_by    UUID NOT NULL REFERENCES users(id),
    changed_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT ck_occurrence_status_changes_from CHECK (from_status IS NULL OR from_status IN ('open', 'in_progress', 'resolved', 'closed'))
);

CREATE INDEX idx_occurrence_status_changes_tenant_occurrence
    ON occurrence_status_changes (tenant_id, occurrence_id, changed_at DESC);

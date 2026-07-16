CREATE INDEX idx_operational_cost_events_occurrence_payload
    ON operational_cost_events (tenant_id, ((payload->>'occurrence_id')))
    WHERE payload ? 'occurrence_id';

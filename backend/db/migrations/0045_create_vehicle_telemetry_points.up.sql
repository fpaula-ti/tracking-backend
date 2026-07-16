-- Module 11: append-only GPS trail (replaces DynamoDB hot + S3 cold).
CREATE TABLE vehicle_telemetry_points (
    id                 UUID             NOT NULL DEFAULT gen_random_uuid(),
    tenant_id          UUID             NOT NULL,
    vehicle_id         UUID             NOT NULL,
    journey_id         UUID             NOT NULL,
    route_execution_id UUID,
    recorded_at        TIMESTAMPTZ      NOT NULL,
    received_at        TIMESTAMPTZ      NOT NULL,
    lat                DOUBLE PRECISION NOT NULL,
    lng                DOUBLE PRECISION NOT NULL,
    accuracy_m         DOUBLE PRECISION,
    speed_kmh          DOUBLE PRECISION,
    heading            DOUBLE PRECISION,
    PRIMARY KEY (recorded_at, vehicle_id, id)
) PARTITION BY RANGE (recorded_at);

CREATE INDEX idx_vehicle_telemetry_tenant_vehicle_rec
    ON vehicle_telemetry_points (tenant_id, vehicle_id, recorded_at DESC);

CREATE INDEX idx_vehicle_telemetry_tenant_rec
    ON vehicle_telemetry_points (tenant_id, recorded_at DESC);

-- Initial partitions: current month and next month.
DO $$
DECLARE
    start_curr date := date_trunc('month', now())::date;
    start_next date := (date_trunc('month', now()) + interval '1 month')::date;
    start_after date := (date_trunc('month', now()) + interval '2 months')::date;
    part_curr text := 'vehicle_telemetry_points_' || to_char(start_curr, 'YYYY_MM');
    part_next text := 'vehicle_telemetry_points_' || to_char(start_next, 'YYYY_MM');
BEGIN
    EXECUTE format(
        'CREATE TABLE IF NOT EXISTS %I PARTITION OF vehicle_telemetry_points FOR VALUES FROM (%L) TO (%L)',
        part_curr, start_curr, start_next
    );
    EXECUTE format(
        'CREATE TABLE IF NOT EXISTS %I PARTITION OF vehicle_telemetry_points FOR VALUES FROM (%L) TO (%L)',
        part_next, start_next, start_after
    );
END $$;

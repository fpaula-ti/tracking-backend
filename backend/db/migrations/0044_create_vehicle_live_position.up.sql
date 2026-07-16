-- Module 11: current GPS state per vehicle (replaces Redis telemetry:last).
CREATE TABLE vehicle_live_position (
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
    updated_at         TIMESTAMPTZ      NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, vehicle_id)
);

CREATE INDEX idx_vehicle_live_position_tenant
    ON vehicle_live_position (tenant_id);

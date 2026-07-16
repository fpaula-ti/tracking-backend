-- Module 11: frozen GPS metrics (useful km per execution, dead km per journey/vehicle).

CREATE TABLE route_execution_gps_metrics (
    route_execution_id   UUID PRIMARY KEY REFERENCES route_executions(id) ON DELETE RESTRICT,
    tenant_id            UUID NOT NULL REFERENCES tenants(id),
    useful_km            DECIMAL(12, 3),
    useful_km_estimated  BOOLEAN NOT NULL DEFAULT false,
    point_count          INTEGER,
    quality              VARCHAR(20) NOT NULL DEFAULT 'unavailable'
                         CHECK (quality IN ('good', 'sparse', 'unavailable')),
    algorithm_version    VARCHAR(20) NOT NULL,
    computed_at          TIMESTAMPTZ,
    finalized_at         TIMESTAMPTZ,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_route_exec_gps_metrics_tenant_computed
    ON route_execution_gps_metrics (tenant_id, computed_at DESC);

CREATE TABLE journey_vehicle_gps_metrics (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID NOT NULL REFERENCES tenants(id),
    journey_id          UUID NOT NULL REFERENCES driver_journeys(id) ON DELETE RESTRICT,
    vehicle_id          UUID NOT NULL REFERENCES vehicles(id),
    useful_km           DECIMAL(12, 3) NOT NULL DEFAULT 0,
    dead_km             DECIMAL(12, 3) NOT NULL DEFAULT 0,
    point_count         INTEGER,
    quality             VARCHAR(20) NOT NULL DEFAULT 'unavailable'
                        CHECK (quality IN ('good', 'sparse', 'unavailable')),
    algorithm_version   VARCHAR(20) NOT NULL,
    computed_at         TIMESTAMPTZ,
    finalized_at        TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_journey_vehicle_gps_metrics UNIQUE (tenant_id, journey_id, vehicle_id)
);

CREATE INDEX idx_journey_vehicle_gps_metrics_journey
    ON journey_vehicle_gps_metrics (tenant_id, journey_id);

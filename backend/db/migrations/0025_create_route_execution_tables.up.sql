-- Module 09 — driver journeys, route executions, execution_events
-- Prerequisites: tenants, drivers, vehicles, routes, pickup_points, passengers

CREATE TABLE driver_journeys (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID NOT NULL REFERENCES tenants(id),
    driver_id           UUID NOT NULL REFERENCES drivers(id),
    operational_date    DATE NOT NULL,
    status              VARCHAR(20) NOT NULL DEFAULT 'active'
                        CHECK (status IN ('active', 'closed')),
    started_at          TIMESTAMPTZ NOT NULL,
    start_lat           DECIMAL(10,7),
    start_lng           DECIMAL(10,7),
    ended_at            TIMESTAMPTZ,
    end_lat             DECIMAL(10,7),
    end_lng             DECIMAL(10,7),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT uq_driver_journeys_tenant_driver_date
        UNIQUE (tenant_id, driver_id, operational_date)
);

CREATE INDEX idx_driver_journeys_tenant_driver ON driver_journeys (tenant_id, driver_id);
CREATE INDEX idx_driver_journeys_tenant_date   ON driver_journeys (tenant_id, operational_date);
CREATE INDEX idx_driver_journeys_tenant_driver_status_date
    ON driver_journeys (tenant_id, driver_id, operational_date)
    WHERE status = 'active';

CREATE TABLE route_executions (
    id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id               UUID NOT NULL REFERENCES tenants(id),
    journey_id              UUID NOT NULL REFERENCES driver_journeys(id),
    route_id                UUID NOT NULL REFERENCES routes(id),
    operational_date        DATE NOT NULL,
    direction               VARCHAR(20) NOT NULL
                            CHECK (direction IN ('outbound', 'inbound')),
    effective_vehicle_id    UUID NOT NULL REFERENCES vehicles(id),
    effective_driver_id     UUID NOT NULL REFERENCES drivers(id),
    status                  VARCHAR(40) NOT NULL DEFAULT 'planned'
                            CHECK (status IN (
                                'planned',
                                'in_progress',
                                'completed',
                                'interrupted_contingency',
                                'awaiting_driver',
                                'cancelled'
                            )),
    started_at              TIMESTAMPTZ,
    ended_at                TIMESTAMPTZ,
    route_published_version INTEGER
                            CHECK (route_published_version IS NULL OR route_published_version >= 0),
    contingencia_ref        UUID REFERENCES route_executions(id),
    created_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_route_executions_journey ON route_executions (tenant_id, journey_id);
CREATE INDEX idx_route_executions_route ON route_executions (tenant_id, route_id);
CREATE INDEX idx_route_executions_tenant_date ON route_executions (tenant_id, operational_date);
CREATE INDEX idx_route_executions_status ON route_executions (tenant_id, status);
CREATE INDEX idx_route_executions_contingency ON route_executions (tenant_id, contingencia_ref);

CREATE TABLE execution_events (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id             UUID NOT NULL REFERENCES tenants(id),
    journey_id            UUID REFERENCES driver_journeys(id),
    route_execution_id    UUID REFERENCES route_executions(id),
    event_type            VARCHAR(40) NOT NULL
                          CHECK (event_type IN (
                              'journey_start',
                              'journey_end',
                              'route_start',
                              'route_end',
                              'passenger_boarded',
                              'passenger_absent',
                              'stop_completed',
                              'note',
                              'vehicle_breakdown'
                          )),
    passenger_id          UUID REFERENCES passengers(id),
    pickup_point_id       UUID REFERENCES pickup_points(id),
    payload               JSONB,
    client_event_id       UUID NOT NULL,
    device_occurred_at    TIMESTAMPTZ NOT NULL,
    received_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_execution_events_client_event UNIQUE (tenant_id, client_event_id)
);

CREATE UNIQUE INDEX uq_execution_events_boarding_once
    ON execution_events (tenant_id, route_execution_id, passenger_id)
    WHERE event_type IN ('passenger_boarded', 'passenger_absent')
      AND route_execution_id IS NOT NULL
      AND passenger_id IS NOT NULL;

CREATE INDEX idx_execution_events_route_execution ON execution_events (tenant_id, route_execution_id, device_occurred_at);
CREATE INDEX idx_execution_events_journey ON execution_events (tenant_id, journey_id, device_occurred_at);
CREATE INDEX idx_execution_events_lookup_client ON execution_events (tenant_id, client_event_id);

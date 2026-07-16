-- Migration: 0001 — Create tenants and tenant_configs
-- Module 01: Tenant management (isolation root for all business data)

CREATE TABLE tenants (
    id            UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    name          VARCHAR(200) NOT NULL,
    legal_name    VARCHAR(300) NOT NULL,
    document      VARCHAR(14)  NOT NULL,          -- CNPJ digits only, no formatting
    email         VARCHAR(255) NOT NULL,
    phone         VARCHAR(20),
    status        VARCHAR(20)  NOT NULL DEFAULT 'active'
                  CHECK (status IN ('active', 'suspended')),
    timezone      VARCHAR(50)  NOT NULL DEFAULT 'America/Sao_Paulo',  -- IANA tz
    address_city  VARCHAR(100),
    address_state VARCHAR(2),
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ  NOT NULL DEFAULT now(),

    CONSTRAINT uq_tenants_document UNIQUE (document)
);

CREATE INDEX idx_tenants_status ON tenants (status);

-- 1:1 operational config — created atomically with its tenant (RN-01.6)
CREATE TABLE tenant_configs (
    id                         UUID    PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id                  UUID    NOT NULL REFERENCES tenants(id),
    max_route_duration_min     INTEGER NOT NULL DEFAULT 120
                               CHECK (max_route_duration_min BETWEEN 30 AND 480),
    default_arrival_buffer_min INTEGER NOT NULL DEFAULT 30
                               CHECK (default_arrival_buffer_min BETWEEN 0 AND 120),
    min_stop_distance_m        INTEGER NOT NULL DEFAULT 100
                               CHECK (min_stop_distance_m BETWEEN 0 AND 5000),
    gps_interval_route_s       INTEGER NOT NULL DEFAULT 10
                               CHECK (gps_interval_route_s BETWEEN 5 AND 60),
    gps_interval_idle_s        INTEGER NOT NULL DEFAULT 30
                               CHECK (gps_interval_idle_s BETWEEN 10 AND 120),
    updated_at                 TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT uq_tenant_configs_tenant UNIQUE (tenant_id)
);

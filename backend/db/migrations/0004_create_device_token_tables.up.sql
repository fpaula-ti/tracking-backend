-- driver_device_tokens: multiple FCM tokens per driver (multiple devices)
CREATE TABLE driver_device_tokens (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    tenant_id   UUID        NOT NULL REFERENCES tenants(id),
    fcm_token   TEXT        NOT NULL,
    platform    VARCHAR(20) NOT NULL CHECK (platform IN ('android', 'ios')),
    app_version VARCHAR(32),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT uq_driver_device_user_token UNIQUE (user_id, fcm_token)
);

CREATE INDEX idx_driver_device_tokens_user   ON driver_device_tokens (user_id);
CREATE INDEX idx_driver_device_tokens_tenant ON driver_device_tokens (tenant_id);

-- passenger_device_tokens: one active FCM token per passenger (single device)
CREATE TABLE passenger_device_tokens (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    tenant_id   UUID        NOT NULL REFERENCES tenants(id),
    fcm_token   TEXT        NOT NULL,
    platform    VARCHAR(20) NOT NULL CHECK (platform IN ('android', 'ios')),
    app_version VARCHAR(32),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT uq_passenger_device_user UNIQUE (user_id)
);

CREATE INDEX idx_passenger_device_tokens_tenant ON passenger_device_tokens (tenant_id);

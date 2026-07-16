-- driver_credentials: login via tenant_code + personal_code + password (bcrypt)
CREATE TABLE driver_credentials (
    id              UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID         NOT NULL REFERENCES users(id),
    tenant_id       UUID         NOT NULL REFERENCES tenants(id),
    tenant_code     VARCHAR(20)  NOT NULL,
    personal_code   VARCHAR(10)  NOT NULL,
    password_hash   VARCHAR(255) NOT NULL,
    temp_password   BOOLEAN      NOT NULL DEFAULT true,
    failed_attempts INTEGER      NOT NULL DEFAULT 0,
    locked_until    TIMESTAMPTZ,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),

    CONSTRAINT uq_driver_credentials_user         UNIQUE (user_id),
    CONSTRAINT uq_driver_tenant_personal          UNIQUE (tenant_code, personal_code)
);

CREATE INDEX idx_driver_cred_lookup ON driver_credentials (tenant_code, personal_code);

-- passenger_activations: one-time activation code (bcrypt, nulled after use)
CREATE TABLE passenger_activations (
    id                   UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id              UUID         NOT NULL REFERENCES users(id),
    tenant_id            UUID         NOT NULL REFERENCES tenants(id),
    activation_code_hash VARCHAR(255),
    activated_at         TIMESTAMPTZ,
    created_at           TIMESTAMPTZ  NOT NULL DEFAULT now(),

    CONSTRAINT uq_passenger_activations_user UNIQUE (user_id)
);

-- refresh_tokens: stored as SHA-256 hash; raw token returned to client once
CREATE TABLE refresh_tokens (
    id         UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    UUID         NOT NULL REFERENCES users(id),
    token_hash VARCHAR(255) NOT NULL,
    role       VARCHAR(50)  NOT NULL,
    expires_at TIMESTAMPTZ  NOT NULL,
    created_at TIMESTAMPTZ  NOT NULL DEFAULT now(),
    revoked_at TIMESTAMPTZ,

    CONSTRAINT uq_refresh_token_hash UNIQUE (token_hash)
);

CREATE INDEX idx_refresh_tokens_user    ON refresh_tokens (user_id);
CREATE INDEX idx_refresh_tokens_expires ON refresh_tokens (expires_at)
    WHERE revoked_at IS NULL;

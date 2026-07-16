-- office_user_credentials: login via email + password for office users
-- (tenant_admin, route_manager, finance, operations, viewer, platform_*)
--
-- Coexists with AWS Cognito via middleware JWT dual (RN-02.6). When Cognito
-- is not configured for a deployment, office users authenticate directly
-- against the backend through this table. When Cognito is enabled, this
-- table still provides the fallback path required by multi-issuer design.
CREATE TABLE office_user_credentials (
    id              UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID         NOT NULL REFERENCES users(id),
    password_hash   VARCHAR(255) NOT NULL,
    temp_password   BOOLEAN      NOT NULL DEFAULT true,
    failed_attempts INTEGER      NOT NULL DEFAULT 0,
    locked_until    TIMESTAMPTZ,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),

    CONSTRAINT uq_office_user_credentials_user UNIQUE (user_id)
);

CREATE INDEX idx_office_user_credentials_user ON office_user_credentials (user_id);

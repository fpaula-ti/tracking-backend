CREATE INDEX IF NOT EXISTS idx_drivers_tenant_cnh_expiry
    ON drivers (tenant_id, cnh_expiry)
    WHERE cnh_expiry IS NOT NULL;

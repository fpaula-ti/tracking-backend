ALTER TABLE pickup_points ADD COLUMN IF NOT EXISTS status VARCHAR(20) NOT NULL DEFAULT 'active'
    CHECK (status IN ('active', 'inactive'));

CREATE INDEX IF NOT EXISTS idx_pickup_points_route_status
    ON pickup_points (tenant_id, route_id, status);

ALTER TABLE passengers DROP CONSTRAINT IF EXISTS ck_passengers_route_pickup_null;

DROP INDEX IF EXISTS idx_passengers_route;
DROP INDEX IF EXISTS idx_passengers_route_no_pickup;
DROP INDEX IF EXISTS idx_passengers_no_route;

CREATE INDEX IF NOT EXISTS idx_passengers_bag_created_at
    ON passengers (tenant_id, created_at DESC, id DESC)
    WHERE pickup_point_id IS NULL;

ALTER TABLE passengers DROP COLUMN IF EXISTS route_id;

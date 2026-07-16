-- M07 v2.1: passengers.route_id direct; pickup_points without status; orphan DELETE policy.

ALTER TABLE passengers ADD COLUMN IF NOT EXISTS route_id UUID NULL REFERENCES routes(id);

UPDATE passengers p
SET route_id = pp.route_id
FROM pickup_points pp
WHERE p.pickup_point_id = pp.id
  AND p.route_id IS NULL;

ALTER TABLE passengers
    ADD CONSTRAINT ck_passengers_route_pickup_null
    CHECK (route_id IS NOT NULL OR pickup_point_id IS NULL);

CREATE INDEX IF NOT EXISTS idx_passengers_route
    ON passengers (tenant_id, route_id)
    WHERE route_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_passengers_route_no_pickup
    ON passengers (tenant_id, route_id)
    WHERE route_id IS NOT NULL AND pickup_point_id IS NULL;

CREATE INDEX IF NOT EXISTS idx_passengers_no_route
    ON passengers (tenant_id, created_at DESC)
    WHERE route_id IS NULL;

DROP INDEX IF EXISTS idx_passengers_bag_created_at;

-- Remove pickup_points with no active passengers referencing them (RN-07.21).
DELETE FROM pickup_points pp
WHERE NOT EXISTS (
    SELECT 1 FROM passengers p
    WHERE p.pickup_point_id = pp.id
      AND p.tenant_id = pp.tenant_id
      AND p.status = 'active'
);

DROP INDEX IF EXISTS idx_pickup_points_route_status;
ALTER TABLE pickup_points DROP COLUMN IF EXISTS status;

-- Recompact sequence_order per route after orphan cleanup.
DO $$
DECLARE
    r RECORD;
    n INT;
BEGIN
    FOR r IN SELECT DISTINCT tenant_id, route_id FROM pickup_points LOOP
        n := 0;
        UPDATE pickup_points pp
        SET sequence_order = sub.new_seq, updated_at = now()
        FROM (
            SELECT id, ROW_NUMBER() OVER (ORDER BY sequence_order ASC, id ASC) AS new_seq
            FROM pickup_points
            WHERE tenant_id = r.tenant_id AND route_id = r.route_id
        ) sub
        WHERE pp.id = sub.id AND pp.tenant_id = r.tenant_id;
    END LOOP;
END $$;

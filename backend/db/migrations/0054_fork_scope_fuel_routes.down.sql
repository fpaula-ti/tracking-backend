-- Best-effort rollback: re-create dropped structures is not supported in down migration.
-- Re-apply migrations 0026-0028, 0043, vehicle/driver cost tables from history if needed.

ALTER TABLE operational_cost_events
    ALTER COLUMN amount SET NOT NULL;

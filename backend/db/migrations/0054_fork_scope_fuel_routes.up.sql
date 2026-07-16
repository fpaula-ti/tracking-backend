-- Fork scope: remove financial consolidation, revenue contracts, and monetized cost surfaces.
-- Fuel supply (liters + odometer) remains in operational_cost_events.

DROP TABLE IF EXISTS consolidation_vehicle_results CASCADE;
DROP TABLE IF EXISTS consolidation_route_results CASCADE;
DROP TABLE IF EXISTS consolidation_snapshots CASCADE;

DROP TABLE IF EXISTS revenue_contract_route_coverage CASCADE;
DROP TABLE IF EXISTS revenue_contract_versions CASCADE;
DROP TABLE IF EXISTS revenue_contract_code_counters CASCADE;
DROP TABLE IF EXISTS revenue_contracts CASCADE;

DROP TABLE IF EXISTS vehicle_fixed_costs CASCADE;
DROP TABLE IF EXISTS driver_monthly_costs CASCADE;

-- Allow fuel-only events without monetary amount.
ALTER TABLE operational_cost_events
    DROP CONSTRAINT IF EXISTS ck_operational_cost_events_fuel_supply;

ALTER TABLE operational_cost_events
    ALTER COLUMN amount DROP NOT NULL;

ALTER TABLE operational_cost_events
    ADD CONSTRAINT ck_operational_cost_events_fuel_supply
        CHECK (
            event_type <> 'fuel_supply'
            OR (
                (payload ? 'liters')
                AND (payload ? 'odometer_km')
            )
        );

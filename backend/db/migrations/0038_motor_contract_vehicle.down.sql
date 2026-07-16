ALTER TABLE vehicles DROP COLUMN IF EXISTS vehicle_category;
ALTER TABLE revenue_contracts DROP COLUMN IF EXISTS allowed_vehicle_categories;
ALTER TABLE revenue_contracts DROP COLUMN IF EXISTS contracted_route_count;

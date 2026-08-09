-- Deterministic local-only workload: 3 factories, 1,980 collaborators and 72 buses.
-- Each factory starts with 24 deliberately random operational routes. The study
-- does not consume those routes; it creates an independent spatial proposal.
-- It is intentionally isolated in tracking_route_optimization_e2e.
DO $$
<<seed>>
DECLARE
  tenant_id uuid;
  manager_id uuid;
  carrier_id uuid;
  driver_user_id uuid;
  driver_id uuid;
  passenger_user_id uuid;
  vehicle_id uuid;
  route_id uuid;
  factory integer;
  carrier integer;
  bus integer;
  passenger integer;
  cluster integer;
  member integer;
  lat numeric(10,7);
  lng numeric(10,7);
BEGIN
  FOR factory IN 1..3 LOOP
    INSERT INTO tenants (name, legal_name, document, email, phone, slug, destination_address, destination_lat, destination_lng, ibge_municipio_id)
    VALUES ('E2E Factory ' || factory, 'E2E Factory ' || factory || ' LTDA', lpad(factory::text, 14, '0'), 'factory-' || factory || '@e2e.local', '9299000000' || factory, 'e2e-factory-' || factory, 'Distrito Industrial, Manaus - AM', -3.1190, -60.0210, 1302603)
    RETURNING id INTO tenant_id;
    INSERT INTO users (tenant_id, name, email) VALUES (tenant_id, 'E2E Manager ' || factory, 'manager-' || factory || '@e2e.local') RETURNING id INTO manager_id;
    INSERT INTO tenant_optimization_profiles (tenant_id, max_walking_meters, stop_service_seconds, max_route_seconds, updated_by)
    VALUES (tenant_id, 400, 60, 21600, manager_id);

    FOR carrier IN 1..6 LOOP
      INSERT INTO carriers (tenant_id, name, legal_name, document, contact_name, phone, email, base_address, base_lat, base_lng, contracted_vehicles, seats_per_vehicle, contract_routes_count, contract_closed_value)
      VALUES (tenant_id, 'E2E Carrier ' || factory || '-' || carrier, 'E2E Carrier LTDA', lpad((factory * 100 + carrier)::text, 14, '0'), 'Contato E2E', '9298111' || lpad(carrier::text, 4, '0'), 'carrier-' || factory || '-' || carrier || '@e2e.local', 'Base Industrial Manaus', -3.1050 - carrier * 0.001, -60.0350 - carrier * 0.001, 3, 45, 3, 0)
      RETURNING id INTO carrier_id;
      FOR bus IN 1..4 LOOP
        INSERT INTO users (tenant_id, name, email) VALUES (tenant_id, 'E2E Driver ' || factory || '-' || carrier || '-' || bus, 'driver-' || factory || '-' || carrier || '-' || bus || '@e2e.local') RETURNING id INTO driver_user_id;
        INSERT INTO drivers (tenant_id, user_id, name, document, email, phone, status) VALUES (tenant_id, driver_user_id, 'E2E Driver', lpad((factory * 10000 + carrier * 100 + bus)::text, 20, '0'), 'driver-' || factory || '-' || carrier || '-' || bus || '@e2e.local', '9298222' || lpad(bus::text, 4, '0'), 'active') RETURNING id INTO driver_id;
        INSERT INTO vehicles (tenant_id, carrier_id, license_plate, internal_code, brand, model, passenger_capacity, status, vehicle_category) VALUES (tenant_id, carrier_id, 'E' || factory || carrier || lpad(bus::text, 5, '0'), 'E2E-' || factory || '-' || carrier || '-' || bus, 'E2E', 'Ônibus', 45, 'active', 'onibus') RETURNING id INTO vehicle_id;
      END LOOP;
    END LOOP;

    -- Baseline intentionally ignores spatial proximity: each passenger will be
    -- assigned to one of these routes from a deterministic hash of their id.
    FOR bus IN 1..24 LOOP
      SELECT v.id, v.carrier_id INTO vehicle_id, carrier_id
        FROM vehicles v WHERE v.tenant_id = seed.tenant_id ORDER BY v.internal_code LIMIT 1 OFFSET bus - 1;
      SELECT d.id INTO driver_id FROM drivers d WHERE d.tenant_id = seed.tenant_id ORDER BY d.created_at, d.id LIMIT 1 OFFSET bus - 1;
      INSERT INTO routes (tenant_id, carrier_id, vehicle_id, driver_id, internal_code, code, name, arrival_deadline, status, operational_status, approval_status)
      VALUES (tenant_id, carrier_id, vehicle_id, driver_id, 'BASE-' || factory || '-' || lpad(bus::text, 2, '0'), 'BASE-' || factory || '-' || lpad(bus::text, 2, '0'), 'Baseline aleatório ' || factory || '-' || bus, '08:00', 'published', 'active', 'approved');
    END LOOP;

    FOR passenger IN 1..660 LOOP
      cluster := (passenger - 1) % 20;
      member := (passenger - 1) / 20;
      lat := -3.1700 + (cluster / 5) * 0.009 + (member % 5) * 0.00008;
      lng := -60.0900 + (cluster % 5) * 0.010 + (member / 5) * 0.00008;
      INSERT INTO users (tenant_id, name, email) VALUES (tenant_id, 'E2E Passenger ' || factory || '-' || passenger, 'passenger-' || factory || '-' || passenger || '@e2e.local') RETURNING id INTO passenger_user_id;
      INSERT INTO passengers (tenant_id, user_id, name, document, residential_street, residential_number, residential_city, residential_state, residential_lat, residential_lng, geocode_quality, status)
      VALUES (tenant_id, passenger_user_id, 'E2E Passenger ' || passenger, lpad((factory * 100000 + passenger)::text, 20, '0'), 'Rua E2E', passenger::text, 'Manaus', 'AM', lat, lng, 'ok', 'active');
    END LOOP;

    UPDATE passengers p SET route_id = r.id
      FROM (
        SELECT id, row_number() OVER (ORDER BY internal_code) AS position
        FROM routes rte WHERE rte.tenant_id = seed.tenant_id AND rte.code LIKE 'BASE-%'
      ) r
      WHERE p.tenant_id = seed.tenant_id
        AND r.position = 1 + mod(abs(hashtextextended(p.id::text, factory)), 24);
  END LOOP;
END $$;

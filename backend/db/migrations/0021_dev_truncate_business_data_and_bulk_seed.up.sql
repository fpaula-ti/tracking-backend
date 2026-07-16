-- DEV / QA: esvazia dados de negócio (mantém roles, permissions, ibge_municipios, schema_migrations)
-- e insere volume fake: 5 tenants × (2 clientes, 5 passageiros por cliente como “colaboradores”,
-- 10 veículos por cliente, 2 rotas + pickups + 2 motoristas).
--
-- Isto NÃO apaga o DDL das migrações anteriores — apenas TRUNCATE das tabelas de negócio.
-- NÃO usar em produção com dados reais. No squash para produção, exclua esta migração.
--
-- Reaplicar o seed (já na v0022): `go run ./cmd/migrate force 20` e `go run ./cmd/migrate up`
-- (reexecuta 0021 e 0022). Depois corra `scripts/dev-seed.sql` se precisar de dev@/platform@.

-- ---------------------------------------------------------------------------
-- 1) Truncar dados de negócio (preserva RBAC estático e municípios IBGE)
-- ---------------------------------------------------------------------------
TRUNCATE TABLE
    passenger_device_tokens,
    driver_device_tokens,
    refresh_tokens,
    passenger_activations,
    driver_credentials,
    office_user_credentials,
    revenue_contract_route_coverage,
    revenue_contract_versions,
    revenue_contracts,
    revenue_contract_code_counters,
    passengers,
    pickup_points,
    routes,
    route_internal_code_counters,
    driver_monthly_costs,
    drivers,
    vehicle_fixed_costs,
    vehicle_status_changes,
    vehicles,
    clients,
    user_roles,
    users,
    tenant_configs,
    tenants
RESTART IDENTITY CASCADE;

-- ---------------------------------------------------------------------------
-- 2) Volume fake (PL/pgSQL)
-- ---------------------------------------------------------------------------
DO $$
DECLARE
    n               int;
    tid             uuid;
    adm             uuid;
    cid_a           uuid;
    cid_b           uuid;
    slug_a          text;
    slug_b          text;
    doc_a           text;
    doc_b           text;
    r1              uuid;
    r2              uuid;
    v1              uuid;
    v11             uuid;
    du1             uuid;
    du2             uuid;
    did1            uuid;
    did2            uuid;
    pp1             uuid;
    pp2             uuid;
    rc1             uuid;
    rc2             uuid;
    v_role_tadm     uuid;
    v_role_pass     uuid;
    v_role_drv      uuid;
    v               int;
    pa              int;
    pb              int;
    pu              uuid;
    ppax            uuid;
    bcrypt_hash     text := '$2a$12$KsMWRYcgUfte0wy.WHTjaO0UAXI/i7eitGsYNfyPtDYnBsoqsg302';
BEGIN
    SELECT id INTO v_role_tadm FROM roles WHERE name = 'tenant_admin' LIMIT 1;
    SELECT id INTO v_role_pass FROM roles WHERE name = 'passenger' LIMIT 1;
    SELECT id INTO v_role_drv FROM roles WHERE name = 'driver' LIMIT 1;

    FOR n IN 1..5
        LOOP
            tid := ('e1b00001-0000-4000-a000-' || lpad(n::text, 12, '0'))::uuid;
            adm := ('e1b00001-0000-4000-b000-' || lpad(n::text, 12, '0'))::uuid;
            cid_a := ('e1b00001-0000-4000-c000-' || lpad((n * 10 + 1)::text, 12, '0'))::uuid;
            cid_b := ('e1b00001-0000-4000-c000-' || lpad((n * 10 + 2)::text, 12, '0'))::uuid;

            slug_a := 'fab-t' || lpad(n::text, 2, '0') || '-a';
            slug_b := 'fab-t' || lpad(n::text, 2, '0') || '-b';
            -- CNPJs com dígitos verificadores válidos (mesmo algoritmo RN-01.2 / edição web).
            doc_a := (ARRAY[
                '12000000001142', '12000000002114', '12000000003196',
                '12000000004168', '12000000005130'
            ])[n];
            doc_b := (ARRAY[
                '12000000001223', '12000000002203', '12000000003277',
                '12000000004249', '12000000005210'
            ])[n];

            INSERT INTO tenants (id, name, legal_name, document, email, phone, status, timezone, ibge_municipio_id)
            VALUES (tid,
                    'Fake Tenant ' || n,
                    'Fake Tenant ' || n || ' LTDA',
                    (ARRAY[
                        '11000000000108', '11000000000299', '11000000000370',
                        '11000000000450', '11000000000531'
                    ])[n],
                    'fake-tenant-' || n || '@local.invalid',
                    '551199999000' || n::text,
                    'active',
                    'America/Sao_Paulo',
                    3550308);

            INSERT INTO tenant_configs (
                tenant_id, max_route_duration_min, default_arrival_buffer_min,
                min_stop_distance_m, gps_interval_route_s, gps_interval_idle_s
            )
            VALUES (tid, 120, 30, 100, 10, 30);

            INSERT INTO users (id, tenant_id, name, email, status)
            VALUES (adm, tid, 'Admin Fake T' || n, 'bulk-admin-t' || n || '@fake.tracking.invalid', 'active');

            INSERT INTO office_user_credentials (user_id, password_hash, temp_password)
            VALUES (adm, bcrypt_hash, false);

            INSERT INTO user_roles (user_id, role_id, tenant_id)
            VALUES (adm, v_role_tadm, tid);

            INSERT INTO clients (id, tenant_id, name, legal_name, document, phone, slug,
                                 address_street, address_number, address_city, address_state, address_zip,
                                 lat, lng, status)
            VALUES (cid_a, tid,
                    'Fábrica A T' || n, 'Fábrica A T' || n || ' LTDA', doc_a, '551197234000' || n::text, slug_a,
                    'Rua Industrial', '100', 'São Paulo', 'SP', '01310100',
                    -23.5505200, -46.6333080, 'active'),
                   (cid_b, tid,
                    'Fábrica B T' || n, 'Fábrica B T' || n || ' LTDA', doc_b, '551197234100' || n::text, slug_b,
                    'Av. Logística', '200', 'São Paulo', 'SP', '01310200',
                    -23.5510000, -46.6340000, 'active');

            -- IDs precisam ser UUID hex válido; gerar aleatório é suficiente (não há dependência externa do valor).
            rc1 := gen_random_uuid();
            rc2 := gen_random_uuid();

            INSERT INTO revenue_contracts (id, tenant_id, client_id, code, modality, currency, effective_from, created_by)
            VALUES (rc1, tid, cid_a, 'C-' || slug_a || '-0001', 'fixed_route', 'BRL', CURRENT_DATE, adm),
                   (rc2, tid, cid_b, 'C-' || slug_b || '-0001', 'fixed_route', 'BRL', CURRENT_DATE, adm);

            FOR v IN 1..20
                LOOP
                    INSERT INTO vehicles (id, tenant_id, license_plate, passenger_capacity, status, notes)
                    VALUES (
                        ('e1b00001-0000-4000-d000-' || lpad((n * 100 + v)::text, 12, '0'))::uuid,
                        tid,
                        'T' || n::text || 'V' || lpad(v::text, 3, '0'),
                        44,
                        'active',
                        CASE WHEN v <= 10 THEN 'Pool cliente A (T' || n || ')' ELSE 'Pool cliente B (T' || n || ')' END
                    );
                END LOOP;

            v1 := ('e1b00001-0000-4000-d000-' || lpad((n * 100 + 1)::text, 12, '0'))::uuid;
            v11 := ('e1b00001-0000-4000-d000-' || lpad((n * 100 + 11)::text, 12, '0'))::uuid;

            du1 := ('e1b00001-0000-4000-e000-' || lpad((n * 100 + 1)::text, 12, '0'))::uuid;
            du2 := ('e1b00001-0000-4000-e000-' || lpad((n * 100 + 2)::text, 12, '0'))::uuid;
            did1 := ('e1b00001-0000-4000-e100-' || lpad((n * 100 + 1)::text, 12, '0'))::uuid;
            did2 := ('e1b00001-0000-4000-e100-' || lpad((n * 100 + 2)::text, 12, '0'))::uuid;

            INSERT INTO users (id, tenant_id, name, email, status)
            VALUES (du1, tid, 'Motorista 1 T' || n, 'drv1-t' || n || '@fake.tracking.invalid', 'active'),
                   (du2, tid, 'Motorista 2 T' || n, 'drv2-t' || n || '@fake.tracking.invalid', 'active');

            INSERT INTO user_roles (user_id, role_id, tenant_id) VALUES (du1, v_role_drv, tid), (du2, v_role_drv, tid);

            INSERT INTO drivers (id, tenant_id, user_id, name, document, status)
            VALUES (did1, tid, du1, 'Motorista 1 T' || n, 'DRV1T' || n::text || 'DOC', 'active'),
                   (did2, tid, du2, 'Motorista 2 T' || n, 'DRV2T' || n::text || 'DOC', 'active');

            r1 := ('e1b00001-0000-4000-f100-' || lpad((n * 10 + 1)::text, 12, '0'))::uuid;
            r2 := ('e1b00001-0000-4000-f100-' || lpad((n * 10 + 2)::text, 12, '0'))::uuid;

            INSERT INTO route_internal_code_counters (tenant_id, client_id, next_seq)
            VALUES (tid, cid_a, 2),
                   (tid, cid_b, 2);

            INSERT INTO routes (id, tenant_id, client_id, vehicle_id, driver_id,
                                internal_code, code, name, arrival_deadline, status, operational_status)
            VALUES (r1, tid, cid_a, v1, did1,
                    'R-' || slug_a || '-0001', 'Rota A T' || n, 'Rota operacional A', '07:30:00', 'draft', 'inactive'),
                   (r2, tid, cid_b, v11, did2,
                    'R-' || slug_b || '-0001', 'Rota B T' || n, 'Rota operacional B', '07:45:00', 'draft', 'inactive');

            pp1 := ('e1b00001-0000-4000-f200-' || lpad((n * 10 + 1)::text, 12, '0'))::uuid;
            pp2 := ('e1b00001-0000-4000-f200-' || lpad((n * 10 + 2)::text, 12, '0'))::uuid;

            INSERT INTO pickup_points (id, tenant_id, route_id, sequence_order, reference_name, lat, lng)
            VALUES (pp1, tid, r1, 1, 'Ponto coleta principal A', -23.5505200, -46.6333080),
                   (pp2, tid, r2, 1, 'Ponto coleta principal B', -23.5510000, -46.6340000);

            FOR pa IN 1..5
                LOOP
                    pu := ('e1b00001-0000-4000-f300-' || lpad((n * 1000 + pa)::text, 12, '0'))::uuid;
                    ppax := ('e1b00001-0000-4000-f400-' || lpad((n * 1000 + pa)::text, 12, '0'))::uuid;

                    INSERT INTO users (id, tenant_id, name, email, status)
                    VALUES (pu, tid,
                            'Passageiro A' || pa || ' T' || n,
                            'pass-a' || pa || '-t' || n || '@fake.tracking.invalid',
                            'active');

                    INSERT INTO user_roles (user_id, role_id, tenant_id) VALUES (pu, v_role_pass, tid);

                    INSERT INTO passengers (id, tenant_id, user_id, client_id, pickup_point_id, name, document,
                                            residential_street, residential_number, residential_city, residential_state,
                                            residential_zip, geocode_quality, status)
                    VALUES (ppax, tid, pu, cid_a, pp1,
                            'Passageiro colaborador A' || pa,
                            lpad((30000000000000 + n * 100 + pa)::text, 14, '0'),
                            'Rua Residencial A', '10', 'São Paulo', 'SP', '01310000', 'none', 'active');

                    INSERT INTO passenger_activations (user_id, tenant_id)
                    VALUES (pu, tid);
                END LOOP;

            FOR pb IN 1..5
                LOOP
                    pu := ('e1b00001-0000-4000-f500-' || lpad((n * 1000 + 50 + pb)::text, 12, '0'))::uuid;
                    ppax := ('e1b00001-0000-4000-f600-' || lpad((n * 1000 + 50 + pb)::text, 12, '0'))::uuid;

                    INSERT INTO users (id, tenant_id, name, email, status)
                    VALUES (pu, tid,
                            'Passageiro B' || pb || ' T' || n,
                            'pass-b' || pb || '-t' || n || '@fake.tracking.invalid',
                            'active');

                    INSERT INTO user_roles (user_id, role_id, tenant_id) VALUES (pu, v_role_pass, tid);

                    INSERT INTO passengers (id, tenant_id, user_id, client_id, pickup_point_id, name, document,
                                            residential_street, residential_number, residential_city, residential_state,
                                            residential_zip, geocode_quality, status)
                    VALUES (ppax, tid, pu, cid_b, pp2,
                            'Passageiro colaborador B' || pb,
                            lpad((40000000000000 + n * 100 + pb)::text, 14, '0'),
                            'Rua Residencial B', '20', 'São Paulo', 'SP', '01320000', 'none', 'active');

                    INSERT INTO passenger_activations (user_id, tenant_id)
                    VALUES (pu, tid);
                END LOOP;

        END LOOP;
END
$$;

-- When migration 0039 is already applied (dev re-seed), align passengers.route_id with pickup_points.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = 'public' AND table_name = 'passengers' AND column_name = 'route_id'
    ) THEN
        UPDATE passengers p
        SET route_id = pp.route_id
        FROM pickup_points pp
        WHERE p.pickup_point_id = pp.id
          AND p.route_id IS DISTINCT FROM pp.route_id;
    END IF;
END
$$;

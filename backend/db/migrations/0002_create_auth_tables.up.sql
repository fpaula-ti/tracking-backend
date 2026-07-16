-- users: unified table for all user types (office, driver, passenger)
CREATE TABLE users (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     UUID REFERENCES tenants(id),
    name          VARCHAR(255) NOT NULL,
    email         VARCHAR(255),
    phone         VARCHAR(20),
    cognito_sub   VARCHAR(255),
    status        VARCHAR(20) NOT NULL DEFAULT 'active'
                  CHECK (status IN ('active', 'inactive')),
    last_login_at TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT uq_users_cognito_sub UNIQUE (cognito_sub)
);

CREATE INDEX idx_users_tenant ON users (tenant_id);
CREATE INDEX idx_users_email  ON users (email) WHERE email IS NOT NULL;

-- roles: seeded once at migration time; future: admin-configurable per tenant
CREATE TABLE roles (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        VARCHAR(50)  NOT NULL,
    scope       VARCHAR(20)  NOT NULL CHECK (scope IN ('tenant', 'platform')),
    description VARCHAR(200),

    CONSTRAINT uq_roles_name UNIQUE (name)
);

INSERT INTO roles (name, scope, description) VALUES
    ('platform_admin',      'platform', 'Administrador da plataforma'),
    ('platform_operations', 'platform', 'Suporte operacional'),
    ('platform_finance',    'platform', 'Faturamento da plataforma'),
    ('platform_analyst',    'platform', 'Analista cross-tenant'),
    ('tenant_admin',        'tenant',   'Administrador do tenant'),
    ('route_manager',       'tenant',   'Gerente de rotas'),
    ('finance',             'tenant',   'Financeiro'),
    ('operations',          'tenant',   'Operador/frentista'),
    ('viewer',              'tenant',   'Somente leitura'),
    ('driver',              'tenant',   'Motorista'),
    ('passenger',           'tenant',   'Passageiro')
ON CONFLICT (name) DO NOTHING;

CREATE TABLE user_roles (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    UUID NOT NULL REFERENCES users(id),
    role_id    UUID NOT NULL REFERENCES roles(id),
    tenant_id  UUID REFERENCES tenants(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT uq_user_role_tenant UNIQUE (user_id, role_id, tenant_id)
);

CREATE INDEX idx_user_roles_user   ON user_roles (user_id);
CREATE INDEX idx_user_roles_tenant ON user_roles (tenant_id);

-- permissions: atomic permission codes used by RBAC middleware
CREATE TABLE permissions (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code        VARCHAR(100) NOT NULL,
    description VARCHAR(200),

    CONSTRAINT uq_permissions_code UNIQUE (code)
);

INSERT INTO permissions (code, description) VALUES
    ('tenant.read',              'Ver dados do tenant'),
    ('tenant.update',            'Editar tenant'),
    ('user.create',              'Criar usuários'),
    ('user.read',                'Ver usuários'),
    ('user.update',              'Editar usuários'),
    ('user.deactivate',          'Desativar usuários'),
    ('driver.create',            'Criar motoristas'),
    ('driver.read',              'Ver motoristas'),
    ('driver.deactivate',        'Desativar motoristas'),
    ('driver.manage',            'Gerir credenciais do motorista'),
    ('passenger.create',         'Criar passageiros'),
    ('passenger.read',           'Ver passageiros'),
    ('passenger.deactivate',     'Desativar passageiros'),
    ('vehicle.create',           'Criar veículos'),
    ('vehicle.read',             'Ver veículos'),
    ('vehicle.update',           'Editar veículos'),
    ('vehicle.deactivate',       'Desativar veículos'),
    ('route.create',             'Criar rotas'),
    ('route.read',               'Ver rotas'),
    ('route.update',             'Editar rotas'),
    ('route.deactivate',         'Desativar rotas'),
    ('cost.fuel.create',         'Lançar abastecimento'),
    ('cost.maintenance.create',  'Lançar manutenção'),
    ('cost.fixed.create',        'Lançar custos fixos'),
    ('cost.read',                'Ver custos operacionais'),
    ('cost.reversal.create',     'Criar estorno'),
    ('revenue.read',             'Ver receita/margem'),
    ('revenue.manage',           'Gerir ContratoReceita'),
    ('consolidation.execute',    'Executar consolidação'),
    ('simulation.request',       'Solicitar simulação'),
    ('recommendation.read',      'Ver recomendações/insights'),
    ('monitoring.read',          'Ver monitoramento'),
    ('dashboard.read',           'Ver dashboard'),
    ('dashboard.financial',      'Ver dashboard com margem'),
    ('import.execute',           'Executar importação'),
    ('audit.read',               'Ver auditoria'),
    ('journey.manage',           'Gerenciar jornada (driver)'),
    ('tracking.read',            'Ver posição/ETA (passenger)')
ON CONFLICT (code) DO NOTHING;

-- role_permissions: MVP mapping — only passenger gets tracking.read
-- Full matrix follows: see docs/modulos/02-gestao-usuarios-acesso/modulo-usuarios-acesso.md §6
CREATE TABLE role_permissions (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    role_id       UUID NOT NULL REFERENCES roles(id),
    permission_id UUID NOT NULL REFERENCES permissions(id),

    CONSTRAINT uq_role_permission UNIQUE (role_id, permission_id)
);

-- tenant_admin: full write access within tenant
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'tenant_admin'
  AND p.code IN (
    'tenant.read', 'tenant.update',
    'user.create', 'user.read', 'user.update', 'user.deactivate',
    'driver.create', 'driver.read', 'driver.deactivate', 'driver.manage',
    'passenger.create', 'passenger.read', 'passenger.deactivate',
    'vehicle.create', 'vehicle.read', 'vehicle.update', 'vehicle.deactivate',
    'route.create', 'route.read', 'route.update', 'route.deactivate',
    'cost.fuel.create', 'cost.maintenance.create', 'cost.fixed.create',
    'cost.read', 'cost.reversal.create',
    'revenue.read', 'revenue.manage',
    'consolidation.execute', 'simulation.request', 'recommendation.read',
    'monitoring.read', 'dashboard.read', 'dashboard.financial',
    'import.execute', 'audit.read'
  )
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- route_manager: routes, passengers, drivers, monitoring, simulations; cost read-only
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'route_manager'
  AND p.code IN (
    'tenant.read',
    'user.read',
    'driver.create', 'driver.read', 'driver.deactivate', 'driver.manage',
    'passenger.create', 'passenger.read', 'passenger.deactivate',
    'vehicle.read',
    'route.create', 'route.read', 'route.update', 'route.deactivate',
    'cost.read',
    'simulation.request', 'recommendation.read',
    'monitoring.read', 'dashboard.read',
    'import.execute'
  )
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- finance: consolidation, revenue, dashboard with margin
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'finance'
  AND p.code IN (
    'tenant.read',
    'user.read',
    'driver.read', 'passenger.read', 'vehicle.read', 'route.read',
    'cost.read', 'cost.reversal.create',
    'revenue.read', 'revenue.manage',
    'consolidation.execute', 'simulation.request', 'recommendation.read',
    'dashboard.read', 'dashboard.financial'
  )
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- operations: fuel, maintenance, fixed costs, reversal
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'operations'
  AND p.code IN (
    'tenant.read',
    'driver.read', 'passenger.read', 'vehicle.read', 'route.read',
    'cost.fuel.create', 'cost.maintenance.create', 'cost.fixed.create',
    'cost.read', 'cost.reversal.create'
  )
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- viewer: read-only operational + dashboard (no margin)
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'viewer'
  AND p.code IN (
    'tenant.read',
    'user.read',
    'driver.read', 'passenger.read', 'vehicle.read', 'route.read',
    'cost.read',
    'recommendation.read',
    'dashboard.read'
  )
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- driver: journey, own route/events; fuel via journey vehicle
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'driver'
  AND p.code IN (
    'journey.manage',
    'cost.fuel.create',
    'route.read',
    'vehicle.read'
  )
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- passenger: tracking read-only (own route) — RN-02.5, §6.1
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'passenger' AND p.code = 'tracking.read'
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- platform_admin: cross-tenant admin
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'platform_admin'
  AND p.code IN (
    'tenant.read', 'tenant.update',
    'user.create', 'user.read', 'user.update', 'user.deactivate'
  )
ON CONFLICT (role_id, permission_id) DO NOTHING;

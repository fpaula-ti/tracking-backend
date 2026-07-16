-- Module 03 v3.0: clients + revenue_contracts (cabeçalho imutável, sem valor).
-- Docs: docs/modulos/03-gestao-clientes-fabricas/dados-gestao-clientes-fabricas.md v2.0
-- Skill: .cursor/skills/module-03-client/SKILL.md v3.0
--
-- Breaking changes vs v2 (sem dados em produção — reescrita direta):
--   * revenue_contracts: remove unit_value/global_value (valor migra para revenue_contract_versions);
--   * revenue_contracts: adiciona code (OBRIGATÓRIO, NOT NULL, único por tenant — RN-03.16);
--     a UI/API oferece sugestão determinística "C-<slug_cliente>-<seq>" que o operador pode
--     sobrescrever, mas nunca apagar.
--   * clients: absorve phone e slug (slug usado em Módulo 08 para gerar internal_code).
--   * nova tabela revenue_contract_code_counters: sequência atómica por (tenant_id, client_id)
--     para o sugeridor de code do contrato.
--
-- As tabelas revenue_contract_versions e revenue_contract_route_coverage (dependentes de routes)
-- são criadas em migration posterior (0019), depois de 0008 criar routes.

CREATE TABLE clients (
    id                   UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id            UUID         NOT NULL REFERENCES tenants(id),
    name                 VARCHAR(200) NOT NULL,
    legal_name           VARCHAR(300),
    document             VARCHAR(14),
    phone                VARCHAR(20),
    slug                 VARCHAR(60)  NOT NULL,
    address_street       VARCHAR(300) NOT NULL,
    address_number       VARCHAR(20),
    address_complement   VARCHAR(100),
    address_neighborhood VARCHAR(100),
    address_city         VARCHAR(100) NOT NULL,
    address_state        VARCHAR(2)   NOT NULL,
    address_zip          VARCHAR(8),
    lat                  DECIMAL(10,7) NOT NULL,
    lng                  DECIMAL(10,7) NOT NULL,
    notes                TEXT,
    status               VARCHAR(20)  NOT NULL DEFAULT 'active'
                         CHECK (status IN ('active', 'inactive')),
    created_at           TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at           TIMESTAMPTZ  NOT NULL DEFAULT now(),

    CONSTRAINT uq_clients_tenant_document UNIQUE (tenant_id, document),
    CONSTRAINT uq_clients_tenant_slug     UNIQUE (tenant_id, slug)
);

COMMENT ON COLUMN clients.phone IS 'Telefone BR em dígitos com prefixo 55 (ex.: 5511972346639); alinhado a tenants.phone.';
COMMENT ON COLUMN clients.slug  IS 'Slug do cliente por tenant; utilizado como componente do internal_code das rotas (Módulo 08).';

CREATE INDEX idx_clients_tenant        ON clients (tenant_id);
CREATE INDEX idx_clients_tenant_status ON clients (tenant_id, status);

-- Cabeçalho do contrato (v3.0): sem unit_value/global_value.
-- Imutável em modality/client_id/currency; effective_until e code podem ser atualizados.
-- Valores e mudanças de cobertura ficam em revenue_contract_versions (ver migration 0019).
CREATE TABLE revenue_contracts (
    id              UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID         NOT NULL REFERENCES tenants(id),
    client_id       UUID         NOT NULL REFERENCES clients(id),
    code            VARCHAR(40)  NOT NULL,
    modality        VARCHAR(30)  NOT NULL
                    CHECK (modality IN ('fixed_route', 'per_passenger', 'per_km', 'closed_contract')),
    currency        VARCHAR(3)   NOT NULL DEFAULT 'BRL',
    effective_from  DATE         NOT NULL,
    effective_until DATE,
    created_by      UUID         NOT NULL REFERENCES users(id),
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),

    CONSTRAINT ck_revenue_contract_dates CHECK (
        effective_until IS NULL OR effective_until >= effective_from
    ),
    CONSTRAINT ck_revenue_contract_code_nonblank CHECK (btrim(code) <> ''),
    CONSTRAINT uq_revenue_contracts_tenant_code UNIQUE (tenant_id, code)
);

COMMENT ON COLUMN revenue_contracts.code IS 'Código comercial OBRIGATÓRIO do contrato; único por tenant. A aplicação sugere C-<slug_cliente>-<seq>; operador pode editar mas não apagar (RN-03.16).';
COMMENT ON COLUMN revenue_contracts.modality IS 'Modalidade do contrato. MVP: apenas fixed_route e closed_contract (enum preservado para futuro).';

CREATE INDEX idx_revenue_contracts_client ON revenue_contracts (tenant_id, client_id);
CREATE INDEX idx_revenue_contracts_active ON revenue_contracts (tenant_id, client_id)
    WHERE effective_until IS NULL;

-- Contador por (tenant_id, client_id) para geração atómica do code sugerido
-- ("C-<slug_cliente>-<NNNN>"). Incrementado via SELECT ... FOR UPDATE pela aplicação
-- (RevenueContractCodeSequencer). Linhas são criadas lazy no primeiro contrato do cliente.
CREATE TABLE revenue_contract_code_counters (
    tenant_id   UUID        NOT NULL REFERENCES tenants(id),
    client_id   UUID        NOT NULL REFERENCES clients(id),
    next_seq    INTEGER     NOT NULL DEFAULT 1 CHECK (next_seq >= 1),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, client_id)
);

COMMENT ON TABLE revenue_contract_code_counters IS 'Sequencial atómico para sugestão de revenue_contracts.code (RN-03.16).';

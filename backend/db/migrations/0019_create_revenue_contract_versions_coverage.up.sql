-- Module 03 v3.0: aditivos (versions) + cobertura 1:1 de rota (coverage).
-- Separado de 0005 porque referencia routes.id (criado em 0008).
-- Docs: docs/modulos/03-gestao-clientes-fabricas/dados-gestao-clientes-fabricas.md v2.0 · modulo-clientes-fabricas.md v3.0
-- Skill: .cursor/skills/module-03-client/SKILL.md v3.0

-- Aditivos (append-only). Cada versão carrega o valor vigente a partir do seu effective_from.
-- change_type='initial' é v1; demais são value_change | route_added | route_removed (escopo único por registro).
CREATE TABLE revenue_contract_versions (
    id                UUID          PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID          NOT NULL REFERENCES tenants(id),
    contract_id       UUID          NOT NULL REFERENCES revenue_contracts(id) ON DELETE CASCADE,
    version_number    INTEGER       NOT NULL CHECK (version_number >= 1),
    change_type       VARCHAR(20)   NOT NULL
                      CHECK (change_type IN ('initial', 'value_change', 'route_added', 'route_removed')),
    effective_from    DATE          NOT NULL,
    unit_value        DECIMAL(12,2) CHECK (unit_value IS NULL OR unit_value >= 0),
    global_value      DECIMAL(12,2) CHECK (global_value IS NULL OR global_value >= 0),
    route_id          UUID          REFERENCES routes(id),
    notes             TEXT,
    created_by        UUID          NOT NULL REFERENCES users(id),
    created_at        TIMESTAMPTZ   NOT NULL DEFAULT now(),

    CONSTRAINT uq_rcv_contract_version   UNIQUE (contract_id, version_number),
    CONSTRAINT uq_rcv_contract_effective UNIQUE (contract_id, effective_from),

    -- Cada versão tem exatamente UM valor (unit XOR global); XOR coerente com a modalidade do contrato
    -- é imposto na aplicação (RN-03.8, RN-03.14).
    CONSTRAINT ck_rcv_value_xor CHECK (
        (unit_value IS NULL) <> (global_value IS NULL)
    ),

    -- Se change_type envolve rota, route_id é obrigatório; caso contrário, deve ser nulo.
    CONSTRAINT ck_rcv_route_scope CHECK (
        (change_type IN ('route_added', 'route_removed') AND route_id IS NOT NULL)
        OR
        (change_type IN ('initial', 'value_change') AND route_id IS NULL)
    )
);

COMMENT ON TABLE  revenue_contract_versions IS 'Aditivos (append-only) de revenue_contracts. Cada versão carrega o valor vigente a partir do seu effective_from.';
COMMENT ON COLUMN revenue_contract_versions.change_type IS 'initial = versão 1; demais: value_change | route_added | route_removed (escopo único).';

CREATE INDEX idx_rcv_tenant_contract ON revenue_contract_versions (tenant_id, contract_id, version_number DESC);
CREATE INDEX idx_rcv_effective_from  ON revenue_contract_versions (contract_id, effective_from DESC);

-- Cobertura rota↔contrato por intervalo de datas.
-- Invariante RN-03.12: uma rota só pode estar coberta por UM contrato ativo em qualquer data.
-- Garantido via índice parcial único em (tenant_id, route_id) WHERE valid_until IS NULL.
CREATE TABLE revenue_contract_route_coverage (
    id                 UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          UUID        NOT NULL REFERENCES tenants(id),
    contract_id        UUID        NOT NULL REFERENCES revenue_contracts(id) ON DELETE CASCADE,
    route_id           UUID        NOT NULL REFERENCES routes(id),
    valid_from         DATE        NOT NULL,
    valid_until        DATE,
    opened_by_version  UUID        NOT NULL REFERENCES revenue_contract_versions(id),
    closed_by_version  UUID        REFERENCES revenue_contract_versions(id),
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT ck_rccoverage_dates CHECK (
        valid_until IS NULL OR valid_until >= valid_from
    )
);

COMMENT ON TABLE revenue_contract_route_coverage IS 'Ligação temporal rota↔contrato. Invariante 1:1 ativo garantido por uq_route_coverage_active.';

CREATE INDEX idx_rccoverage_contract ON revenue_contract_route_coverage (tenant_id, contract_id);
CREATE INDEX idx_rccoverage_route    ON revenue_contract_route_coverage (tenant_id, route_id);

-- RN-03.12: máximo UMA cobertura ativa por rota em qualquer instante.
CREATE UNIQUE INDEX uq_route_coverage_active
    ON revenue_contract_route_coverage (tenant_id, route_id)
    WHERE valid_until IS NULL;

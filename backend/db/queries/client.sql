-- Queries do Módulo 03 (v3.0): Clients + Revenue Contracts + Versions + Coverage + Code Counter.
-- Docs: docs/modulos/03-gestao-clientes-fabricas/{modulo-clientes-fabricas.md} + docs/modulos/01-gestao-empresas-tenants/dados-gestao-empresas-tenants.md + contracts/module-03-client.yaml.
-- Skill: .cursor/skills/module-03-client/SKILL.md.
--
-- Contrato: cada query espelhada abaixo deve existir com o mesmo nome e colunas no repositório
-- infrastructure/repository.go (mesmo quando o repositório usa SQL inline, esta é a fonte única).

-- ─── Clients ────────────────────────────────────────────────────────────────

-- name: CreateClient :one
INSERT INTO clients (
    id, tenant_id, name, legal_name, document, slug,
    address_street, address_number, address_complement, address_neighborhood,
    address_city, address_state, address_zip, lat, lng, phone, notes, status
) VALUES (
    @id, @tenant_id, @name, @legal_name, @document, @slug,
    @address_street, @address_number, @address_complement, @address_neighborhood,
    @address_city, @address_state, @address_zip, @lat, @lng, @phone, @notes, @status
)
RETURNING *;

-- name: GetClient :one
SELECT * FROM clients
WHERE tenant_id = @tenant_id AND id = @id;

-- name: GetClientBySlug :one
SELECT * FROM clients
WHERE tenant_id = @tenant_id AND slug = @slug;

-- name: ListClients :many
SELECT * FROM clients
WHERE tenant_id = @tenant_id
  AND (@status::varchar IS NULL OR status = @status)
ORDER BY created_at DESC
LIMIT @limit_val OFFSET @offset_val;

-- name: CountClients :one
SELECT COUNT(*) FROM clients
WHERE tenant_id = @tenant_id
  AND (@status::varchar IS NULL OR status = @status);

-- name: UpdateClient :one
UPDATE clients
SET name = @name,
    legal_name = @legal_name,
    document = @document,
    address_street = @address_street,
    address_number = @address_number,
    address_complement = @address_complement,
    address_neighborhood = @address_neighborhood,
    address_city = @address_city,
    address_state = @address_state,
    address_zip = @address_zip,
    lat = @lat,
    lng = @lng,
    phone = @phone,
    notes = @notes,
    updated_at = now()
WHERE tenant_id = @tenant_id AND id = @id
RETURNING *;

-- name: UpdateClientStatus :one
UPDATE clients
SET status = @status, updated_at = now()
WHERE tenant_id = @tenant_id AND id = @id
RETURNING *;

-- name: HasActiveRoutes :one
-- Retorna true se o cliente tem alguma rota publicada (independe do operational_status).
SELECT EXISTS (
    SELECT 1 FROM routes
    WHERE tenant_id = @tenant_id AND client_id = @client_id AND status = 'published'
) AS has_active_routes;

-- name: CountPublishedRoutesForClient :one
SELECT COUNT(*)::int AS count
FROM routes
WHERE tenant_id = @tenant_id AND client_id = @client_id AND status = 'published';

-- ─── Revenue Contracts (cabeçalho) ─────────────────────────────────────────

-- name: CreateRevenueContract :one
-- Insere o cabeçalho do contrato. Valor e cobertura de rotas vivem em revenue_contract_versions
-- e revenue_contract_route_coverage (inseridos na mesma transação pelo use case).
-- code é obrigatório e único por tenant (RN-03.17).
INSERT INTO revenue_contracts (
    id, tenant_id, client_id, code, modality, currency,
    effective_from, effective_until, created_by
) VALUES (
    @id, @tenant_id, @client_id, @code, @modality, @currency,
    @effective_from, @effective_until, @created_by
)
RETURNING *;

-- name: GetRevenueContractByID :one
SELECT * FROM revenue_contracts
WHERE tenant_id = @tenant_id AND id = @id;

-- name: ListRevenueContracts :many
-- includeHistory=false → apenas ativos (effective_until IS NULL).
SELECT * FROM revenue_contracts
WHERE tenant_id = @tenant_id AND client_id = @client_id
  AND (@include_history::boolean = true OR effective_until IS NULL)
ORDER BY effective_from DESC, created_at DESC;

-- name: ListActiveRevenueContractsByClient :many
-- RN-03.5 (v3.0): cliente pode ter N contratos ativos simultaneamente.
SELECT * FROM revenue_contracts
WHERE tenant_id = @tenant_id AND client_id = @client_id AND effective_until IS NULL
ORDER BY effective_from DESC, created_at DESC;

-- name: CountActiveRevenueContractsByClient :one
SELECT COUNT(*)::int AS count
FROM revenue_contracts
WHERE tenant_id = @tenant_id AND client_id = @client_id AND effective_until IS NULL;

-- name: HasActiveRevenueContract :one
SELECT EXISTS (
    SELECT 1 FROM revenue_contracts
    WHERE tenant_id = @tenant_id AND client_id = @client_id AND effective_until IS NULL
) AS has_active_contract;

-- name: TerminateRevenueContract :exec
-- Encerra o cabeçalho do contrato. O fecho das coverages e a transição de operational_status
-- das rotas afetadas é feita pelo TerminateRevenueContractUseCase na mesma transação.
UPDATE revenue_contracts
SET effective_until = @effective_until, updated_at = now()
WHERE tenant_id = @tenant_id AND id = @id AND effective_until IS NULL;

-- ─── Revenue Contract Versions (aditivos — append-only) ────────────────────

-- name: AppendRevenueContractVersion :one
-- Invariantes de escopo/valor são validados no use case antes de chamar esta query;
-- a DB ainda enforce via ck_rcv_value_xor e ck_rcv_route_scope.
INSERT INTO revenue_contract_versions (
    id, tenant_id, contract_id, version_number, change_type, effective_from,
    unit_value, global_value, route_id, notes, created_by
) VALUES (
    @id, @tenant_id, @contract_id, @version_number, @change_type, @effective_from,
    @unit_value, @global_value, @route_id, @notes, @created_by
)
RETURNING *;

-- name: GetRevenueContractVersionByID :one
SELECT * FROM revenue_contract_versions
WHERE tenant_id = @tenant_id AND id = @id;

-- name: ListRevenueContractVersions :many
SELECT * FROM revenue_contract_versions
WHERE tenant_id = @tenant_id AND contract_id = @contract_id
ORDER BY version_number ASC;

-- name: GetLatestRevenueContractVersion :one
SELECT * FROM revenue_contract_versions
WHERE tenant_id = @tenant_id AND contract_id = @contract_id
ORDER BY version_number DESC
LIMIT 1;

-- name: GetRevenueContractValueActiveOn :one
-- Retorna a versão value-bearing (initial/value_change) vigente em `@as_of`:
-- a versão com maior effective_from ≤ @as_of entre as que carregam valor.
-- Módulo 13 usa esta query para calcular receita por sub-intervalo.
SELECT * FROM revenue_contract_versions
WHERE tenant_id = @tenant_id
  AND contract_id = @contract_id
  AND change_type IN ('initial', 'value_change')
  AND effective_from <= @as_of
ORDER BY effective_from DESC, version_number DESC
LIMIT 1;

-- name: NextRevenueContractVersionNumber :one
-- Retorna GetLatest.version_number + 1 (ou 1 se não houver versão ainda).
SELECT COALESCE(MAX(version_number), 0) + 1 AS next_version_number
FROM revenue_contract_versions
WHERE tenant_id = @tenant_id AND contract_id = @contract_id;

-- ─── Revenue Contract Route Coverage (vínculo 1:1 por data) ────────────────

-- name: OpenRouteCoverage :one
-- Invariante 1:1 enforçada pelo índice parcial uq_route_coverage_active; violação surge
-- como 23505 e é mapeada para ErrRouteAlreadyCovered no repositório.
INSERT INTO revenue_contract_route_coverage (
    id, tenant_id, contract_id, route_id, valid_from, opened_by_version
) VALUES (
    @id, @tenant_id, @contract_id, @route_id, @valid_from, @opened_by_version
)
RETURNING *;

-- name: CloseRouteCoverage :exec
UPDATE revenue_contract_route_coverage
SET valid_until = @valid_until,
    closed_by_version = @closed_by_version
WHERE tenant_id = @tenant_id AND id = @id AND valid_until IS NULL;

-- name: GetActiveCoverageForRoute :one
-- Retorna a coverage ativa (valid_until IS NULL) para uma rota. Pode não existir.
SELECT * FROM revenue_contract_route_coverage
WHERE tenant_id = @tenant_id AND route_id = @route_id AND valid_until IS NULL
LIMIT 1;

-- name: FindActiveCoverageByContractAndRoute :one
SELECT * FROM revenue_contract_route_coverage
WHERE tenant_id = @tenant_id
  AND contract_id = @contract_id
  AND route_id = @route_id
  AND valid_until IS NULL
LIMIT 1;

-- name: ListActiveCoverageByContract :many
SELECT * FROM revenue_contract_route_coverage
WHERE tenant_id = @tenant_id
  AND contract_id = @contract_id
  AND valid_until IS NULL
ORDER BY valid_from ASC, route_id ASC;

-- name: ListCoverageByContract :many
-- includeHistory=true inclui coverages encerradas (valid_until NOT NULL).
SELECT * FROM revenue_contract_route_coverage
WHERE tenant_id = @tenant_id
  AND contract_id = @contract_id
  AND (@include_history::boolean = true OR valid_until IS NULL)
ORDER BY valid_from ASC, route_id ASC, closed_by_version NULLS FIRST;

-- name: ListActiveCoverageByContractOn :many
-- Retorna coverages que estão ativas em `@as_of` (valid_from ≤ @as_of AND (valid_until IS NULL OR valid_until > @as_of)).
-- Módulo 13 usa esta query para dividir global_value em sub-intervalos.
SELECT * FROM revenue_contract_route_coverage
WHERE tenant_id = @tenant_id
  AND contract_id = @contract_id
  AND valid_from <= @as_of
  AND (valid_until IS NULL OR valid_until > @as_of);

-- ─── Revenue Contract Code Sequencer (RN-03.17) ────────────────────────────

-- name: NextRevenueContractCodeSeq :one
-- Incremento atómico do sequencial usado pelo sugeridor "C-<slug>-<NNNN>".
-- Upsert + RETURNING garante criação lazy do contador na primeira execução por cliente.
-- Deve rodar na mesma transação do CreateRevenueContract se o use case aceitar a sugestão,
-- ou isoladamente no endpoint GET .../suggest-code.
INSERT INTO revenue_contract_code_counters (tenant_id, client_id, next_seq)
VALUES (@tenant_id, @client_id, 1)
ON CONFLICT (tenant_id, client_id) DO UPDATE
    SET next_seq = revenue_contract_code_counters.next_seq + 1,
        updated_at = now()
RETURNING next_seq;

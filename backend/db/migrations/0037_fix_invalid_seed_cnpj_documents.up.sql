-- Corrige CNPJs de seed com 14 dígitos mas dígitos verificadores inválidos
-- (bloqueavam PUT /clients na web — formulário valida o CNPJ imutável do cadastro).
-- Pares old → new gerados com o mesmo algoritmo da Receita Federal (base 12 + DV).

-- Dev Tenant — cliente smoke (`scripts/dev-seed.sql`)
UPDATE clients
SET document = '12000000000928', updated_at = now()
WHERE document = '12000000000991';

-- Bulk fake migration 0021 — tenants
UPDATE tenants SET document = '11000000000108', updated_at = now() WHERE document = '11000000000001';
UPDATE tenants SET document = '11000000000299', updated_at = now() WHERE document = '11000000000002';
UPDATE tenants SET document = '11000000000370', updated_at = now() WHERE document = '11000000000003';
UPDATE tenants SET document = '11000000000450', updated_at = now() WHERE document = '11000000000004';
UPDATE tenants SET document = '11000000000531', updated_at = now() WHERE document = '11000000000005';

-- Bulk fake migration 0021 — clientes (fábrica A / B por tenant fake)
UPDATE clients SET document = '12000000001142', updated_at = now() WHERE document = '12000000000011';
UPDATE clients SET document = '12000000001223', updated_at = now() WHERE document = '12000000000012';
UPDATE clients SET document = '12000000002114', updated_at = now() WHERE document = '12000000000021';
UPDATE clients SET document = '12000000002203', updated_at = now() WHERE document = '12000000000022';
UPDATE clients SET document = '12000000003196', updated_at = now() WHERE document = '12000000000031';
UPDATE clients SET document = '12000000003277', updated_at = now() WHERE document = '12000000000032';
UPDATE clients SET document = '12000000004168', updated_at = now() WHERE document = '12000000000041';
UPDATE clients SET document = '12000000004249', updated_at = now() WHERE document = '12000000000042';
UPDATE clients SET document = '12000000005130', updated_at = now() WHERE document = '12000000000051';
UPDATE clients SET document = '12000000005210', updated_at = now() WHERE document = '12000000000052';

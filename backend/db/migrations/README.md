# Migrações SQL (golang-migrate)

Aplicar a partir da raiz do módulo `backend` com `DATABASE_URL` definido:

```bash
go run ./cmd/migrate up
# ou: make migrate-up  (a partir da raiz do monorepo)
```

Versões numeradas **em ordem** (golang-migrate exige números consecutivos nos ficheiros; não salte versões). Cada `*.up.sql` tem par `*.down.sql` na mesma pasta.

## Ordem e dependências relevantes

| Versão | Conteúdo (resumo) |
|--------|-------------------|
| 0001 | `tenants`, `tenant_configs` |
| 0002 | `users`, `roles`, RBAC |
| 0003 | credenciais driver/office, refresh tokens |
| 0004 | device tokens |
| 0005 | `clients`, `revenue_contracts`, contadores de código |
| 0006 | `vehicles`, custos fixos, histórico de status |
| 0007 | motoristas |
| 0008 | `routes` (referenciado por 0019) |
| 0009 | passageiros / pickup points |
| 0010–0011 | seeds de permissões |
| 0012 | `office_user_credentials` |
| 0013 | `ibge_municipios` (tabela vazia) |
| 0014 | seed massivo de municípios IBGE (**ficheiro grande**; primeiro `up` pode demorar) |
| 0015 | FK `tenants.ibge_municipio_id` — exige **0013 + 0014** (código `3550308` no `UPDATE`) |
| 0016 | permissões de cliente |
| 0017 | `clients.phone` idempotente (`IF NOT EXISTS`) para bases antigas |
| 0018 | setor em `users` |
| 0019 | `revenue_contract_versions`, `revenue_contract_route_coverage` — exige **0005** e **0008** |
| 0020 | **Reparo:** `clients.slug` e `routes.operational_status` / `operational_status_changed_at` se faltarem (bases com drift vs Git v3.0) |
| 0021 | **DEV:** `TRUNCATE` de dados de negócio + seed fake (5 tenants × 2 clientes × 5 passageiros/cliente × 20 veículos/tenant + rotas/motoristas). **Não** apaga DDL nem `roles`/`permissions`/`ibge_municipios`. |
| 0022 | Marcador de política: próximas migrações devem ser **só incrementais** (sem truncate global). |

## Duas linhas de trabalho

1. **Ambiente “limpo” com volume fake**  
   Após `migrate up` (inclui 0021), a base tem só RBAC estático + IBGE + dados fake da 0021.  
   Para **repetir** o truncate+seed sem apagar o volume Docker: `.\scripts\dev-reseed-bulk.ps1` (faz `migrate force 20` + `up` + `dev-seed.sql`).  
   **Atenção:** `migrate force` só é seguro se a versão atual da base for **≥ 21** (já tinha corrido 0021 ao menos uma vez) ou estiver alinhada com o histórico esperado; em dúvida use `go run ./cmd/migrate version`.

2. **Desenvolvimento incremental**  
   Novas alterações de schema/dados: criar `0023_*.up.sql`, `0023_*.down.sql`, etc., com `ALTER` / `CREATE IF NOT EXISTS` / `INSERT … ON CONFLICT` — **sem** `TRUNCATE` global (isso fica na 0021).

**Produção:** no squash final, **exclua a 0021** (e opcionalmente a 0022) do conjunto de migrações.

## Evitar “coluna em falta”

- **Sempre** aplicar todas as migrações pendentes no ambiente antes de correr a API com código novo.
- `make dev-login` / `.\scripts\dev-up.ps1` em geral sobem Postgres, correm `migrate up` e seed de dev.
- Se a base foi criada manualmente ou ficou “dirty”, usar `go run ./cmd/migrate version` e corrigir antes de continuar.

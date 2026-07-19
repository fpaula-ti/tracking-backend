# Migrações SQL (golang-migrate) — fork

Schema day-one do produto **rotas + telemetria**. Uma única migration inicial; sem histórico.

## Ficheiros

| Ficheiro | Conteúdo |
|----------|----------|
| `0001_init.up.sql` | Schema completo + seed RBAC (sem permissões financeiras) + IBGE |
| `0001_init.down.sql` | Drop das tabelas da aplicação |

## Comandos

Na pasta `backend/`:

```powershell
$env:DATABASE_URL = "postgres://tracking:tracking@localhost:5432/tracking?sslmode=disable"
go run ./cmd/migrate up
go run ./cmd/migrate version
```

## Banco limpo (dev)

```powershell
# na raiz tracking-backend
docker compose down -v
docker compose up -d postgres
cd backend
go run ./cmd/migrate up
```

Não há caminho de upgrade a partir do monorepo `tracking-passenger`. Use volume Docker novo.

## Escopo do schema

- Telemetria GPS (`vehicle_telemetry_points`, `route_execution_gps_metrics`)
- Destino da fábrica em `tenants` (sem tabela `clients`)
- Motorista mínimo (sem CNH/endereço); ocorrências com categorias de rota
- Sem consolidação, custos operacionais, contratos de receita ou ledger de combustível

Papéis de escritório: `tenant_admin`, `route_manager`, `operations`, `viewer`; plataforma: `platform_admin`, `platform_operations`, `platform_analyst`.

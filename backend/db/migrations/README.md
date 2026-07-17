# Migrações SQL (golang-migrate) — fork

Schema day-one do produto **rotas + combustível (litros)**. Uma única migration inicial; sem histórico.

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

- `operational_cost_events.event_type` = só `fuel_supply` (`amount` nullable)
- Destino da fábrica em `tenants` (sem tabela `clients`)
- Motorista mínimo (sem CNH/endereço); ocorrências com categorias de rota
- Sem consolidação, contratos de receita, custos fixos/mensais

Papéis `finance` / `platform_finance` existem no catálogo RBAC (legado de nomes nos testes), mas **sem** permissões monetárias.

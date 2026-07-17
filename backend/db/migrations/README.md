# Migrações SQL (golang-migrate) — fork

Schema do produto **rotas + combustível (litros)**. Histórico pré-fork foi **apagado**.

## Ficheiros

| Ficheiro | Conteúdo |
|----------|----------|
| `0001_init.up.sql` | Schema completo + seed RBAC + IBGE |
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

## Fora do schema

- consolidação financeira, contratos de receita
- `vehicle_fixed_costs`, `driver_monthly_costs`
- permissões monetárias / consolidation / revenue

`clients` permanece até o colapso Client → Tenant (ver `GUIA-LIMPEZA-E-MIGRACAO.md`).

# tracking-backend

API Go do Tracking (fork **rotas + combustível**). Multi-tenant; sem consolidação financeira nem ledger monetário completo.

## Pré-requisitos

- Go 1.22+
- Docker Desktop (PostgreSQL, LocalStack opcional, OSRM)

## Desenvolvimento local

```powershell
.\scripts\run-api-local.ps1
```

Smoke: `GET http://localhost:8080/health`

## Contratos

Fonte OpenAPI: repositório [tracking-docs](https://github.com/fpaula-ti/tracking-docs) (`contracts/`).

## Escopo removido (Rodada 1)

- M13 consolidação financeira
- Ledger M12 (manutenção, custos fixos, ajustes em R$)
- Contratos de receita
- Custos fixos de veículo / mensal de motorista (API)

Mantido: abastecimento em **litros**, alertas km/L, rotas, execução, telemetria, simulação/recomendações (sem KPIs em R$ na superfície).

## Migration de corte

`backend/db/migrations/0054_fork_scope_fuel_routes.up.sql`

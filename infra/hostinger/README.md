# Hostinger — samples de deploy (planeado)

Artefactos operacionais para as **3 VPS** (negócio, banco, observabilidade).

**Runbook canónico:** [`docs/arquitetura/13-configuracao-hostinger-deploy.md`](../../docs/arquitetura/13-configuracao-hostinger-deploy.md)

## Conteúdo previsto (PR futuro)

| Pasta | Conteúdo |
|-------|----------|
| `nginx/` | Exemplo `server` block — `/api` → API, `/` → SPA |
| `systemd/` | Units `telemetry-archiver.service` + `.timer` (02:00 UTC) |
| `compose/` | Docker Compose por VPS (obs stack, opcional API) |

Histórico deploy AWS: branch `archive/aws-pre-hostinger`.

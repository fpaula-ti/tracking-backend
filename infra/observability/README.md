# Observabilidade local (stack LGTM)

Serviços opcionais no `docker-compose.yml` (profile `observability`).

## Subir

```powershell
docker compose --profile observability up -d
```

## Portas

| Serviço | Porta | Uso |
|---------|-------|-----|
| Grafana | 3000 | Dashboards (admin / admin) |
| Prometheus | 9090 | Métricas |
| Loki | 3100 | Logs |
| Tempo | 3200 (UI), 4318 (OTLP HTTP) | Traces |
| OTel Collector | 4317/4318 | Hub OTLP |

## API (host)

Com a API em `localhost:8080`:

```env
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318
OTEL_SERVICE_NAME=tracking-api
OTEL_TRACES_SAMPLER_ARG=1.0
```

Prometheus faz scrape de `host.docker.internal:8080/metrics`.

Logs da API continuam em **stdout JSON** (`slog`). Em dev local, consulte o terminal ou configure um agente (Alloy/Promtail) apontando para o ficheiro de log se redirecionar stdout.

# OSRM local — Norte (BR) / Manaus e Amazonas

Sidecar usado pela API Tracking para geometria de rotas (`calculate-geometry`), matriz do motor automático M08 (`/table`) e snap de paradas M07 (`/nearest`).

**Tile:** Geofabrik [`norte-latest.osm.pbf`](https://download.geofabrik.de/south-america/brazil/norte.html) (~150 MB) — cobre o estado do **Amazonas** e demais UFs do Norte. Não existe extract Geofabrik só “Amazonas” no caminho antigo; o script grava tiles com prefixo `amazonas.osrm*` por convenção do compose.

## Pré-requisitos

- Docker Desktop (Windows/macOS) ou Docker Engine (Linux)
- ~4 GB RAM livres durante o preprocess (`osrm-extract` / `partition` / `customize`)
- ~300 MB–800 MB de disco após o build

## Build único (obrigatório antes do primeiro `docker compose up`)

Na raiz do repositório:

```powershell
.\scripts\osrm-build-amazonas.ps1
```

Gera os ficheiros `infra/osrm/data/amazonas.osrm*` a partir do PBF do estado do Amazonas ([Geofabrik](https://download.geofabrik.de/south-america/brazil/amazonas.html)).

## Subir o serviço

```powershell
docker compose up -d osrm
```

Verificação local: `http://localhost:5000/nearest/v1/driving/-60.021,-3.119?number=1`

Exemplo de rota (coordenadas em Manaus):

```text
GET http://localhost:5000/route/v1/driving/-60.021,-3.119;-60.010,-3.105?overview=false
```

## API Tracking

Defina `OSRM_BASE_URL=http://localhost:5000` (default em `run-api-local.ps1` e `ENV=development`).

Coordenadas **fora** do extract Amazonas podem devolver `NoRoute` — não há fallback Haversine para erros 4xx.

## Atualizar mapa

Reexecute `osrm-build-amazonas.ps1` quando quiser um PBF mais recente; pare o container `osrm` antes se estiver em execução.

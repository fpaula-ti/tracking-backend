.PHONY: help setup dev-login wait-postgres seed-dev \
        docker-up docker-down \
        migrate-up migrate-down migrate-create \
        sqlc \
        test test-integration test-web \
        lint fmt \

# Load .env.local if it exists
-include .env.local
export

# ── Help ─────────────────────────────────────────────────────
help:
	@echo "Available targets:"
	@echo "  setup               First-time setup: deps + infra + migrations + dev seed"
	@echo "  dev-login           docker-up + wait postgres + migrate-up + seed-dev (login web)"
	@echo "  wait-postgres       Block until Postgres accepts connections (docker compose)"
	@echo "  seed-dev            Apply scripts/dev-seed.sql (tenant + dev + platform@tracking.local)"
	@echo "  docker-up           Start postgres, localstack, pgadmin, osrm"
	@echo "  docker-down         Stop all infra containers"
	@echo "  migrate-up          Apply all pending migrations"
	@echo "  migrate-down        Reverse all migrations"
	@echo "  migrate-create NAME Create a new migration file pair"
	@echo "  sqlc                Regenerate sqlc Go code from queries"
	@echo "  test                Run backend unit tests"
	@echo "  test-integration    Run backend integration tests (needs DB)"
	@echo "  test-web            Run web frontend tests"
	@echo "  lint                Run linters (golangci-lint + eslint)"
	@echo "  fmt                 Format all code"

# ── First-time setup ─────────────────────────────────────────
setup: docker-up wait-postgres
	cd backend && go mod tidy
	$(MAKE) migrate-up
	$(MAKE) seed-dev
	@echo "Setup complete. Copy .env.example to .env.local (repo root) if missing."
	@echo "Login dev web: dev@tracking.local (tenant) ou platform@tracking.local (plataforma) — DevPass123!"

# ── One-shot dev stack (infra + schema + seed for office login) ─────────
dev-login: docker-up wait-postgres migrate-up seed-dev
	@echo ""
	@echo "Pronto. Credenciais: dev@tracking.local ou platform@tracking.local — DevPass123!"
	@echo "Seguinte: copiar .env.example -> .env.local (raiz), depois:"
	@echo "  Terminal A: cd backend && go run ./cmd/api"
	@echo "  Terminal B: cd web && npm install && npm run dev  -> http://localhost:5173"

wait-postgres:
	@echo "Waiting for PostgreSQL (docker)..."
	@i=0; while [ $$i -lt 90 ]; do \
	  if docker compose exec -T postgres pg_isready -U tracking >/dev/null 2>&1; then \
	    echo "Postgres is ready."; exit 0; \
	  fi; \
	  i=$$((i+1)); sleep 1; \
	done; echo "Postgres not ready after 90s"; exit 1

seed-dev:
	@echo "Applying scripts/dev-seed.sql..."
	@docker compose exec -T postgres psql -U tracking -d tracking -v ON_ERROR_STOP=1 < scripts/dev-seed.sql
	@echo "Seed aplicado."

# ── Infra ─────────────────────────────────────────────────────
docker-up:
	docker compose up -d

docker-down:
	docker compose down

# ── Migrations ────────────────────────────────────────────────
migrate-up:
	cd backend && go run ./cmd/migrate up

migrate-down:
	cd backend && go run ./cmd/migrate down

migrate-create:
	@test -n "$(NAME)" || (echo "Usage: make migrate-create NAME=create_vehicles"; exit 1)
	@NEXT=$$(ls backend/db/migrations/*.sql 2>/dev/null | wc -l | xargs -I{} expr {} / 2 + 1 | xargs printf "%04d"); \
	touch backend/db/migrations/$${NEXT}_$(NAME).up.sql; \
	touch backend/db/migrations/$${NEXT}_$(NAME).down.sql; \
	echo "Created: backend/db/migrations/$${NEXT}_$(NAME).{up,down}.sql"

# ── Code generation ───────────────────────────────────────────
sqlc:
	cd backend && sqlc generate

# ── Tests ─────────────────────────────────────────────────────
test:
	cd backend && go test ./...

test-integration:
	cd backend && go test -tags=integration -count=1 ./...
# Windows Docker Desktop/WSL2: se Testcontainers falhar com "rootless ... Windows", usar:
#   powershell -NoProfile -File backend/scripts/run-integration-tests.ps1

test-web:
	cd web && npm run test

# ── Code quality ─────────────────────────────────────────────
lint:
	cd backend && golangci-lint run ./...
	@test -d web/node_modules && cd web && npm run lint || echo "web: run 'npm install' first"

fmt:
	cd backend && goimports -w . && gofmt -w .
	@test -d web/node_modules && cd web && npm run format || echo "web: run 'npm install' first"

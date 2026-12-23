.PHONY: up down db api web test test-api test-web
DEV_DB = postgres://kolegyum:kolegyum@$(1)/kolegyum?sslmode=disable
COMPOSE = DATABASE_URL="$(call DEV_DB,dev-db:5432)" docker compose -p kolegyum-dev -f docker-compose.yml -f compose.dev.yaml

up: ## Canlıdaki imajları yerelde çalıştırır: http://localhost:8080
	$(COMPOSE) up -d --build --wait

down:
	$(COMPOSE) down

db: ## Yalnızca veritabanı (geliştirme için)
	$(COMPOSE) up -d --wait dev-db

api: ## http://localhost:8081
	cd apps/api && PORT=8081 DATABASE_URL="$(call DEV_DB,localhost:5434)" go run ./cmd/server

web: ## http://localhost:5173
	cd apps/web && npm run dev

test: test-api test-web ## make -j2 test ile ikisi birlikte çalışır

test-api:
	cd apps/api && go vet ./... && go test ./...

test-web:
	cd apps/web && npm run build

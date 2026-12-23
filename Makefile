.PHONY: env up down db api web test test-api test-web
-include .env
export
COMPOSE = docker compose -f docker-compose.yml -f compose.dev.yaml

env: ## .env oluşturur (varsa dokunmaz)
	@test -f .env || sed "s|^POSTGRES_PASSWORD=.*|POSTGRES_PASSWORD=$$(openssl rand -hex 24)|" .env.example > .env

up: ## Canlıdakiyle aynı imajı yerelde çalıştırır: http://localhost:8080
	$(COMPOSE) up -d --build --wait

down:
	$(COMPOSE) down

db: ## Yalnızca veritabanı (geliştirme için)
	$(COMPOSE) up -d --wait kolegyum-db

api:
	cd apps/api && DATABASE_URL="postgres://kolegyum:$(POSTGRES_PASSWORD)@localhost:5434/kolegyum?sslmode=disable" go run ./cmd/server

web: ## http://localhost:5173
	cd apps/web && npm run dev

test: ## make -j2 test ile ikisi birlikte çalışır
test: test-api test-web

test-api:
	cd apps/api && go vet ./... && go test ./...

test-web:
	cd apps/web && npm run build

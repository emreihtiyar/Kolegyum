.PHONY: up down db api web fake sqlc test test-api test-web
DEV_DB = postgres://kolegyum:kolegyum@$(1)/kolegyum?sslmode=disable
# Yalnızca yerel veritabanındaki token'ları şifreler; canlıda kullanma.
DEV_KEY = yerel-gelistirme-anahtari-canlida-kullanma
# Jina aramaları yerelde sahte servise gider. Gerçeğini denemek için: make api JINA_URL=
JINA_URL = http://localhost:8082/jina
COMPOSE = DATABASE_URL="$(call DEV_DB,dev-db:5432)" ENCRYPTION_KEY="$(DEV_KEY)" docker compose -p kolegyum-dev -f docker-compose.yml -f compose.dev.yaml

up: ## Canlıdaki imajları yerelde çalıştırır: http://localhost:8080
	$(COMPOSE) up -d --build --wait

down:
	$(COMPOSE) down

db: ## Yalnızca veritabanı (geliştirme için)
	$(COMPOSE) up -d --wait dev-db

api: ## http://localhost:8081
	cd apps/api && PORT=8081 ALLOW_PRIVATE_PAGES=true JINA_URL=$(JINA_URL) ENCRYPTION_KEY="$(DEV_KEY)" DATABASE_URL="$(call DEV_DB,localhost:5434)" go run ./cmd/server

web: ## http://localhost:5173
	cd apps/web && npm run dev

fake: ## Ücretsiz deneme sağlayıcısı: http://localhost:8082/v1
	cd apps/api && go run ./cmd/fakeprovider

sqlc: ## queries.sql değişince Go kodunu yeniden üretir
	cd apps/api && go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1 generate

test: test-api test-web ## make -j2 test ile ikisi birlikte çalışır

test-api: ## Önce make db; testler geçici bir veritabanı kurup siler
	cd apps/api && go vet ./... && TEST_DATABASE_URL="$(call DEV_DB,localhost:5434)" go test ./...

test-web:
	cd apps/web && npm run build

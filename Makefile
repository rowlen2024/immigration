.DEFAULT_GOAL := build
COMPOSE = docker compose -f docker-compose.yml
.PHONY: dev dev-backend dev-frontend up down migrate migrate-check test test-cover check integration build clean install generate-variants docker-restart docker-logs

dev:
	docker compose up -d --wait mysql
	@echo "Run make dev-backend and make dev-frontend in two terminals."

dev-backend:
	cd backend && go run ./cmd/server

dev-frontend:
	cd frontend && npm run dev

install:
	cd backend && go mod download
	cd frontend && npm ci

check:
	node scripts/check.mjs --build

integration:
	node scripts/test-mysql.mjs 8.4

test:
	cd backend && go test -count=1 ./...

test-cover:
	cd backend && go test ./... -coverprofile=coverage.out && go tool cover -func=coverage.out

migrate:
	cd backend && go run ./cmd/server migrate

migrate-check:
	cd backend && go run ./cmd/server migrate --check

generate-variants:
	cd backend && go run ./cmd/server generate-variants

build:
	docker compose build

up:
	$(COMPOSE) up -d

down:
	$(COMPOSE) down

docker-restart:
	$(COMPOSE) up -d --build

docker-logs:
	docker compose logs -f

# Keep databases, uploads, installed dependencies and running services intact.
clean:
	cd frontend && npx --no-install nuxi cleanup

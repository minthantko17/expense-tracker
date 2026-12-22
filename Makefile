-include .env
export

DB_URL = mysql://$(DB_USER):$(DB_PASSWORD)@tcp($(DB_HOST):$(DB_PORT))/$(DB_NAME)

.PHONY: help run build check test test-cover test-integration tidy db-up db-down db-reset db-seed migrate-up migrate-down migrate-version docker-build docker-up docker-down docker-logs

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*## ' Makefile | awk -F':.*## ' '{printf "  make %-16s %s\n", $$1, $$2}'

run: ## Run api server
	go run ./cmd/api

build: ## Build a binary into bin/app
	go build -o bin/app ./cmd/api

check: ## Compile and run vet
	go build ./...
	go vet ./...

test: ## Run unit tests (no database needed)
	go test ./...

test-cover: ## Run unit tests and show coverage per function
	go test ./... -coverprofile=coverage.out
	go tool cover -func=coverage.out
	@rm -f coverage.out

test-integration: ## Run integration tests (needs Docker running)
	go test -tags=integration -count=1 ./test/integration/

tidy: ## Sync go.mod with the imports from code
	go mod tidy

db-up: ## Start database (with docker compose up -d)
	docker compose up -d

db-down: ## Stop database (with docker compose down)
	docker compose down

db-reset: ## Delete volume, recreate db, apply migrations
	docker compose down -v
	docker compose up -d
	@echo "waiting for MySQL..."
	@until docker exec expense_tracker_db mysqladmin ping -h127.0.0.1 -uroot -p$(DB_ROOT_PASSWORD) --silent >/dev/null 2>&1; do sleep 1; done
	$(MAKE) migrate-up

db-seed: ## Add demo users and transactions (empty database only, see cmd/seed)
	go run ./cmd/seed

docker-build: ## Build the API image
	docker compose --profile app build api

docker-up: ## Start database, migrations and API in Docker (build first if needed)
	docker compose --profile app up -d --build

docker-down: ## Stop everything started by docker-up (data is kept)
	docker compose --profile app down

docker-logs: ## Follow the API logs (Ctrl+C to leave)
	docker compose logs -f api

migrate-up: ## Apply all new migrations
	migrate -path migrations -database "$(DB_URL)" up

migrate-down: ## Undo the last migration
	migrate -path migrations -database "$(DB_URL)" down 1

migrate-version: ## Show current migration version
	migrate -path migrations -database "$(DB_URL)" version

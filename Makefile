.PHONY: help run build check tidy db-up db-down db-reset

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*## ' Makefile | awk -F':.*## ' '{printf "  make %-10s %s\n", $$1, $$2}'

run: ## Run api server
	go run ./cmd/api

build: ## Build a binary into bin/app
	go build -o bin/app ./cmd/api

check: ## Compile and run vet
	go build ./...
	go vet ./...

tidy: ## Sync go.mod with the imports from code
	go mod tidy

db-up: ## Start database (with docker compose up -d)
	docker compose up -d

db-down: ## Stop database (with docker compose down)
	docker compose down

db-reset: ## Delete volume and recreate db
	docker compose down -v
	docker compose up -d

.DEFAULT_GOAL := help

# Local dev database (matches docker-compose.yml). Override with `make migrate-up DATABASE_URL=...`.
DATABASE_URL ?= postgres://pulse:pulse@localhost:5432/pulse?sslmode=disable
MIGRATIONS   := backend/db/migrations
# Development-only signing key. Real environments set their own secret.
JWT_SECRET   ?= dev-only-jwt-secret-change-me-0123456789
# Browsers send Secure cookies to http://localhost, but some API tools (VS Code REST Client)
# only send them over https. Local dev only; everywhere else the API defaults to Secure.
COOKIE_SECURE ?= false

.PHONY: help infra infra-down api dashboard full full-down test lint \
        migrate-new migrate-up migrate-down migrate-version sqlc psql

help: ## List all commands
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2}'

## --- Daily development ---

infra: ## Start Postgres in Docker
	docker compose up -d

infra-down: ## Stop Docker infrastructure (keeps data)
	docker compose down

api: ## Run the Go API on :8080
	cd backend && DATABASE_URL='$(DATABASE_URL)' JWT_SECRET='$(JWT_SECRET)' COOKIE_SECURE='$(COOKIE_SECURE)' go run ./cmd/api

dashboard: ## Run the dashboard on :5173
	pnpm --filter @pulse/dashboard dev

## --- Database ---

migrate-new: ## Create a migration pair: make migrate-new name=create_users
	@test -n "$(name)" || (echo "usage: make migrate-new name=<snake_case_name>" && exit 1)
	migrate create -ext sql -dir $(MIGRATIONS) -seq $(name)

migrate-up: ## Apply all pending migrations
	migrate -path $(MIGRATIONS) -database '$(DATABASE_URL)' up

migrate-down: ## Roll back the most recent migration
	migrate -path $(MIGRATIONS) -database '$(DATABASE_URL)' down 1

migrate-version: ## Show the current migration version
	migrate -path $(MIGRATIONS) -database '$(DATABASE_URL)' version

sqlc: ## Generate Go code from SQL queries
	cd backend && sqlc generate

psql: ## Open psql inside the Postgres container
	docker compose exec postgres psql -U pulse -d pulse

## --- Production-like ---

full: ## Build and run the whole stack in containers (dashboard on :3000)
	docker compose --profile full up --build

full-down: ## Stop the full stack
	docker compose --profile full down

## --- Checks ---

test: ## Go tests (race detector) and frontend tests
	cd backend && go test -race ./...
	pnpm test

lint: ## Run golangci-lint
	cd backend && golangci-lint run ./...

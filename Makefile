.PHONY: help services migrate demo api worker test lint tools generate check-generated

export PATH := $(PATH):$(shell go env GOPATH)/bin
RUN := set -a; . ./.env; set +a; cd backend && go run

help: ## List the commands
	@grep -hE '^[a-z-]+:.*##' $(MAKEFILE_LIST) | sed -E 's/:.*## /: /'

.env:
	cp .env.example .env

services: .env ## Start PostgreSQL, Redis, the mailbox and file storage
	docker compose up -d --wait
	$(RUN) ./cmd/provision storage

migrate: .env ## Apply database migrations
	$(RUN) ./cmd/migrate up

demo: .env ## Create a tenant with sample accounts
	$(RUN) ./cmd/provision demo

api: .env ## Run the API on port 8080
	$(RUN) ./cmd/api

worker: .env ## Run the worker that sends messages and checks files
	$(RUN) ./cmd/worker

test: ## Test everything (needs the services)
	cd backend && go test -race ./...
	pnpm test

load: ## Measure the speed with the data of a large customer
	cd backend && go test -tags load ./internal/server -run TestLoad -count=1 -v

lint: ## Check style and types
	cd backend && golangci-lint run ./...
	pnpm lint
	pnpm typecheck

tools: ## Install the Go tools that lint and generate need
	go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.32.0
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.14.0

generate: ## Regenerate code and API.md from the SQL and the API contract
	cd backend && sqlc generate
	pnpm generate

check-generated: generate ## Fail if generated code is out of date
	git diff --exit-code -- backend/internal/database/db packages/api-client/src/schema.ts API.md

.DEFAULT_GOAL := help

COMPOSE  := docker compose -f docker-compose.local.yml
PKG      ?= ./...
FUZZ     ?= FuzzRoundTrip
FUZZTIME ?= 30s
ENV_FILE ?= .env.local
CMD      ?= api
WITH_ENV  = set -a && . ./$(ENV_FILE) && set +a &&
GOOSE     = go tool goose -dir migrations
# buf has its own module file: its dependencies conflict with sqlc's.
BUF       = go tool -modfile=tools/buf.mod buf

.PHONY: help run generate proto-lint proto-breaking test-integration migrate-up migrate-down migrate-status migrate-new fmt fmt-check lint vet test race fuzz cover tidy check \
        up up-failover down reset ps logs dev hooks emails emails-check emails-preview debezium loadtest-seed loadtest loadtest-clean web-install web-dev web-build

help: ## List targets
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | \
		awk 'BEGIN {FS = ":.*?## "} {printf "  %-15s %s\n", $$1, $$2}'

## Go

run: ## Run a binary with .env.local loaded: make run CMD=redirect
	@test -f $(ENV_FILE) || { echo "$(ENV_FILE) not found: cp .env.example $(ENV_FILE)"; exit 1; }
	$(WITH_ENV) go run ./cmd/$(CMD)

## Database

generate: ## Regenerate Go code from SQL (sqlc) and protobuf (buf)
	go tool sqlc generate
	$(BUF) generate

proto-lint: ## Lint the protobuf contracts
	$(BUF) lint

proto-breaking: ## Fail if contracts changed in a way that breaks consumers on main
	$(BUF) breaking --against '.git#branch=main'


migrate-up: ## Apply all pending migrations to the primary
	$(WITH_ENV) $(GOOSE) postgres "$$TERN_PG_PRIMARY_URL" up

migrate-down: ## Roll back the most recent migration
	$(WITH_ENV) $(GOOSE) postgres "$$TERN_PG_PRIMARY_URL" down

migrate-status: ## List migrations and whether each is applied
	$(WITH_ENV) $(GOOSE) postgres "$$TERN_PG_PRIMARY_URL" status

migrate-new: ## Create a new migration: make migrate-new NAME=add_link_owner
	@test -n "$(NAME)" || { echo "usage: make migrate-new NAME=add_link_owner"; exit 1; }
	$(GOOSE) -s create $(NAME) sql

fmt: ## Format code (gofumpt + goimports)
	golangci-lint fmt ./...

fmt-check: ## Fail if any file is not formatted
	golangci-lint fmt --diff ./...

lint: ## Run linters
	golangci-lint run ./...

vet: ## Run go vet
	go vet ./...

test: ## Run tests
	go test $(PKG)

test-integration: ## Run integration tests against local Postgres (make up first)
	$(WITH_ENV) go test -race -tags integration -count=1 ./internal/store/...

race: ## Run tests with the race detector
	go test -race $(PKG)

fuzz: ## Fuzz one target: make fuzz PKG=./internal/shortcode FUZZ=FuzzRoundTrip
	go test -run='^$$' -fuzz=$(FUZZ) -fuzztime=$(FUZZTIME) $(PKG)

cover: ## Show test coverage per function
	go test -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out

tidy: ## Tidy go.mod and go.sum
	go mod tidy

check: fmt-check vet lint proto-lint race ## Everything CI should run

debezium: ## Register the Debezium outbox connector (make dev does this)
	scripts/register-debezium.sh

## Load tests (k6 runs in Docker; nothing to install)
N        ?= 10000
VUS      ?= 50
DURATION ?= 30s

loadtest-seed: ## Insert N links (codes lt-0...) for load tests: make loadtest-seed N=10000
	$(COMPOSE) exec -T pg-primary sh -c 'psql -q -U "$$POSTGRES_USER" -d "$$POSTGRES_DB" -v n=$(N)' < loadtest/seed.sql

loadtest: ## Load-test the redirect service on :8081: make loadtest VUS=50 DURATION=30s
	docker run --rm -i --add-host=host.docker.internal:host-gateway \
		-e CODES=$(N) -e VUS=$(VUS) -e DURATION=$(DURATION) \
		grafana/k6 run --quiet - < loadtest/redirect.js

loadtest-clean: ## Delete the load-test links
	$(COMPOSE) exec -T pg-primary sh -c 'psql -q -U "$$POSTGRES_USER" -d "$$POSTGRES_DB" -c "DELETE FROM links WHERE code LIKE '"'"'lt-%'"'"' AND owner_id IS NULL"'

## Local infrastructure

up: ## Start local infrastructure
	$(COMPOSE) up -d

up-failover: ## Start local infrastructure with Redis replicas
	$(COMPOSE) --profile failover up -d

down: ## Stop local infrastructure, keep data
	$(COMPOSE) --profile failover down

reset: ## Stop local infrastructure and DELETE all local data
	$(COMPOSE) --profile failover down -v

dev: ## Start containers, api, worker and the dashboard in one terminal (mprocs.yml)
	@if command -v mprocs >/dev/null; then mprocs --config mprocs.yml; \
	else npx -y mprocs --config mprocs.yml; fi

hooks: ## Install the git hooks from lefthook.yml (needs lefthook: brew install lefthook)
	@if command -v lefthook >/dev/null; then lefthook install; \
	else npx -y lefthook install; fi

emails: ## Render the React Email templates (tools/emails) into internal/email/templates
	cd tools/emails && pnpm install --frozen-lockfile --silent && pnpm generate

emails-check: ## Fail if internal/email/templates is stale
	cd tools/emails && pnpm install --frozen-lockfile --silent && pnpm check

emails-preview: ## Preview the email templates in a browser on :3030
	cd tools/emails && pnpm preview

web-install: ## Install the dashboard's dependencies
	cd web && pnpm install

web-dev: ## Run the dashboard on :5173, proxying /api to the API on :8090
	cd web && pnpm dev

web-build: ## Type-check and build the dashboard into web/dist
	cd web && pnpm build

ps: ## Show container status
	$(COMPOSE) --profile failover ps

logs: ## Follow logs: make logs S=pg-replica
	$(COMPOSE) logs -f $(S)

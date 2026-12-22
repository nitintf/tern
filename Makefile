.DEFAULT_GOAL := help

COMPOSE  := docker compose -f docker-compose.local.yml
PKG      ?= ./...
FUZZ     ?= FuzzRoundTrip
FUZZTIME ?= 30s
ENV_FILE ?= .env.local
CMD      ?= api

.PHONY: help run fmt fmt-check lint vet test race fuzz cover tidy check \
        up up-failover down reset ps logs

help: ## List targets
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | \
		awk 'BEGIN {FS = ":.*?## "} {printf "  %-12s %s\n", $$1, $$2}'

## Go

run: ## Run a binary with .env.local loaded: make run CMD=redirect
	@test -f $(ENV_FILE) || { echo "$(ENV_FILE) not found: cp .env.example $(ENV_FILE)"; exit 1; }
	set -a && . ./$(ENV_FILE) && set +a && go run ./cmd/$(CMD)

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

race: ## Run tests with the race detector
	go test -race $(PKG)

fuzz: ## Fuzz one target: make fuzz PKG=./internal/shortcode FUZZ=FuzzRoundTrip
	go test -run='^$$' -fuzz=$(FUZZ) -fuzztime=$(FUZZTIME) $(PKG)

cover: ## Show test coverage per function
	go test -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out

tidy: ## Tidy go.mod and go.sum
	go mod tidy

check: fmt-check vet lint race ## Everything CI should run

## Local infrastructure

up: ## Start local infrastructure
	$(COMPOSE) up -d

up-failover: ## Start local infrastructure with Redis replicas
	$(COMPOSE) --profile failover up -d

down: ## Stop local infrastructure, keep data
	$(COMPOSE) --profile failover down

reset: ## Stop local infrastructure and DELETE all local data
	$(COMPOSE) --profile failover down -v

ps: ## Show container status
	$(COMPOSE) --profile failover ps

logs: ## Follow logs: make logs S=pg-replica
	$(COMPOSE) logs -f $(S)

SHELL := /bin/sh
COMPOSE := docker compose
LOCAL_CERT := certs/localhost.pem

.DEFAULT_GOAL := help

.PHONY: help build run run-worker token up down logs certs test test-integration lint fmt vet coverage verify clean

help: ## Print the targets
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-16s %s\n", $$1, $$2}'

build: ## Compile all packages
	go build ./...

run: ## Run the API on the host
	go run ./cmd/sbs api

run-worker: ## Run the worker on the host
	go run ./cmd/sbs worker

token: ## Create a development API token (ARGS="-expires 720h" for an expiry)
	$(COMPOSE) run --rm token token create -company "Alpha Sales" $(ARGS)

certs: $(LOCAL_CERT) ## Create local TLS certificates with mkcert

$(LOCAL_CERT):
	mkcert -install
	mkdir -p certs
	mkcert -cert-file certs/localhost.pem -key-file certs/localhost-key.pem localhost 127.0.0.1
	cp "$$(mkcert -CAROOT)/rootCA.pem" certs/rootCA.pem
	# The API container runs as a non-root user. A Compose file secret keeps
	# the host file mode, so the local development key must be readable.
	chmod 0644 certs/localhost-key.pem

up: certs ## Start the stack in Docker
	$(COMPOSE) up -d --build --wait

down: ## Stop the stack
	$(COMPOSE) down

logs: ## Follow the API logs
	$(COMPOSE) logs -f api

test: ## Run the unit tests
	go test ./...

test-integration: ## Run the integration tests against Postgres
	$(COMPOSE) up -d --wait postgres
	$(COMPOSE) run --rm flyway
	$(COMPOSE) run --rm --no-deps roles
	go test -tags=integration ./...

lint: ## Run the linters
	golangci-lint run

fmt: ## Format the code
	golangci-lint fmt

vet: ## Run go vet
	go vet ./...

coverage: ## Run the tests and enforce the coverage gate
	go test -tags=integration -coverprofile=coverage.out ./...
	go run ./tools/coverage-filter -in coverage.out -out coverage.filtered.out -min 90

verify: fmt lint vet test ## Run the local checks

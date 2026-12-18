# Single entry point for developers, agents, and CI.
# Run `make help` to list targets.

SHELL := /bin/bash
.DEFAULT_GOAL := help

COMPOSE      := docker compose -f deploy/compose.dev.yaml
DB_USER      := stds
DB_NAME      := stds
DATABASE_URL ?= postgres://stds:stds@localhost:55432/stds?sslmode=disable
TEST_DATABASE_URL ?= postgres://stds:stds@localhost:55432/stds_test?sslmode=disable
GOOSE        := cd backend && go tool goose -dir migrations postgres "$(DATABASE_URL)"

.PHONY: help dev dev-down db-up migrate db-reset check test test-db test-run generate

help: ## List targets
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-10s %s\n", $$1, $$2}'

dev: db-up migrate ## Start local DB, backend, and frontend (Ctrl-C stops apps)
	@set -a; [ -f .env ] && . ./.env; set +a; \
	export APP_ENV="$${APP_ENV:-development}" APP_BASE_URL="$${APP_BASE_URL:-http://localhost:4200}" \
		DATABASE_URL="$(DATABASE_URL)"; \
	trap 'kill 0' EXIT; \
	(cd backend && go run -tags testlogin ./cmd/server) & \
	(cd frontend && npm start) & \
	wait

dev-down: ## Stop the local DB container (data is kept)
	$(COMPOSE) down

db-up:
	$(COMPOSE) up -d --wait

migrate: ## Apply pending migrations to the local DB
ifeq ($(wildcard backend/migrations/*.sql),)
	@echo "migrate: no migration files yet, skipping"
else
	$(GOOSE) up
endif

db-reset: db-up ## Recreate the local DB, run migrations, load seed data
	$(COMPOSE) exec -T db psql -v ON_ERROR_STOP=1 -U $(DB_USER) -d postgres \
		-c 'DROP DATABASE IF EXISTS $(DB_NAME) WITH (FORCE)' \
		-c 'CREATE DATABASE $(DB_NAME) OWNER $(DB_USER)'
	$(MAKE) migrate
	@for f in $(sort $(wildcard backend/seed/*.sql)); do \
		echo "seed: $$f"; \
		$(COMPOSE) exec -T db psql -v ON_ERROR_STOP=1 -U $(DB_USER) -d $(DB_NAME) < $$f || exit 1; \
	done

check: ## Types, lint, format, fast tests (must stay within a few minutes)
	@unformatted=$$(cd backend && gofmt -l .); \
	if [ -n "$$unformatted" ]; then echo "gofmt needed:"; echo "$$unformatted"; exit 1; fi
	cd backend && go vet ./...
	cd backend && golangci-lint run ./...
	cd backend && golangci-lint run --build-tags integration,testlogin ./...
	cd backend && go test -short ./...
	cd backend && go test -short -tags testlogin ./...
	cd frontend && npm run lint
	cd frontend && npm run typecheck
	cd frontend && npm test

test: test-db test-run ## All tests, including integration tests on a fresh test database

test-db: db-up
	$(COMPOSE) exec -T db psql -v ON_ERROR_STOP=1 -U $(DB_USER) -d postgres \
		-c 'DROP DATABASE IF EXISTS $(DB_NAME)_test WITH (FORCE)' \
		-c 'CREATE DATABASE $(DB_NAME)_test OWNER $(DB_USER)'
	$(MAKE) migrate DATABASE_URL="$(TEST_DATABASE_URL)"

test-run: # Runs all tests against TEST_DATABASE_URL, which must be migrated
	cd backend && DATABASE_URL="$(TEST_DATABASE_URL)" go test -tags 'integration testlogin' ./...
	cd frontend && npm test

generate: ## Regenerate all derived files
	cd backend && go generate ./...
	cd backend && go tool sqlc generate
	cd frontend && npm run generate

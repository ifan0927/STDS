# Single entry point for developers, agents, and CI.
# Run `make help` to list targets.

SHELL := /bin/bash
.DEFAULT_GOAL := help

COMPOSE      := docker compose -f deploy/compose.dev.yaml
LEGACY_SAMPLE ?= ../stds_old/xoops_db.sql
LEGACY_PORT   ?= 53306
DB_USER      := stds
DB_NAME      := stds
DATABASE_URL ?= postgres://stds:stds@localhost:55432/stds?sslmode=disable
TEST_DATABASE_URL ?= postgres://stds:stds@localhost:55432/stds_test?sslmode=disable
# The one setting for the end-to-end database: it is recreated, migrated,
# and used by the backend from this URL, and must name a *_e2e database.
E2E_DATABASE_URL  ?= postgres://stds:stds@localhost:55432/stds_e2e?sslmode=disable
# make generate recreates this database; the name is fixed so that no setting
# can point it at another one. It lives in the compose database, or in the
# container SCHEMA_DB_CONTAINER names (CI), published on SCHEMA_DB_PORT.
SCHEMA_DB_NAME      := $(DB_NAME)_schema
SCHEMA_DB_CONTAINER ?=
SCHEMA_DB_PORT      ?= 55432
SCHEMA_DB_EXEC       = $(if $(SCHEMA_DB_CONTAINER),docker exec -i $(SCHEMA_DB_CONTAINER),$(COMPOSE) exec -T db)
SCHEMA_DB_URL       := postgres://stds:stds@localhost:$(SCHEMA_DB_PORT)/$(SCHEMA_DB_NAME)?sslmode=disable
GOOSE        := cd backend && go tool goose -dir migrations postgres "$(DATABASE_URL)"

.PHONY: help dev dev-down jobs db-up migrate db-reset check pr-check test test-db test-run generate generate-schema \
	e2e e2e-update-snapshots e2e-db ui-shots pr-threads legacy-sample-import legacy-sample-remove

help: ## List targets
	@grep -E '^[a-z0-9-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-22s %s\n", $$1, $$2}'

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

jobs: db-up migrate ## Run every background job once on the local DB
	cd backend && DATABASE_URL="$(DATABASE_URL)" go run ./cmd/jobs

legacy-sample-import: ## Start local MariaDB and import LEGACY_SAMPLE on LEGACY_PORT
	scripts/legacy/sample-db.sh import "$(LEGACY_SAMPLE)" "$(LEGACY_PORT)"

legacy-sample-remove: ## Remove the local legacy MariaDB container and its data
	scripts/legacy/sample-db.sh remove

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
	cd backend && go tool vacuum lint --no-update-check -r ../api/vacuum.yaml --format json ../api/openapi.yaml
	cd frontend && node --test scripts/*.test.mjs
	cd frontend && node scripts/check-dependencies.mjs
	@unformatted=$$(cd backend && gofmt -l .); \
	if [ -n "$$unformatted" ]; then echo "gofmt needed:"; echo "$$unformatted"; exit 1; fi
	cd backend && go vet ./...
	cd backend && golangci-lint run ./...
	cd backend && golangci-lint run --build-tags integration,testlogin ./...
# The Go test cache does not track contract and rule files outside backend/.
	cd backend && go test -short -count=1 ./...
	cd backend && go test -short -tags testlogin ./...
	cd frontend && npm run lint
# UI rules lint cannot see (CSS, page files, screen copy); see the script's header.
	cd frontend && node scripts/check-ui-rules.mjs
# Hand-written frontend sources; orval formats its own output.
	cd frontend && npx prettier --check --log-level warn src e2e scripts '*.ts' '*.js' '!src/app/api/generated/**'
	cd frontend && npm run typecheck
# Only the tests a change can affect; FULL=1 or CI runs all of them.
	cd frontend && npm test

pr-check: ## Run the PR checks on committed changes against the local origin/dev (git fetch first)
	scripts/ci/pr-diff-size.sh origin/dev 450 700
	scripts/ci/no-new-skips.sh origin/dev
	scripts/ci/domain-needs-tests.sh origin/dev
	scripts/ci/commit-messages.sh origin/dev
	scripts/ci/contract-breaking.sh origin/dev

test: test-db test-run ## All backend tests, including integration tests on a fresh test database

test-db: db-up
	$(COMPOSE) exec -T db psql -v ON_ERROR_STOP=1 -U $(DB_USER) -d postgres \
		-c 'DROP DATABASE IF EXISTS $(DB_NAME)_test WITH (FORCE)' \
		-c 'CREATE DATABASE $(DB_NAME)_test OWNER $(DB_USER)'
	$(MAKE) migrate DATABASE_URL="$(TEST_DATABASE_URL)"

test-run: # Runs all backend tests against TEST_DATABASE_URL, which must be migrated
	cd backend && DATABASE_URL="$(TEST_DATABASE_URL)" go test -tags 'integration testlogin' ./...

e2e: e2e-db ## End-to-end and screenshot tests on a fresh database (needs Docker; not in check)
	E2E_DATABASE_URL="$(E2E_DATABASE_URL)" scripts/e2e.sh

e2e-update-snapshots: e2e-db ## Like e2e, but writes new or changed screenshot baselines
	E2E_DATABASE_URL="$(E2E_DATABASE_URL)" scripts/e2e.sh --update-snapshots=changed

# Recreates the e2e database E2E_DATABASE_URL names, on the server it
# names, and migrates it; cmd/e2edb refuses, before connecting, a database
# whose name does not end in _e2e. The local database is started only when
# E2E_DATABASE_URL is the default (CI sets it to its service container).
e2e-db: $(if $(filter file,$(origin E2E_DATABASE_URL)),db-up)
	cd backend && go run ./cmd/e2edb "$(E2E_DATABASE_URL)"
	$(MAKE) migrate DATABASE_URL="$(E2E_DATABASE_URL)"

# Screenshots for checking screens by eye, without the backend, Docker or a
# database (frontend/playwright.ui-shots.config.ts); written to
# frontend/ui-shots/latest/. Build first:
# `cd frontend && npx ng build --configuration development`. Rendered on this
# machine's fonts: never baselines for e2e-update-snapshots.
# Only the screens a change can affect; FULL=1 takes all of them, as CI does.
ui-shots: ## Screenshots of the affected screens on fixed data (build the frontend first)
	cd frontend && node scripts/affected.mjs shots

pr-threads: ## Print unresolved review threads on a pull request
	@scripts/pr-threads.sh "$(PR)"

generate: ## Regenerate all derived files (needs Docker)
	cd backend && go generate ./...
	cd backend && go tool sqlc generate
# docs/generated (docs/adr/0023); make check runs the same test to compare.
	cd backend && go test -run '^TestGeneratedDocuments$$' ./internal/catalog -update
	cd frontend && npm run generate
	$(MAKE) generate-schema

# The schema documents, from an empty database and every migration.
generate-schema: $(if $(SCHEMA_DB_CONTAINER),,db-up)
	$(SCHEMA_DB_EXEC) psql -v ON_ERROR_STOP=1 -U $(DB_USER) -d postgres \
		-c 'DROP DATABASE IF EXISTS $(SCHEMA_DB_NAME) WITH (FORCE)' \
		-c 'CREATE DATABASE $(SCHEMA_DB_NAME) OWNER $(DB_USER)'
	$(MAKE) migrate DATABASE_URL="$(SCHEMA_DB_URL)"
	scripts/dump-schema.sh $(SCHEMA_DB_EXEC) pg_dump -U $(DB_USER) -d $(SCHEMA_DB_NAME)
	cd backend && go run ./cmd/schemadoc "$(SCHEMA_DB_URL)" ../docs/generated

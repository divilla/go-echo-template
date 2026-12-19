BASE_STACK = docker compose -f docker-compose.yaml
INTEGRATION_TEST_STACK = $(BASE_STACK) -f docker-compose-integration-test.yml
ALL_STACK = $(BASE_STACK)

# HELP =================================================================================================================
# This will output the help for each task
# thanks to https://marmelab.com/blog/2016/02/29/auto-documented-makefile.html

help: ## Display this help screen
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage:\n  make \033[36m<target>\033[0m\n"} /^[a-zA-Z_-]+:.*?##/ { printf "  \033[36m%-15s\033[0m %s\n", $$1, $$2 } /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) } ' $(MAKEFILE_LIST)
.PHONY: help

compose-up: ### Run docker compose (database only)
	$(BASE_STACK) up --build -d db && $(BASE_STACK) logs -f db
.PHONY: compose-up

compose-up-all: ### Run docker compose (database and backend)
	$(BASE_STACK) up --build -d
.PHONY: compose-up-all

compose-up-integration-test: ### Run docker compose with integration test
	$(INTEGRATION_TEST_STACK) up --build --abort-on-container-exit --exit-code-from integration-test; exit_code=$$?; \
	$(INTEGRATION_TEST_STACK) down --remove-orphans; exit $$exit_code
.PHONY: compose-up-integration-test

compose-down: ### Down docker compose
	$(ALL_STACK) down --remove-orphans
.PHONY: compose-down

swag-v1: ### generate Swagger 2.0 docs
	swag init -g internal/app/init.go --parseInternal
.PHONY: swag-v1

deps: ### deps tidy + verify
	go mod tidy && go mod verify
.PHONY: deps

deps-audit: ### check dependencies vulnerabilities
	govulncheck ./...
.PHONY: deps-audit

fix-diff: ### Show code changes by `go fix`
	go fix -diff ./...
.PHONY: fix-diff

format: ### Run code formatter
	go fix ./...
	gofumpt -l -w .
	gci write . --skip-generated -s standard -s default
.PHONY: format

run: deps swag-v1 ### run server with updated swagger docs
	go mod download && \
	CGO_ENABLED=0 go run ./cmd/server
.PHONY: run

docker-rm-volume: ### remove docker volume
	docker volume rm go-echo-template_db_data
.PHONY: docker-rm-volume

linter-golangci: ### check by golangci linter
	golangci-lint run
.PHONY: linter-golangci

linter-dotenv: ### check by dotenv linter
	dotenv-linter check -r .
.PHONY: linter-dotenv

test: ### run test
	go test -v -race -covermode atomic -coverprofile=coverage.txt ./internal/... ./pkg/...
.PHONY: test

cover: test ### verify 100% unit test coverage for module services
	@go tool cover -func=coverage.txt | awk '\
		/\/internal\/(app|models)\// { next } \
		/\/internal\/[^/]+\/service[^/]*\.go:/ { \
			found = 1; \
			print; \
			if ($$NF != "100.0%") { fail = 1 } \
		} \
		END { \
			if (!found) { print "No module service files found in coverage.txt" > "/dev/stderr"; exit 1 } \
			if (fail) { print "Service coverage must be 100.0%" > "/dev/stderr"; exit 1 } \
		}'
.PHONY: cover

integration-test: ### run integration-test
	go clean -testcache && go test -v ./integration-test/...
.PHONY: integration-test

ifneq ($(filter db-create db-seed db-migrate-up db-migrate-down,$(MAKECMDGOALS)),)
_PG_CONN := $(PG_CONN)
ifeq ($(_PG_CONN),)
-include .env
_PG_CONN := $(PG_CONN)
endif
PG_CONN := $(_PG_CONN)
endif

ifeq ($(firstword $(MAKECMDGOALS)),db-migrate-create)
MIGRATION_NAME := $(word 2,$(MAKECMDGOALS))
ifneq ($(MIGRATION_NAME),)
$(eval $(MIGRATION_NAME):;@:)
endif
endif

define PARSE_PG_CONN
conn='$(PG_CONN)'; \
test -n "$$conn" || { echo "PG_CONN is not set (copy .env.example to .env or pass PG_CONN=...)" >&2; exit 1; }; \
rest=$${conn#*://}; \
authority=$${rest%%/*}; \
case "$$authority" in *@*) ;; *) echo "PG_CONN must include a user" >&2; exit 1 ;; esac; \
userinfo=$${authority%@*}; \
user=$${userinfo%%:*}; \
test -n "$$user" || { echo "PG_CONN must include a user" >&2; exit 1; }; \
case "$$rest" in */*) ;; *) echo "PG_CONN must include a database name" >&2; exit 1 ;; esac; \
path=$${rest#*/}; \
db=$${path%%\?*}; \
test -n "$$db" || { echo "PG_CONN must include a database name" >&2; exit 1; }
endef

db-create: ### create database
	@$(PARSE_PG_CONN); \
	$(BASE_STACK) exec -T db psql -U "$$user" -v ON_ERROR_STOP=1 -v dbname="$$db" -d postgres < db/sql/create.sql
.PHONY: db-create

db-seed: ### seed demo data
	@$(PARSE_PG_CONN); \
	$(BASE_STACK) exec -T db psql -U "$$user" -v ON_ERROR_STOP=1 -d "$$db" < db/sql/seed.sql
.PHONY: db-seed

db-migrate-create: ### create new migration
	@test -n '$(MIGRATION_NAME)' || { echo "Usage: make db-migrate-create <name>" >&2; exit 1; }
	@command -v migrate >/dev/null 2>&1 || go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest
	migrate create -ext sql -dir db/migrations '$(MIGRATION_NAME)'
.PHONY: db-migrate-create

db-migrate-up: ### run migrations up
	@test -n '$(PG_CONN)' || { echo "PG_CONN is not set (copy .env.example to .env or pass PG_CONN=...)" >&2; exit 1; }
	@command -v migrate >/dev/null 2>&1 || go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest
	migrate -path db/migrations -database '$(PG_CONN)' up
.PHONY: db-migrate-up

db-migrate-down: ### run migrations down (1 step)
	@test -n '$(PG_CONN)' || { echo "PG_CONN is not set (copy .env.example to .env or pass PG_CONN=...)" >&2; exit 1; }
	@command -v migrate >/dev/null 2>&1 || go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest
	migrate -path db/migrations -database '$(PG_CONN)' down 1
.PHONY: db-migrate-down

bin-deps: ### install tools
	go install tool
	go install github.com/swaggo/swag/cmd/swag@v1.16.2
	go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest
.PHONY: bin-deps

pre-commit: format linter-golangci test cover ### run mandatory quality gates
.PHONY: pre-commit

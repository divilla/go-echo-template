BASE_STACK = docker compose -f docker-compose.yaml

# HELP =================================================================================================================
# This will output the help for each task
# thanks to https://marmelab.com/blog/2016/02/29/auto-documented-makefile.html

help: ## Display this help screen
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage:\n  make \033[36m<target>\033[0m\n"} /^[a-zA-Z0-9_-]+:.*?##/ { printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2 } /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) } ' $(MAKEFILE_LIST)
.PHONY: help

compose-up: ### Run docker compose (database only)
	$(BASE_STACK) up --build -d db && $(BASE_STACK) logs -f db
.PHONY: compose-up

compose-up-all: ### Run docker compose (database and backend)
	$(BASE_STACK) up --build -d
.PHONY: compose-up-all

compose-down: ### Down docker compose
	$(BASE_STACK) down --remove-orphans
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
	golangci-lint fmt
.PHONY: format

run: ### run server
	CGO_ENABLED=0 go run ./cmd/server
.PHONY: run

docker-rm-volume: ### remove docker compose volumes
	$(BASE_STACK) down -v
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
	@set -e; \
	expected=$$(find internal -mindepth 2 -maxdepth 2 -type f -name 'service*.go' ! -name '*_test.go' ! -path 'internal/app/*' ! -path 'internal/models/*' | sort); \
	test -n "$$expected" || { echo "No module service files found under internal/" >&2; exit 1; }; \
	go tool cover -func=coverage.txt | EXPECTED_SERVICES="$$expected" awk '\
		BEGIN { \
			n = split(ENVIRON["EXPECTED_SERVICES"], list, "\n"); \
			for (i = 1; i <= n; i++) { \
				if (list[i] != "") { wanted[list[i]] = 1 } \
			} \
		} \
		/\/internal\/(app|models)\// { next } \
		/\/internal\/[^/]+\/service[^/]*\.go:/ { \
			file = $$1; \
			sub(/:[0-9]+:$$/, "", file); \
			sub(/^.*\/internal\//, "internal/", file); \
			seen[file] = 1; \
			print; \
			if ($$NF != "100.0%") { fail = 1 } \
		} \
		END { \
			for (file in wanted) { \
				if (!seen[file]) { \
					print "Missing test coverage for " file > "/dev/stderr"; \
					fail = 1; \
				} \
			} \
			if (fail) { print "Service coverage must be 100.0%" > "/dev/stderr"; exit 1 } \
		}'
.PHONY: cover

ifneq ($(PG_CONN),)
export PG_CONN
endif

define LOAD_PG_CONN
if [ -z "$$PG_CONN" ] && [ -f .env ]; then set -a; . ./.env; set +a; fi; \
test -n "$$PG_CONN" || { echo "PG_CONN is not set (copy .env.example to .env or pass PG_CONN=...)" >&2; exit 1; }
endef

define PARSE_PG_CONN
$(LOAD_PG_CONN); \
case "$$PG_CONN" in *://*) ;; *) echo "PG_CONN must include a scheme (e.g. postgres://...)" >&2; exit 1 ;; esac; \
scheme=$${PG_CONN%%://*}; \
rest=$${PG_CONN#*://}; \
authority=$${rest%%/*}; \
case "$$authority" in *@*) ;; *) echo "PG_CONN must include a user" >&2; exit 1 ;; esac; \
userinfo=$${authority%@*}; \
user=$${userinfo%%:*}; \
test -n "$$user" || { echo "PG_CONN must include a user" >&2; exit 1; }; \
case "$$rest" in */*) ;; *) echo "PG_CONN must include a database name" >&2; exit 1 ;; esac; \
path=$${rest#*/}; \
db=$${path%%\?*}; \
test -n "$$db" || { echo "PG_CONN must include a database name" >&2; exit 1; }; \
case "$$path" in *\?*) query="?$${path#*\?}" ;; *) query="" ;; esac; \
maint_conn="$$scheme://$$authority/postgres$$query"
endef

db-create: ### create database
	@set -e; \
	$(PARSE_PG_CONN); \
	if command -v psql >/dev/null 2>&1; then \
		psql "$$maint_conn" -v ON_ERROR_STOP=1 -v dbname="$$db" < db/sql/create.sql; \
	else \
		$(BASE_STACK) exec -T db psql -U "$$user" -v ON_ERROR_STOP=1 -v dbname="$$db" -d postgres < db/sql/create.sql; \
	fi
.PHONY: db-create

db-seed: ### seed demo data
	@set -e; \
	$(PARSE_PG_CONN); \
	if command -v psql >/dev/null 2>&1; then \
		psql "$$PG_CONN" -v ON_ERROR_STOP=1 < db/sql/seed.sql; \
	else \
		$(BASE_STACK) exec -T db psql -U "$$user" -v ON_ERROR_STOP=1 -d "$$db" < db/sql/seed.sql; \
	fi
.PHONY: db-seed

db-migrate-create: ### create new migration (NAME=<name>)
	@test -n '$(NAME)' || { echo "Usage: make db-migrate-create NAME=<name>" >&2; exit 1; }
	@command -v migrate >/dev/null 2>&1 || go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest
	migrate create -ext sql -dir db/migrations '$(NAME)'
.PHONY: db-migrate-create

db-migrate-up: ### run migrations up
	@set -e; \
	$(LOAD_PG_CONN); \
	command -v migrate >/dev/null 2>&1 || go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest; \
	migrate -path db/migrations -database "$$PG_CONN" up
.PHONY: db-migrate-up

db-migrate-down: ### run migrations down (1 step)
	@set -e; \
	$(LOAD_PG_CONN); \
	command -v migrate >/dev/null 2>&1 || go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest; \
	migrate -path db/migrations -database "$$PG_CONN" down 1
.PHONY: db-migrate-down

bin-deps: ### install tools
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.12.2
	go install golang.org/x/vuln/cmd/govulncheck@latest
	go install github.com/swaggo/swag/cmd/swag@v1.16.2
	go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest
.PHONY: bin-deps

pre-commit: format linter-golangci test cover ### run mandatory quality gates
.PHONY: pre-commit

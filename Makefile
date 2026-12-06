.PHONY: run tidy deps migrate-up migrate-down sqlc swagger test test-validation test-validation-docker

# Load local env (DATABASE_URL, …). Copy from .env.example if missing.
ifneq (,$(wildcard .env))
include .env
export
endif

DATABASE_URL ?= postgres://user:password@localhost:5432/avent_erp?sslmode=disable
VALIDATION_PG_PORT ?= 54329
VALIDATION_DATABASE_URL ?= postgres://postgres:postgres@127.0.0.1:$(VALIDATION_PG_PORT)/avent_erp?sslmode=disable

## --- app ---

run:
	go run ./cmd/api

tidy:
	go mod tidy

deps:
	go get github.com/go-chi/chi/v5
	go get github.com/jackc/pgx/v5/pgxpool
	go get github.com/joho/godotenv
	go get github.com/swaggo/http-swagger/v2
	go get github.com/swaggo/swag
	go mod tidy

test:
	go test ./...

## --- database ---

migrate-up:
	migrate -path db/migrations -database "$(DATABASE_URL)" up

migrate-down:
	migrate -path db/migrations -database "$(DATABASE_URL)" down 1

sqlc:
	sqlc generate

## --- docs ---

swagger:
	go run github.com/swaggo/swag/cmd/swag@v1.16.4 init -g cmd/api/main.go -o internal/docs --parseInternal

## --- phase 7 validation ---

# Uses DATABASE_URL_TEST if set, otherwise DATABASE_URL. Requires migrated schema.
test-validation:
	INTEGRATION=1 DATABASE_URL_TEST="$(or $(DATABASE_URL_TEST),$(DATABASE_URL))" \
		go test ./tests/validation/ -count=1 -timeout 180s -v

# Ephemeral Postgres via Docker — preferred local run.
test-validation-docker:
	-docker rm -f avent-validation-pg >/dev/null 2>&1
	docker run -d --name avent-validation-pg \
		-e POSTGRES_PASSWORD=postgres \
		-e POSTGRES_USER=postgres \
		-e POSTGRES_DB=avent_erp \
		-p $(VALIDATION_PG_PORT):5432 \
		postgres:16-alpine
	@echo "waiting for postgres…"
	@for i in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15; do \
		docker exec avent-validation-pg pg_isready -U postgres >/dev/null 2>&1 && break; \
		sleep 1; \
	done
	migrate -path db/migrations -database "$(VALIDATION_DATABASE_URL)" up
	INTEGRATION=1 DATABASE_URL_TEST="$(VALIDATION_DATABASE_URL)" \
		go test ./tests/validation/ -count=1 -timeout 180s -v
	docker rm -f avent-validation-pg >/dev/null 2>&1

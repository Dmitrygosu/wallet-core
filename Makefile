APP_NAME := wallet-core
BUILD_DIR := bin
TEST_DATABASE_URL ?= postgres://wallet_user:wallet_password@localhost:5433/wallet_test?sslmode=disable

.PHONY: all build run test test-integration lint docker-up docker-down token

all: build

build:
	go build -trimpath -o $(BUILD_DIR)/$(APP_NAME) ./cmd/wallet-core

run:
	go run ./cmd/wallet-core

# Unit tests; integration tests skip themselves without TEST_DATABASE_URL.
test:
	go test -race ./...

# Unit and integration tests against a throwaway Postgres (docker compose profile "test").
test-integration:
	docker compose --profile test up -d --wait postgres-test
	TEST_DATABASE_URL="$(TEST_DATABASE_URL)" go test -race -count=1 ./...

lint:
	golangci-lint run

docker-up:
	docker compose up -d --build

docker-down:
	docker compose down

# Prints a bearer token for local requests, e.g. `make token OWNER=<uuid>`.
token:
	@JWT_SECRET=$${JWT_SECRET:-local-dev-only-secret-change-me-0123456789} go run ./cmd/devtoken -owner "$(OWNER)"

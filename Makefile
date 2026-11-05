APP_NAME := wallet-core
BUILD_DIR := bin
MAIN_FILE := cmd/wallet-core/main.go

.PHONY: all build run test clean docker-up docker-down

all: build

build:
	@echo "Building $(APP_NAME)..."
	go build -o $(BUILD_DIR)/$(APP_NAME) $(MAIN_FILE)

run:
	@echo "Running $(APP_NAME)..."
	go run $(MAIN_FILE)

test:
	@echo "Running tests..."
	go test -v ./...

docker-up:
	@echo "Starting services..."
	docker-compose up -d

docker-down:
	@echo "Stopping services..."
	docker-compose down

lint:
	@echo "Running linter..."
	golangci-lint run

# Prints a bearer token for local requests, e.g. `make token OWNER=<uuid>`.
token:
	@JWT_SECRET=$${JWT_SECRET:-local-dev-only-secret-change-me-0123456789} go run ./cmd/devtoken -owner "$(OWNER)"

.PHONY: help dev run build test test-cover cover vet fmt lint deps wire tidy clean \
	migrate\:up migrate\:down migrate\:reset migrate\:force \
	migrate-up migrate-down migrate-reset migrate-force \
	server\:migrate\:up server\:migrate\:down server\:migrate\:reset server\:migrate\:force \
	server-migrate-up server-migrate-down server-migrate-reset server-migrate-force \
	proto\:update proto-update docker\:build docker-build docker\:run docker-run

STEPS ?= 1
VERSION ?=
APP_NAME ?= koda-api-server
BIN_DIR ?= bin
BINARY ?= $(BIN_DIR)/server
IMAGE ?= $(APP_NAME)
TAG ?= latest
DOCKER_RUN_ARGS ?=
HTTP_PORT ?= 8080
GRPC_PORT ?= 50051

# Private Go modules (github.com/kodahq-cloud/proto). Commands that resolve
# modules fetch these directly from GitHub and skip the public checksum DB.
PRIVATE_MODULES ?= github.com/kodahq-cloud
GO_PRIVATE_ENV = GOPRIVATE=$(PRIVATE_MODULES) GONOPROXY=$(PRIVATE_MODULES) GONOSUMDB=$(PRIVATE_MODULES)
PROTO_MODULE ?= github.com/kodahq-cloud/proto
PROTO_VERSION ?= latest

# Default target
all: help

help:
	@echo "Available commands:"
	@echo "  make dev                 - Run server with live reload (air)"
	@echo "  make run                 - Run server once (go run ./cmd/api)"
	@echo "  make build               - Build server binary to $(BINARY)"
	@echo "  make test                - Run all tests"
	@echo "  make test-cover          - Run tests with coverage report (coverage.out)"
	@echo "  make vet                 - Run go vet"
	@echo "  make fmt                 - Format code (gofmt)"
	@echo "  make lint                - Run golangci-lint"
	@echo "  make deps                - Download Go modules"
	@echo "  make tidy                - Run go mod tidy"
	@echo "  make wire                - Generate dependency injection (Google Wire)"
	@echo "  make proto:update        - Update $(PROTO_MODULE) (default: latest, e.g. PROTO_VERSION=v0.1.0)"
	@echo "  make migrate:up          - Run PostgreSQL migrations up"
	@echo "  make migrate:down        - Rollback PostgreSQL migrations (default: STEPS=1, e.g. STEPS=2)"
	@echo "  make migrate:reset       - Reset PostgreSQL migrations (rollback all and re-run up)"
	@echo "  make migrate:force       - Force PostgreSQL migration version (e.g. VERSION=1)"
	@echo "  make docker:build        - Build Docker image $(IMAGE):$(TAG) (needs GITHUB_TOKEN or gh auth)"
	@echo "  make docker:run          - Run Docker image (ports $(HTTP_PORT), $(GRPC_PORT); extra flags via DOCKER_RUN_ARGS)"
	@echo "  make clean               - Remove temporary build files"
	@echo ""
	@echo "Private module access: run 'gh auth setup-git' once so git can fetch $(PRIVATE_MODULES)/*"

## Development
dev:
	@echo "Starting server with Air..."
	@air

run:
	@echo "Running server..."
	@go run ./cmd/api

## Build
build:
	@echo "Building server binary..."
	@mkdir -p $(BIN_DIR)
	@go build -o $(BINARY) ./cmd/api
	@echo "Binary saved to $(BINARY)"

## Quality
test:
	@echo "Running tests..."
	@go test ./...

test-cover:
	@echo "Running tests with coverage..."
	@go test -coverprofile=coverage.out ./...
	@go tool cover -func=coverage.out | tail -n 1

cover: test-cover

vet:
	@echo "Running go vet..."
	@go vet ./...

fmt:
	@echo "Formatting code..."
	@go fmt ./...

lint:
	@echo "Running golangci-lint..."
	@golangci-lint run ./...

## Database Migrations
migrate\:up:
	@echo "Running server migrations (up)..."
	@go run ./cmd/migrate up

migrate\:down:
	@echo "Running server migrations (down, steps=$(STEPS))..."
	@go run ./cmd/migrate -steps=$(STEPS) down

migrate\:reset:
	@echo "Resetting server migrations (down all -> up)..."
	@go run ./cmd/migrate reset

migrate\:force:
	@echo "Forcing server migration version to $(VERSION)..."
	@go run ./cmd/migrate -version=$(VERSION) force

# Aliases with hyphens & server: prefix
migrate-up: migrate\:up
migrate-down: migrate\:down
migrate-reset: migrate\:reset
migrate-force: migrate\:force
server\:migrate\:up: migrate\:up
server\:migrate\:down: migrate\:down
server\:migrate\:reset: migrate\:reset
server\:migrate\:force: migrate\:force
server-migrate-up: migrate\:up
server-migrate-down: migrate\:down
server-migrate-reset: migrate\:reset
server-migrate-force: migrate\:force

## Code Generation & Dependencies
deps:
	@echo "Downloading Go modules..."
	@$(GO_PRIVATE_ENV) go mod download

tidy:
	@echo "Tidying Go dependencies..."
	@$(GO_PRIVATE_ENV) go mod tidy

wire:
	@echo "Running wire..."
	@cd cmd/api && wire

proto\:update:
	@echo "Updating $(PROTO_MODULE)@$(PROTO_VERSION)..."
	@$(GO_PRIVATE_ENV) go get $(PROTO_MODULE)@$(PROTO_VERSION)
	@$(GO_PRIVATE_ENV) go mod tidy

proto-update: proto\:update

## Docker
# The GitHub token is only needed to fetch the private proto module. It is
# passed as a BuildKit secret and never stored in the image.
docker\:build: export GITHUB_TOKEN ?= $(shell gh auth token 2>/dev/null)
docker\:build:
	@if [ -z "$$GITHUB_TOKEN" ]; then \
		echo "GITHUB_TOKEN is empty. Export GITHUB_TOKEN or log in with 'gh auth login'."; \
		exit 1; \
	fi
	@echo "Building Docker image $(IMAGE):$(TAG)..."
	@DOCKER_BUILDKIT=1 docker build --secret id=github_token,env=GITHUB_TOKEN -t $(IMAGE):$(TAG) .

docker-build: docker\:build

docker\:run:
	@echo "Running Docker image $(IMAGE):$(TAG)..."
	@docker run --rm -p $(HTTP_PORT):8080 -p $(GRPC_PORT):50051 $(DOCKER_RUN_ARGS) $(IMAGE):$(TAG)

docker-run: docker\:run

## Cleanup
clean:
	@echo "Cleaning temporary files..."
	@rm -rf $(BIN_DIR) tmp build-errors.log coverage.out

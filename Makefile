.PHONY: all proto build test lint clean dev up down

# === Variables ===
GO ?= go
PYTHON ?= python3
PROTOC ?= protoc
PROTO_DIR ?= proto
GO_OUT_DIR ?= gen/go

# === Default ===
all: proto build

# === Protocol Buffers ===
proto:
	@mkdir -p $(GO_OUT_DIR)
	$(PROTOC) --proto_path=$(PROTO_DIR) \
		--go_out=$(GO_OUT_DIR) --go_opt=paths=source_relative \
		--go-grpc_out=$(GO_OUT_DIR) --go-grpc_opt=paths=source_relative \
		$(PROTO_DIR)/**/*.proto

# === Go ===
build:
	$(GO) build ./...

test:
	$(GO) test -v -race -count=1 ./...

lint:
	golangci-lint run ./...

# === Python ===
py-install:
	cd py && pip install -e ".[dev]"

py-test:
	cd py && pytest -v

py-lint:
	cd py && ruff check .

# === Docker Development Environment ===
dev-up:
	docker compose -f deploy/docker-compose.yml up -d

dev-down:
	docker compose -f deploy/docker-compose.yml down -v

dev-logs:
	docker compose -f deploy/docker-compose.yml logs -f

# === Database ===
db-migrate:
	$(GO) run cmd/migrate/main.go

db-reset:
	docker compose -f deploy/docker-compose.yml down -v
	docker compose -f deploy/docker-compose.yml up -d
	@sleep 3
	$(GO) run cmd/migrate/main.go

# === Development ===
dev: dev-up db-migrate

# === E2E Test ===
e2e-test:
	@echo "Running E2E tests (requires running server)..."
	@bash deploy/e2e_test.sh

# === Clean ===
clean:
	rm -rf $(GO_OUT_DIR)
	rm -rf bin/

# === Tools ===
tools:
	$(GO) install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
	$(GO) install google.golang.org/protobuf/cmd/protoc-gen-go@latest
	$(GO) install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
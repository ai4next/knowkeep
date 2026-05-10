# ============================================================
# Stage 1: Build Go services
# ============================================================
FROM golang:1.23-alpine AS go-builder

RUN apk add --no-cache git ca-certificates

WORKDIR /src

# Cache dependencies first (layer reuse)
COPY go.mod go.sum ./
RUN go mod download

# Copy source and build
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY proto/ ./proto/

RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -ldflags="-s -w" -o /bin/api-gateway ./cmd/api-gateway

RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -ldflags="-s -w" -o /bin/migrate ./cmd/migrate

# ============================================================
# Stage 2: Python AI environment
# ============================================================
FROM python:3.12-slim AS py-builder

RUN pip install --no-cache-dir poetry

WORKDIR /py
COPY py/pyproject.toml py/README.md ./
COPY py/knowkeep/ ./knowkeep/

RUN poetry build --format wheel

# ============================================================
# Stage 3: Runtime image for api-gateway
# ============================================================
FROM alpine:3.20 AS api-gateway

RUN apk add --no-cache ca-certificates tzdata

COPY --from=go-builder /bin/api-gateway /app/api-gateway
COPY --from=go-builder /bin/migrate /app/migrate
COPY migrations/ /app/migrations/

EXPOSE 8080

ENTRYPOINT ["/app/api-gateway"]

# ============================================================
# Stage 4: Runtime image for migration job
# ============================================================
FROM alpine:3.20 AS migrate-job

RUN apk add --no-cache ca-certificates

COPY --from=go-builder /bin/migrate /app/migrate
COPY migrations/ /app/migrations/

ENTRYPOINT ["/app/migrate"]

# ============================================================
# Stage 5: Runtime image for Python AI worker
# ============================================================
FROM python:3.12-slim AS ai-worker

RUN pip install --no-cache-dir uv

WORKDIR /app
COPY --from=py-builder /py/dist/*.whl /app/
RUN uv pip install --system *.whl

COPY py/entrypoint.sh /app/entrypoint.sh
RUN chmod +x /app/entrypoint.sh

ENTRYPOINT ["/app/entrypoint.sh"]
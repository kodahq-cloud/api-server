# syntax=docker/dockerfile:1

# Step 1: Build stage
FROM golang:1.26-alpine AS builder

# Install build dependencies
RUN apk add --no-cache git ca-certificates tzdata

# github.com/kodahq-cloud/* modules (e.g. proto) are private: fetch them
# directly from GitHub and skip the public checksum database.
ENV GOPRIVATE=github.com/kodahq-cloud

WORKDIR /workspace

# Download dependencies. The GitHub token is passed as a BuildKit secret
# (see `make docker:build`) and only lives in this RUN's environment, so it
# is never written to an image layer.
COPY go.mod go.sum ./
RUN --mount=type=secret,id=github_token \
    if [ -s /run/secrets/github_token ]; then \
        TOKEN="$(tr -d '\r\n' < /run/secrets/github_token)"; \
        export GIT_CONFIG_COUNT=1 \
            GIT_CONFIG_KEY_0="url.https://x-access-token:${TOKEN}@github.com/.insteadOf" \
            GIT_CONFIG_VALUE_0="https://github.com/"; \
    else \
        echo "WARNING: github_token build secret is empty; private Go modules will fail to authenticate"; \
    fi; \
    go mod download

# Copy source code
COPY . .

# Ensure .env exists so runtime COPY succeeds
RUN touch /workspace/.env

# Build static binary
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o /out/server ./cmd/api

# Step 2: Final runtime image
FROM alpine:3.21

# Install runtime dependencies (certificates for TLS/HTTPS & timezone data)
RUN apk --no-cache add ca-certificates tzdata

# Create non-root user for security
RUN adduser -D -g '' appuser

WORKDIR /app

# Copy binary, email templates (looked up from ./email at runtime) and .env
COPY --from=builder /out/server /app/server
COPY --from=builder /workspace/email /app/email
COPY --from=builder --chown=appuser:appuser /workspace/.env /app/.env

# Use non-root user
USER appuser

# Soft memory limit for Go GC (override via container env to ~80-90% of RAM limit)
ENV GOMEMLIMIT=512MiB

# Expose HTTP (8080) and gRPC (50051) ports
EXPOSE 8080 50051

# Run the server binary
ENTRYPOINT ["/app/server"]

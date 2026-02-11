# Multi-stage build for small image
FROM golang:1.24-alpine AS builder

WORKDIR /app

# Install build dependencies (git for version info)
RUN apk add --no-cache git

# Copy go mod files first for caching
COPY go.mod go.sum ./
# Use GOTOOLCHAIN=auto to allow Go to download required toolchain
RUN GOTOOLCHAIN=auto go mod download

# Copy source and build
COPY . .

# Build server with version info
RUN GOTOOLCHAIN=auto CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s -X main.Version=$(git describe --tags --always 2>/dev/null || echo 'dev')" -o /pm-server ./cmd/server

# Build CLI
RUN GOTOOLCHAIN=auto CGO_ENABLED=0 GOOS=linux go build -o /pmctl ./cmd/pmctl

# Final stage - minimal image
FROM alpine:3.19

RUN apk --no-cache add ca-certificates tzdata

WORKDIR /app

COPY --from=builder /pm-server /app/pm-server
COPY --from=builder /pmctl /app/pmctl

# Create non-root user
RUN adduser -D -u 1000 pmuser
USER pmuser

EXPOSE 8080

ENTRYPOINT ["/app/pm-server"]
CMD ["--config", "/app/config"]

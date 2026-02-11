.PHONY: build test bench lint docker run clean help

VERSION := $(shell git describe --tags --always 2>/dev/null || echo "dev")
BUILD_TIME := $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")
LDFLAGS := -ldflags "-X main.Version=$(VERSION) -X main.BuildTime=$(BUILD_TIME)"

## Build targets
build:                    ## Build server and CLI binaries
	@mkdir -p bin
	go build $(LDFLAGS) -o bin/pm-server ./cmd/server
	go build -o bin/pmctl ./cmd/pmctl

build-linux:              ## Build for Linux (for Docker)
	@mkdir -p bin
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build $(LDFLAGS) -o bin/pm-server-linux ./cmd/server

## Test targets
test:                     ## Run unit tests
	go test -v -race ./...

test-coverage:            ## Run tests with coverage report
	go test -v -race -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html

test-integration:         ## Run integration tests (requires running services)
	go test -v -tags=integration ./...

bench:                    ## Run benchmarks
	go test -bench=. -benchmem ./pkg/...

## Lint targets
lint:                     ## Run linter
	golangci-lint run

fmt:                      ## Format code
	go fmt ./...

vet:                      ## Run go vet
	go vet ./...

## Docker targets (separate containers)
docker-build:             ## Build Docker image (server only)
	docker build -t permissionmongo/server:$(VERSION) -f docker/Dockerfile .
	docker tag permissionmongo/server:$(VERSION) permissionmongo/server:latest

docker-push:              ## Push Docker image
	docker push permissionmongo/server:$(VERSION)
	docker push permissionmongo/server:latest

docker-up:                ## Start all services (3 containers: server + mongo + redis)
	docker-compose -f docker/docker-compose.yaml up -d

docker-down:              ## Stop all services
	docker-compose -f docker/docker-compose.yaml down

docker-logs:              ## View service logs
	docker-compose -f docker/docker-compose.yaml logs -f

## Docker All-in-One targets (single container with MongoDB + Redis + Server)
docker-allinone:          ## Build all-in-one Docker image (MongoDB + Redis + Server)
	docker build -t permissionmongo/allinone:$(VERSION) -f docker/Dockerfile.compact .
	docker tag permissionmongo/allinone:$(VERSION) permissionmongo/allinone:latest

docker-allinone-run:      ## Run all-in-one container
	docker run -d --name permission-mongo \
		-p 8080:8080 -p 27017:27017 -p 6379:6379 \
		-v pm_mongo_data:/data/db \
		-v pm_redis_data:/data/redis \
		-v $(PWD)/config:/app/config:ro \
		permissionmongo/allinone:latest

docker-allinone-stop:     ## Stop and remove all-in-one container
	docker stop permission-mongo 2>/dev/null || true
	docker rm permission-mongo 2>/dev/null || true

docker-allinone-logs:     ## View all-in-one container logs
	docker logs -f permission-mongo

docker-allinone-up:       ## Start all-in-one with Docker Compose
	docker-compose -f docker/docker-compose.allinone.yaml up -d

docker-allinone-down:     ## Stop all-in-one Docker Compose
	docker-compose -f docker/docker-compose.allinone.yaml down

## Development targets
run:                      ## Run server locally
	go run ./cmd/server --config ./config

run-dev:                  ## Run server with hot reload (requires air)
	air

deps:                     ## Download dependencies
	go mod download
	go mod tidy

generate:                 ## Run code generators
	go generate ./...

## Cleanup
clean:                    ## Remove build artifacts
	rm -rf bin/
	rm -f coverage.out coverage.html

## Help
help:                     ## Show this help message
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-20s\033[0m %s\n", $$1, $$2}'

.DEFAULT_GOAL := help

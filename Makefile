.PHONY: help fmt vet lint test build docker

BINARY ?= healthchecker
IMAGE  ?= k8s-cluster-health-checker:dev

help: ## Show available targets
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-10s %s\n", $$1, $$2}'

fmt: ## Format Go code
	gofmt -w .

vet: ## Run go vet
	go vet ./...

lint: ## Run golangci-lint
	golangci-lint run

test: ## Run unit tests
	go test -race ./...

build: ## Build the binary into ./bin
	go build -o bin/$(BINARY) ./cmd/...

docker: ## Build the container image
	docker build -t $(IMAGE) -f deployments/Dockerfile .

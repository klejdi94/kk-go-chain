.PHONY: help build test clean install lint fmt vet deps dev run examples docker release

APP_NAME := kkgochain
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
BUILD_TIME := $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")
GIT_COMMIT := $(shell git rev-parse --short HEAD 2>/dev/null || echo "unknown")

LDFLAGS := -ldflags "-X main.version=$(VERSION) -X main.buildTime=$(BUILD_TIME) -X main.gitCommit=$(GIT_COMMIT)"

GO_FILES := $(shell find . -type f -name '*.go' -not -path "./vendor/*")
PACKAGES := $(shell go list ./... | grep -v /vendor/)

help: ## Show this help message
	@echo "KKGoChain - AI Orchestration Framework"
	@echo "Usage: make [target]"
	@echo ""
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z_-]+:.*?## / {printf "  %-15s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

build: ## Build the CLI application
	@echo "Building $(APP_NAME)..."
	@go build $(LDFLAGS) -o bin/$(APP_NAME) cmd/cli/main.go
	@echo "Built bin/$(APP_NAME)"

build-all: ## Build for multiple platforms
	@echo "Building for multiple platforms..."
	@mkdir -p dist
	@GOOS=linux GOARCH=amd64 go build $(LDFLAGS) -o dist/$(APP_NAME)-linux-amd64 cmd/cli/main.go
	@GOOS=darwin GOARCH=amd64 go build $(LDFLAGS) -o dist/$(APP_NAME)-darwin-amd64 cmd/cli/main.go
	@GOOS=darwin GOARCH=arm64 go build $(LDFLAGS) -o dist/$(APP_NAME)-darwin-arm64 cmd/cli/main.go
	@GOOS=windows GOARCH=amd64 go build $(LDFLAGS) -o dist/$(APP_NAME)-windows-amd64.exe cmd/cli/main.go
	@echo "Built all platforms in dist/"

test: ## Run tests
	@echo "Running tests..."
	@go test -v -race -coverprofile=coverage.out ./...
	@go tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report: coverage.html"

test-short: ## Run short tests
	@go test -short ./...

test-integration: ## Run integration tests
	@go test -tags=integration ./...

bench: ## Run benchmarks
	@go test -bench=. -benchmem ./...

clean: ## Clean build artifacts
	@echo "Cleaning..."
	@rm -rf bin/ dist/ coverage.out coverage.html
	@go clean -cache -testcache -modcache

install: build ## Install the CLI globally
	@echo "Installing $(APP_NAME)..."
	@cp bin/$(APP_NAME) $(GOPATH)/bin/$(APP_NAME)
	@echo "Installed to $(GOPATH)/bin/$(APP_NAME)"

deps: ## Download dependencies
	@echo "Downloading dependencies..."
	@go mod download
	@go mod tidy

deps-update: ## Update dependencies
	@echo "Updating dependencies..."
	@go get -u ./...
	@go mod tidy

lint: ## Run linters
	@echo "Running linters..."
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run ./...; \
	else \
		echo "golangci-lint not installed. Install with: go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest"; \
	fi

fmt: ## Format code
	@echo "Formatting code..."
	@gofmt -s -w $(GO_FILES)
	@goimports -w $(GO_FILES) 2>/dev/null || echo "goimports not found, install with: go install golang.org/x/tools/cmd/goimports@latest"

vet: ## Run go vet
	@echo "Running go vet..."
	@go vet ./...

check: fmt vet lint test ## Run all checks

dev: ## Start development environment
	@echo "Starting development environment..."
	@go run cmd/cli/main.go --help

run: build ## Run the CLI
	@./bin/$(APP_NAME)

examples: build ## Run examples
	@echo "Running examples..."
	@cd examples && ../bin/$(APP_NAME) init
	@cd examples && go run main.go

docker-build: ## Build Docker image
	@echo "Building Docker image..."
	@docker build -t $(APP_NAME):$(VERSION) .
	@docker tag $(APP_NAME):$(VERSION) $(APP_NAME):latest

docker-run: docker-build ## Run Docker container
	@docker run --rm -it $(APP_NAME):latest

docker-push: docker-build ## Push Docker image
	@docker push $(APP_NAME):$(VERSION)
	@docker push $(APP_NAME):latest

release: clean build-all ## Create release artifacts
	@echo "Creating release $(VERSION)..."
	@mkdir -p release
	@cd dist && tar -czf ../release/$(APP_NAME)-$(VERSION)-linux-amd64.tar.gz $(APP_NAME)-linux-amd64
	@cd dist && tar -czf ../release/$(APP_NAME)-$(VERSION)-darwin-amd64.tar.gz $(APP_NAME)-darwin-amd64
	@cd dist && tar -czf ../release/$(APP_NAME)-$(VERSION)-darwin-arm64.tar.gz $(APP_NAME)-darwin-arm64
	@cd dist && zip ../release/$(APP_NAME)-$(VERSION)-windows-amd64.zip $(APP_NAME)-windows-amd64.exe
	@echo "Release artifacts created in release/"

generate: ## Generate code
	@echo "Generating code..."
	@go generate ./...

mock: ## Generate mocks
	@echo "Generating mocks..."
	@if command -v mockgen >/dev/null 2>&1; then \
		mockgen -source=pkg/llms/interfaces.go -destination=pkg/llms/mocks/llm_mock.go; \
		mockgen -source=pkg/embeddings/interfaces.go -destination=pkg/embeddings/mocks/embedder_mock.go; \
		mockgen -source=pkg/vectorstores/interfaces.go -destination=pkg/vectorstores/mocks/vectorstore_mock.go; \
	else \
		echo "mockgen not installed. Install with: go install github.com/golang/mock/mockgen@latest"; \
	fi

proto: ## Generate protobuf code
	@echo "Generating protobuf code..."
	@if command -v protoc >/dev/null 2>&1; then \
		protoc --go_out=. --go_opt=paths=source_relative proto/*.proto; \
	else \
		echo "protoc not installed"; \
	fi

docs: ## Generate documentation
	@echo "Generating documentation..."
	@if command -v godoc >/dev/null 2>&1; then \
		echo "Documentation server: http://localhost:6060/pkg/github.com/klejdi94/kk-go-chain/"; \
		godoc -http=:6060; \
	else \
		echo "godoc not installed. Install with: go install golang.org/x/tools/cmd/godoc@latest"; \
	fi

security: ## Run security checks
	@echo "Running security checks..."
	@if command -v gosec >/dev/null 2>&1; then \
		gosec ./...; \
	else \
		echo "gosec not installed. Install with: go install github.com/securecodewarrior/gosec/v2/cmd/gosec@latest"; \
	fi

tools: ## Install development tools
	@echo "Installing development tools..."
	@go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
	@go install golang.org/x/tools/cmd/goimports@latest
	@go install github.com/golang/mock/mockgen@latest
	@go install golang.org/x/tools/cmd/godoc@latest
	@go install github.com/securecodewarrior/gosec/v2/cmd/gosec@latest

setup: tools deps ## Setup development environment
	@echo "Development environment setup complete!"

ci: deps check test ## Run CI pipeline
	@echo "CI pipeline completed successfully!"

local-registry: ## Start local Docker registry
	@docker run -d -p 5000:5000 --name registry registry:2

stop-registry: ## Stop local Docker registry
	@docker stop registry && docker rm registry

env-check: ## Check environment variables
	@echo "Checking environment variables..."
	@echo "OPENAI_API_KEY: $${OPENAI_API_KEY:+SET}"
	@echo "ANTHROPIC_API_KEY: $${ANTHROPIC_API_KEY:+SET}"
	@echo "GOOGLE_API_KEY: $${GOOGLE_API_KEY:+SET}"
	@echo "WEAVIATE_URL: $${WEAVIATE_URL:-NOT SET}"

config-example: ## Create example configuration
	@echo "Creating example configuration..."
	@./bin/$(APP_NAME) init

serve: build ## Start HTTP server (if implemented)
	@echo "Starting HTTP server..."
	@./bin/$(APP_NAME) serve --port 8080

watch: ## Watch for changes and rebuild
	@echo "Watching for changes..."
	@if command -v fswatch >/dev/null 2>&1; then \
		fswatch -o . -e ".*" -i "\\.go$$" | xargs -n1 -I{} make build; \
	elif command -v inotifywait >/dev/null 2>&1; then \
		while inotifywait -r -e modify,create,delete --include=".*\.go$$" .; do make build; done; \
	else \
		echo "Install fswatch (macOS) or inotify-tools (Linux) for file watching"; \
	fi

version: ## Show version information
	@echo "Version: $(VERSION)"
	@echo "Build Time: $(BUILD_TIME)"
	@echo "Git Commit: $(GIT_COMMIT)"

info: ## Show project information
	@echo "Project: KKGoChain"
	@echo "Repository: github.com/klejdi94/kk-go-chain"
	@echo "Go Version: $(shell go version)"
	@echo "Packages: $(shell echo $(PACKAGES) | wc -w)"
	@echo "Go Files: $(shell echo $(GO_FILES) | wc -w)"

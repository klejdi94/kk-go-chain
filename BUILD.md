# 🏗️ Build Instructions

## Prerequisites

- Go 1.22 or later
- Git

## Quick Start

### 1. Clone and Build

```bash
# Clone the repository
git clone https://github.com/klejdi94/kk-go-chain.git
cd kk-go-chain

# Setup development environment
make setup

# Build the CLI tool
make build

# Or build for all platforms
make build-all
```

### 2. Set Environment Variables

```bash
# Required for OpenAI integration
export OPENAI_API_KEY="your-openai-api-key"

# Optional for other providers
export ANTHROPIC_API_KEY="your-anthropic-api-key"
export WEAVIATE_URL="http://localhost:8080"
export WEAVIATE_API_KEY="your-weaviate-api-key"
```

### 3. Run Examples

```bash
# Run the comprehensive example
make examples

# Or use the CLI tool directly
make run
./bin/kkgochain init
./bin/kkgochain chat "Hello, world!"
```

## Development

### Project Structure

```
go-ai/
├── pkg/                    # Core framework packages
│   ├── llms/              # LLM providers
│   ├── embeddings/        # Embedding providers  
│   ├── vectorstores/      # Vector database integrations
│   ├── chains/            # Chain orchestration
│   ├── prompt/            # Prompt templates
│   ├── memory/            # Memory systems
│   ├── config/            # Configuration management
│   ├── metrics/           # KPI tracking
│   └── tracing/           # OpenTelemetry integration
├── cmd/                   # Command-line tools
│   └── cli/               # Main CLI application
├── examples/              # Example applications
├── docs/                  # Documentation
└── tests/                 # Test files
```

### Using the Makefile

The project includes a comprehensive Makefile with many useful commands:

```bash
# Show all available commands
make help

# Development workflow
make setup          # Setup development environment
make build          # Build the CLI
make test           # Run tests with coverage
make lint           # Run linters
make fmt            # Format code
make check          # Run all checks (fmt, vet, lint, test)

# Building
make build          # Build for current platform
make build-all      # Build for all platforms
make release        # Create release artifacts

# Testing
make test           # Run tests with coverage
make test-short     # Run short tests
make bench          # Run benchmarks
make test-integration # Run integration tests

# Development tools
make tools          # Install development tools
make mock           # Generate mocks
make docs           # Start documentation server
make watch          # Watch for changes and rebuild

# Docker
make docker-build   # Build Docker image
make docker-run     # Run Docker container

# Utilities
make clean          # Clean build artifacts
make env-check      # Check environment variables
make version        # Show version information
```

### Running Tests

```bash
# Run all tests with coverage
make test

# Run short tests only
make test-short

# Run benchmarks
make bench
```

### Adding New Providers

#### LLM Provider

1. Create new directory: `pkg/llms/newprovider/`
2. Implement the `llms.LLM` interface
3. Add configuration support in `pkg/config/`
4. Add tests

#### Embedding Provider

1. Create new directory: `pkg/embeddings/newprovider/`
2. Implement the `embeddings.Embedder` interface
3. Add configuration support
4. Add tests

#### Vector Store

1. Create new directory: `pkg/vectorstores/newprovider/`
2. Implement the `vectorstores.VectorStore` interface
3. Add configuration support
4. Add tests

### Code Style

- Follow standard Go conventions
- Use `gofmt` for formatting
- Add comprehensive documentation
- Include unit tests for all public functions
- Use meaningful variable and function names

### Dependencies

Current dependencies:
- `gopkg.in/yaml.v3` - YAML configuration parsing

To add new dependencies:
```bash
go get github.com/new/dependency
go mod tidy
```

## Deployment

### Docker

```dockerfile
FROM golang:1.22-alpine AS builder

WORKDIR /app
COPY . .
RUN go mod download
RUN go build -o go-ai-cli cmd/cli/main.go

FROM alpine:latest
RUN apk --no-cache add ca-certificates
WORKDIR /root/
COPY --from=builder /app/go-ai-cli .
CMD ["./go-ai-cli"]
```

### Binary Distribution

```bash
# Build for multiple platforms
GOOS=linux GOARCH=amd64 go build -o bin/go-ai-cli-linux-amd64 cmd/cli/main.go
GOOS=darwin GOARCH=amd64 go build -o bin/go-ai-cli-darwin-amd64 cmd/cli/main.go
GOOS=windows GOARCH=amd64 go build -o bin/go-ai-cli-windows-amd64.exe cmd/cli/main.go
```

## Configuration

### Environment Variables

| Variable | Description | Required |
|----------|-------------|----------|
| `OPENAI_API_KEY` | OpenAI API key | Yes (for OpenAI) |
| `ANTHROPIC_API_KEY` | Anthropic API key | No |
| `WEAVIATE_URL` | Weaviate instance URL | No |
| `WEAVIATE_API_KEY` | Weaviate API key | No |
| `CONFIG_FILE` | Path to config file | No |

### Configuration File

Create `config.yaml`:

```yaml
providers:
  openai:
    api_key: ${OPENAI_API_KEY}
    model: gpt-3.5-turbo
    temperature: 0.7

embeddings:
  openai:
    api_key: ${OPENAI_API_KEY}
    model: text-embedding-ada-002

vectorstores:
  weaviate:
    url: ${WEAVIATE_URL}
    api_key: ${WEAVIATE_API_KEY}

metrics:
  enabled: true
  buffer_size: 1000

memory:
  type: in-memory
  max_size: 1000
  ttl: 1h
```

## Troubleshooting

### Common Issues

1. **Missing API Keys**
   ```
   Error: No LLM provider configured
   Solution: Set OPENAI_API_KEY environment variable
   ```

2. **Import Path Issues**
   ```
   Error: package not found
   Solution: Run `go mod tidy` to resolve dependencies
   ```

3. **Vector Store Connection**
   ```
   Error: Failed to connect to Weaviate
   Solution: Ensure Weaviate is running and WEAVIATE_URL is correct
   ```

### Debug Mode

Enable verbose logging:
```bash
export GO_AI_DEBUG=true
./bin/go-ai-cli chat "test"
```

## Contributing

1. Fork the repository
2. Create a feature branch
3. Make your changes
4. Add tests
5. Run `go test ./...`
6. Run `go fmt ./...`
7. Submit a pull request

## Performance Optimization

### Recommended Settings

- Use connection pooling for HTTP clients
- Enable metrics collection for monitoring
- Configure appropriate timeouts
- Use streaming for long responses
- Implement caching for embeddings

### Benchmarking

```bash
# Run benchmarks
go test -bench=. ./...

# Profile memory usage
go test -memprofile=mem.prof ./...
go tool pprof mem.prof
```

## Security

- Never commit API keys to version control
- Use environment variables for sensitive data
- Implement rate limiting for production use
- Validate all user inputs
- Use HTTPS for all external connections

## License

This project is licensed under the MIT License. See LICENSE file for details.

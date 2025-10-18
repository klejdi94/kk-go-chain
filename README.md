# 🔗 KKGoChain

> ⚠️ **WORK IN PROGRESS** ⚠️  
> This repository is currently under active development and is not ready for production use.  
> APIs may change without notice. Please check back later for stable releases.

A production-grade, modular Go framework for AI orchestration — similar to LangChain, LlamaIndex, or Haystack. Built with idiomatic Go, clean architecture, and comprehensive observability.

## ✨ Features

- **🤖 Multiple LLM Providers**: OpenAI, Anthropic, Azure, Google, Ollama
- **🎨 Multi-Modal Support**: Images, audio, video, documents with automatic detection
- **🔢 Embedding Models**: OpenAI, HuggingFace, Instructor
- **🗄️ Vector Stores**: Weaviate, Pinecone, Milvus, Chroma
- **🔗 Chain Orchestration**: Sequential and parallel execution
- **🛠️ Tools & Function Calling**: HTTP, shell, file operations, JSON manipulation
- **📝 Prompt Templates**: Advanced templating with functions
- **💾 Memory Systems**: In-memory and vector-based storage
- **📊 KPI Tracking**: Automatic metrics collection and Prometheus export
- **🏥 Health Checks**: Provider monitoring with HTTP endpoints and alerting
- **⚙️ Dynamic Configuration**: YAML, JSON, and environment variables
- **🔍 Observability**: OpenTelemetry tracing integration
- **🧪 Comprehensive Testing**: Unit, integration, and benchmark tests
- **🛠️ CLI Tool**: Command-line interface for all operations

## 🚀 Quick Start

### Installation

```bash
go get github.com/klejdi94/kk-go-chain
```

### Basic Usage

```go
package main

import (
    "context"
    "log"

    "github.com/klejdi94/kk-go-chain/pkg/config"
    "github.com/klejdi94/kk-go-chain/pkg/llms/openai"
    "github.com/klejdi94/kk-go-chain/pkg/chains"
)

func main() {
    ctx := context.Background()

    // Load configuration
    cfg, err := config.LoadFromEnv()
    if err != nil {
        log.Fatal(err)
    }

    // Initialize OpenAI LLM
    llm := openai.New(openai.Config{
        APIKey: cfg.Providers["openai"].APIKey,
        Model:  cfg.Providers["openai"].Model,
    })
    defer llm.Close()

    // Generate response
    response, err := llm.Generate(ctx, "Explain quantum computing")
    if err != nil {
        log.Fatal(err)
    }

    log.Printf("Response: %s", response.Text)
    log.Printf("Tokens: %d", response.TokensUsed.TotalTokens)
}
```

## 📁 Project Structure

```
pkg/
├── llms/                 # LLM providers
│   ├── openai/
│   ├── anthropic/
│   ├── azure/
│   ├── google/
│   └── ollama/
├── embeddings/           # Embedding providers
│   ├── openai/
│   ├── huggingface/
│   └── instructor/
├── vectorstores/         # Vector database integrations
│   ├── weaviate/
│   ├── pinecone/
│   ├── milvus/
│   └── chroma/
├── chains/               # Chain orchestration
├── prompt/               # Prompt templates
├── memory/               # Memory systems
├── tools/                # External tools
├── config/               # Configuration management
├── metrics/              # KPI tracking
└── tracing/              # OpenTelemetry integration
```

## ⚙️ Configuration

### YAML Configuration

```yaml
providers:
  openai:
    api_key: ${OPENAI_API_KEY}
    model: gpt-3.5-turbo
    temperature: 0.7
    timeout: 30s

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
  prometheus_enabled: true
  prometheus_port: 9090

memory:
  type: in-memory
  max_size: 1000
  ttl: 1h
```

### Environment Variables

```bash
export OPENAI_API_KEY=your_openai_key
export ANTHROPIC_API_KEY=your_anthropic_key
export WEAVIATE_URL=http://localhost:8080
export WEAVIATE_API_KEY=your_weaviate_key
```

## 🔗 Chain Orchestration

### Sequential Chains

```go
// Create sequential chain
chain := chains.NewSequentialChain([]llms.LLM{llm1, llm2})

// Run chain
result, err := chain.Run(ctx, "Analyze this data and provide insights")
```

### Parallel Chains

```go
// Create parallel chain
chain := chains.NewParallelChain([]llms.LLM{llm1, llm2, llm3})

// Run chain
result, err := chain.Run(ctx, "Generate three different summaries")
```

### Chain Builder

```go
chain := chains.NewChainBuilder().
    AddLLM(openaiLLM).
    AddLLM(anthropicLLM).
    WithTimeout(30 * time.Second).
    WithRetries(3, time.Second).
    WithMetrics(metricsCollector).
    BuildSequential()
```

## 📝 Prompt Templates

```go
// Create template
tmpl, err := prompt.New("Summarize this {{.Type}}: {{.Content}}")

// Render with data
output, err := tmpl.Render(map[string]any{
    "Type":    "article",
    "Content": "Long article text...",
})

// Advanced template with functions
tmpl, err := prompt.NewWithConfig(prompt.TemplateConfig{
    Content: "{{.Text | upper | truncate 100}}",
    Functions: template.FuncMap{
        "custom": func(s string) string { return "custom: " + s },
    },
})
```

## 🔢 Embeddings & Vector Search

```go
// Generate embeddings
embedder := openai.New(openai.Config{APIKey: apiKey})
result, err := embedder.Embed(ctx, []string{"text1", "text2"})

// Store in vector database
vectorStore := weaviate.New(weaviate.Config{URL: url})
documents := []vectorstores.Document{
    {ID: "1", Content: "text1", Vector: result.Embeddings[0]},
}
err = vectorStore.Upsert(ctx, documents)

// Search similar documents
queryVector, _ := embedder.EmbedSingle(ctx, "search query")
searchResult, err := vectorStore.Query(ctx, queryVector, 
    vectorstores.WithTopK(5))
```

## 💾 Memory Systems

### In-Memory Storage

```go
memory := memory.NewInMemoryStorage(embedder, memory.InMemoryConfig{
    MaxSize:             1000,
    TTL:                 time.Hour,
    SimilarityThreshold: 0.8,
})

// Store memory
err := memory.Store(ctx, "User prefers concise answers", metadata)

// Retrieve relevant memories
memories, err := memory.Retrieve(ctx, "user preferences", 5)
```

### Vector-Based Memory

```go
memory := memory.NewVectorMemory(memory.VectorMemoryConfig{
    VectorStore:         vectorStore,
    Embedder:           embedder,
    SimilarityThreshold: 0.8,
})
```

## 📊 Metrics & Monitoring

```go
// Initialize metrics collector
collector := metrics.NewInMemoryCollector(metrics.DefaultMetricsConfig())

// Metrics are automatically collected for:
// - LLM calls (latency, tokens, errors)
// - Embedding operations
// - Vector store queries
// - Chain executions

// Get aggregated metrics
aggregated, err := collector.GetAggregatedMetrics(ctx, time.Hour)

// Export as Prometheus format
prometheusData, err := collector.ExportPrometheus()

// Export as JSON
jsonData, err := collector.ExportJSON()
```

## 🛠️ CLI Tool

### Installation

```bash
go build -o go-ai-cli cmd/cli/main.go
```

### Usage

```bash
# Initialize project
go-ai-cli init

# Chat with LLM
go-ai-cli chat "Explain machine learning"

# Generate embeddings
go-ai-cli embed "Sample text for embedding"

# Run chains
go-ai-cli chain sequential "Analyze and summarize this data"
go-ai-cli chain parallel "Generate multiple perspectives"

# Memory operations
go-ai-cli memory store "User likes technical details"
go-ai-cli memory retrieve "user preferences"
go-ai-cli memory list
go-ai-cli memory clear

# View metrics
go-ai-cli metrics
go-ai-cli metrics json

# Show configuration
go-ai-cli config
```

## 🔍 RAG (Retrieval-Augmented Generation) Example

```go
// 1. Store knowledge in vector database
knowledge := []string{
    "Go is a programming language developed by Google",
    "Go has excellent concurrency support",
    "Go compiles to native machine code",
}

for i, text := range knowledge {
    embedding, _ := embedder.EmbedSingle(ctx, text)
    doc := vectorstores.Document{
        ID: fmt.Sprintf("kb_%d", i),
        Content: text,
        Vector: embedding,
    }
    vectorStore.Upsert(ctx, []vectorstores.Document{doc})
}

// 2. Query for relevant context
query := "What are Go's advantages?"
queryEmbedding, _ := embedder.EmbedSingle(ctx, query)
searchResult, _ := vectorStore.Query(ctx, queryEmbedding, 
    vectorstores.WithTopK(3))

// 3. Build context-aware prompt
context := "Based on the following information:\n"
for _, doc := range searchResult.Results {
    context += fmt.Sprintf("- %s\n", doc.Content)
}

ragPrompt := fmt.Sprintf("%s\nQuestion: %s\nAnswer:", context, query)

// 4. Generate response
response, _ := llm.Generate(ctx, ragPrompt)
```

### Health Monitoring

```go
package main

import (
    "context"
    "log"
    "time"
    
    "github.com/klejdi94/kk-go-chain/pkg/health"
    "github.com/klejdi94/kk-go-chain/pkg/llms/openai"
)

func main() {
    ctx := context.Background()
    
    // Create health checker
    checker := health.NewHealthChecker(health.DefaultCheckConfig())
    
    // Register various health checks
    httpCheck := health.NewHTTPHealthCheck("api", "https://api.example.com/health")
    checker.RegisterCheck(httpCheck)
    
    // LLM health check
    llm, _ := openai.NewClient("your-api-key")
    llmCheck := health.NewLLMHealthCheck("openai", llm, health.DefaultCheckConfig())
    checker.RegisterCheck(llmCheck)
    
    // Database health check
    dbCheck := health.NewDatabaseHealthCheck("postgres", func(ctx context.Context) error {
        // Your database ping logic
        return nil
    })
    checker.RegisterCheck(dbCheck)
    
    // Get health report
    report := checker.GetReport(ctx)
    log.Printf("Overall health: %s", report.Status)
    log.Printf("Healthy checks: %d/%d", report.Summary.Healthy, report.Summary.Total)
    
    // Start health monitoring with alerts
    monitor := health.NewMonitor(checker, health.DefaultMonitorConfig())
    monitor.AddListener(health.NewLoggingListener())
    
    go monitor.Start(ctx)
    
    // Start health HTTP server
    server := health.NewHealthServer(checker, health.DefaultServerConfig())
    go server.Start(ctx)
    
    // Health endpoints available at:
    // GET /health        - Overall status
    // GET /health/live   - Liveness probe  
    // GET /health/ready  - Readiness probe
    // GET /health/report - Detailed report
}
```

### Multi-Modal Processing

```go
package main

import (
    "context"
    "fmt"
    
    "github.com/klejdi94/kk-go-chain/pkg/multimodal"
)

func main() {
    ctx := context.Background()
    
    // Initialize components
    detector := multimodal.NewDefaultContentDetector()
    storage := multimodal.NewInMemoryStorage(100 * 1024 * 1024) // 100MB
    processor := multimodal.NewDefaultProcessor(multimodal.ProcessorConfig{})
    
    // Create multi-modal content
    imageContent := &multimodal.MediaContent{
        Type:     multimodal.MediaTypeImage,
        Format:   multimodal.FormatJPEG,
        Data:     imageData, // Your image bytes
        Filename: "photo.jpg",
    }
    
    // Process content
    result, _ := processor.Process(ctx, imageContent, &multimodal.ProcessingOptions{
        Extract: &multimodal.ExtractionOptions{
            ExtractText: true, // OCR
        },
    })
    
    // Create multi-modal message for LLM
    message := &multimodal.MultiModalMessage{
        Role: "user",
        Text: "What do you see in this image?",
        Contents: []*multimodal.MediaContent{imageContent},
    }
    
    // Use with OpenAI Vision (requires API key)
    client, _ := multimodal.NewOpenAIMultiModalClient(multimodal.OpenAIMultiModalConfig{
        APIKey: "your-api-key",
        Model:  "gpt-4-vision-preview",
    })
    
    response, _ := client.GenerateFromMultiModal(ctx, []*multimodal.MultiModalMessage{message})
    fmt.Println("AI Response:", response.Text)
}
```

## 🧪 Testing

KKGoChain includes a comprehensive test suite with unit tests, integration tests, and benchmarks.

```bash
# Run all tests
make test
# or
go test ./...

# Run tests with coverage
make test
# Generates coverage.html report

# Run benchmarks
make bench
# or
go test -bench=. ./tests

# Run integration tests (requires API keys)
make test-integration
# or
go test -tags=integration ./tests

# Run short tests only
make test-short
```

### Test Coverage

- **Unit Tests**: Core interfaces, retry mechanisms, tools, tracing, and configuration
- **Integration Tests**: Real API calls to LLM providers (requires API keys)
- **Benchmark Tests**: Performance testing for all major components
- **Mock Tests**: Comprehensive mocking for isolated testing

### Test Structure

```
pkg/
├── llms/
│   ├── interfaces_test.go     # LLM interface tests
│   └── retry_test.go          # Retry mechanism tests
├── tools/
│   ├── interfaces_test.go     # Tool validation tests
│   ├── registry_test.go       # Tool registry tests
│   └── builtin_test.go        # Built-in tools tests
├── tracing/
│   ├── provider_test.go       # Tracing provider tests
│   └── instrumentation_test.go # Instrumentation tests
└── config/
    └── config_test.go         # Configuration tests

tests/
├── integration_test.go        # Integration tests
└── benchmark_test.go          # Performance benchmarks
```

## 📈 Performance

- **Concurrent Operations**: Built-in support for parallel processing
- **Connection Pooling**: Efficient HTTP client reuse
- **Streaming**: Support for streaming responses from LLMs
- **Caching**: Configurable caching for embeddings and responses
- **Metrics**: Built-in performance monitoring

## 🤝 Contributing

1. Fork the repository
2. Create a feature branch (`git checkout -b feature/amazing-feature`)
3. Commit your changes (`git commit -m 'Add amazing feature'`)
4. Push to the branch (`git push origin feature/amazing-feature`)
5. Open a Pull Request

## 📄 License

This project is licensed under the MIT License - see the [LICENSE](LICENSE) file for details.

## 🙏 Acknowledgments

- Inspired by [LangChain](https://github.com/langchain-ai/langchain)
- Built with ❤️ for the Go community
- Thanks to all contributors and users

## 📞 Support

- 📧 Email: support@go-ai-framework.dev
- 💬 Discord: [Join our community](https://discord.gg/go-ai)
- 📖 Documentation: [docs.go-ai-framework.dev](https://docs.go-ai-framework.dev)
- 🐛 Issues: [GitHub Issues](https://github.com/klejd/go-ai/issues)

---

**Made with 🧠 and ☕ by the Go AI Framework team**

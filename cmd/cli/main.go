package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/klejdi94/kk-go-chain/pkg/chains"
	"github.com/klejdi94/kk-go-chain/pkg/config"
	"github.com/klejdi94/kk-go-chain/pkg/embeddings"
	"github.com/klejdi94/kk-go-chain/pkg/embeddings/openai"
	"github.com/klejdi94/kk-go-chain/pkg/llms"
	openaillm "github.com/klejdi94/kk-go-chain/pkg/llms/openai"
	"github.com/klejdi94/kk-go-chain/pkg/memory"
	"github.com/klejdi94/kk-go-chain/pkg/metrics"
	"github.com/klejdi94/kk-go-chain/pkg/vectorstores"
	"github.com/klejdi94/kk-go-chain/pkg/vectorstores/weaviate"
)

const (
	version = "1.0.0"
	banner  = `
 ██████╗  ██████╗        █████╗ ██╗
██╔════╝ ██╔═══██╗      ██╔══██╗██║
██║  ███╗██║   ██║█████╗███████║██║
██║   ██║██║   ██║╚════╝██╔══██║██║
╚██████╔╝╚██████╔╝      ██║  ██║██║
 ╚═════╝  ╚═════╝       ╚═╝  ╚═╝╚═╝
                                   
KkGoChain CLI v%s
`
)

type CLI struct {
	config           *config.Config
	llm              llms.LLM
	embedder         embeddings.Embedder
	vectorStore      vectorstores.VectorStore
	memory           memory.Memory
	metricsCollector metrics.KPICollector
}

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	command := os.Args[1]

	switch command {
	case "version", "--version", "-v":
		fmt.Printf("KkGoChain CLI v%s\n", version)
	case "help", "--help", "-h":
		printUsage()
	case "init":
		handleInit()
	case "chat":
		handleChat()
	case "embed":
		handleEmbed()
	case "search":
		handleSearch()
	case "chain":
		handleChain()
	case "memory":
		handleMemory()
	case "metrics":
		handleMetrics()
	case "config":
		handleConfig()
	default:
		fmt.Printf("Unknown command: %s\n", command)
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Printf(banner, version)
	fmt.Println("Usage: go-ai-cli <command> [options]")
	fmt.Println()
	fmt.Println("Commands:")
	fmt.Println("  init                Initialize a new project with sample config")
	fmt.Println("  chat <message>      Chat with an LLM")
	fmt.Println("  embed <text>        Generate embeddings for text")
	fmt.Println("  search <query>      Search vector store")
	fmt.Println("  chain <type> <msg>  Run a chain (sequential|parallel)")
	fmt.Println("  memory <action>     Memory operations (store|retrieve|list|clear)")
	fmt.Println("  metrics             Show metrics and statistics")
	fmt.Println("  config              Show current configuration")
	fmt.Println("  version             Show version information")
	fmt.Println("  help                Show this help message")
	fmt.Println()
	fmt.Println("Environment Variables:")
	fmt.Println("  OPENAI_API_KEY      OpenAI API key")
	fmt.Println("  ANTHROPIC_API_KEY   Anthropic API key")
	fmt.Println("  WEAVIATE_URL        Weaviate instance URL")
	fmt.Println("  WEAVIATE_API_KEY    Weaviate API key")
	fmt.Println("  CONFIG_FILE         Path to config file (default: config.yaml)")
}

func initCLI() (*CLI, error) {
	// Load configuration
	configFile := os.Getenv("CONFIG_FILE")
	if configFile == "" {
		configFile = "config.yaml"
	}

	cfg, err := config.Load(configFile)
	if err != nil {
		// Fallback to environment variables
		cfg, err = config.LoadFromEnv()
		if err != nil {
			return nil, fmt.Errorf("failed to load configuration: %w", err)
		}
	}

	// Initialize metrics collector
	metricsCollector := metrics.NewInMemoryCollector(metrics.MetricsConfig{
		Enabled:           cfg.Metrics.Enabled,
		PrometheusEnabled: cfg.Metrics.PrometheusEnabled,
		PrometheusPort:    cfg.Metrics.PrometheusPort,
		RetentionPeriod:   cfg.Metrics.RetentionPeriod,
		FlushInterval:     cfg.Metrics.FlushInterval,
		BufferSize:        cfg.Metrics.BufferSize,
	})

	// Initialize LLM
	var llmClient llms.LLM
	if openaiConfig, exists := cfg.Providers["openai"]; exists {
		llmClient = openaillm.New(openaillm.Config{
			APIKey:  openaiConfig.APIKey,
			Model:   openaiConfig.Model,
			Timeout: openaiConfig.Timeout,
		})
	}

	// Initialize embedder
	var embedder embeddings.Embedder
	if embeddingConfig, exists := cfg.Embeddings["openai"]; exists {
		embedder = openai.New(openai.Config{
			APIKey:  embeddingConfig.APIKey,
			Model:   embeddingConfig.Model,
			Timeout: embeddingConfig.Timeout,
		})
	}

	// Initialize vector store
	var vectorStore vectorstores.VectorStore
	if weaviateConfig, exists := cfg.VectorStores["weaviate"]; exists {
		vectorStore = weaviate.New(weaviate.Config{
			URL:       weaviateConfig.URL,
			APIKey:    weaviateConfig.APIKey,
			ClassName: "CLIDemo",
			Timeout:   weaviateConfig.Timeout,
		})
	}

	// Initialize memory
	var memorySystem memory.Memory
	if embedder != nil {
		memorySystem = memory.NewInMemoryStorage(embedder, memory.InMemoryConfig{
			MaxSize:             cfg.Memory.MaxSize,
			TTL:                 cfg.Memory.TTL,
			SimilarityThreshold: cfg.Memory.SimilarityThreshold,
		})
	}

	return &CLI{
		config:           cfg,
		llm:              llmClient,
		embedder:         embedder,
		vectorStore:      vectorStore,
		memory:           memorySystem,
		metricsCollector: metricsCollector,
	}, nil
}

func handleInit() {
	fmt.Println("Initializing new KkGoChain project...")

	// Create sample config file
	sampleConfig := `# KkGoChain Configuration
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
    timeout: 30s

vectorstores:
  weaviate:
    url: ${WEAVIATE_URL:-http://localhost:8080}
    api_key: ${WEAVIATE_API_KEY}
    timeout: 30s

metrics:
  enabled: true
  buffer_size: 1000

memory:
  type: in-memory
  max_size: 1000
  ttl: 1h
  similarity_threshold: 0.8
`

	err := os.WriteFile("config.yaml", []byte(sampleConfig), 0644)
	if err != nil {
		log.Fatalf("Failed to create config file: %v", err)
	}

	fmt.Println("✅ Created config.yaml")
	fmt.Println("📝 Please set your API keys in environment variables:")
	fmt.Println("   export OPENAI_API_KEY=your_key_here")
	fmt.Println("   export WEAVIATE_URL=http://localhost:8080  # optional")
	fmt.Println()
	fmt.Println("🚀 You can now run: go-ai-cli chat \"Hello, world!\"")
}

func handleChat() {
	if len(os.Args) < 3 {
		fmt.Println("Usage: go-ai-cli chat <message>")
		os.Exit(1)
	}

	message := strings.Join(os.Args[2:], " ")

	cli, err := initCLI()
	if err != nil {
		log.Fatalf("Failed to initialize CLI: %v", err)
	}
	defer cli.cleanup()

	if cli.llm == nil {
		log.Fatal("No LLM provider configured")
	}

	fmt.Printf("💬 You: %s\n", message)
	fmt.Print("🤖 Assistant: ")

	ctx := context.Background()
	response, err := cli.llm.Generate(ctx, message)
	if err != nil {
		log.Fatalf("Failed to generate response: %v", err)
	}

	fmt.Println(response.Text)
	fmt.Printf("\n📊 Tokens: %d | Duration: %v | Model: %s\n",
		response.TokensUsed.TotalTokens, response.Duration, response.Model)
}

func handleEmbed() {
	if len(os.Args) < 3 {
		fmt.Println("Usage: go-ai-cli embed <text>")
		os.Exit(1)
	}

	text := strings.Join(os.Args[2:], " ")

	cli, err := initCLI()
	if err != nil {
		log.Fatalf("Failed to initialize CLI: %v", err)
	}
	defer cli.cleanup()

	if cli.embedder == nil {
		log.Fatal("No embedder configured")
	}

	ctx := context.Background()
	embedding, err := cli.embedder.EmbedSingle(ctx, text)
	if err != nil {
		log.Fatalf("Failed to generate embedding: %v", err)
	}

	fmt.Printf("📝 Text: %s\n", text)
	fmt.Printf("🔢 Embedding dimensions: %d\n", len(embedding))
	fmt.Printf("🎯 First 5 values: [%.4f, %.4f, %.4f, %.4f, %.4f]\n",
		embedding[0], embedding[1], embedding[2], embedding[3], embedding[4])
}

func handleSearch() {
	if len(os.Args) < 3 {
		fmt.Println("Usage: go-ai-cli search <query>")
		os.Exit(1)
	}

	query := strings.Join(os.Args[2:], " ")

	cli, err := initCLI()
	if err != nil {
		log.Fatalf("Failed to initialize CLI: %v", err)
	}
	defer cli.cleanup()

	if cli.vectorStore == nil {
		log.Fatal("No vector store configured")
	}

	if cli.embedder == nil {
		log.Fatal("No embedder configured for text search")
	}

	ctx := context.Background()

	// Generate query embedding
	queryEmbedding, err := cli.embedder.EmbedSingle(ctx, query)
	if err != nil {
		log.Fatalf("Failed to generate query embedding: %v", err)
	}

	// Search vector store
	result, err := cli.vectorStore.Query(ctx, queryEmbedding,
		vectorstores.WithTopK(5))
	if err != nil {
		log.Fatalf("Failed to search: %v", err)
	}

	fmt.Printf("🔍 Query: %s\n", query)
	fmt.Printf("📊 Found %d results in %v:\n\n", len(result.Results), result.Duration)

	for i, doc := range result.Results {
		fmt.Printf("%d. %s\n", i+1, doc.Content)
		fmt.Printf("   Score: %.4f | ID: %s\n\n", doc.Score, doc.ID)
	}
}

func handleChain() {
	if len(os.Args) < 4 {
		fmt.Println("Usage: go-ai-cli chain <sequential|parallel> <message>")
		os.Exit(1)
	}

	chainType := os.Args[2]
	message := strings.Join(os.Args[3:], " ")

	if chainType != "sequential" && chainType != "parallel" {
		fmt.Println("Chain type must be 'sequential' or 'parallel'")
		os.Exit(1)
	}

	cli, err := initCLI()
	if err != nil {
		log.Fatalf("Failed to initialize CLI: %v", err)
	}
	defer cli.cleanup()

	if cli.llm == nil {
		log.Fatal("No LLM provider configured")
	}

	ctx := context.Background()

	// Create chain with multiple LLM instances (same provider for demo)
	llms := []llms.LLM{cli.llm, cli.llm}

	var chain chains.Chain
	if chainType == "sequential" {
		chain = chains.NewSequentialChain(llms, chains.ChainConfig{
			Timeout:          30 * time.Second,
			MetricsCollector: cli.metricsCollector,
		})
	} else {
		chain = chains.NewParallelChain(llms, chains.ChainConfig{
			Timeout:          30 * time.Second,
			MetricsCollector: cli.metricsCollector,
		})
	}

	fmt.Printf("🔗 Running %s chain with message: %s\n", chainType, message)

	result, err := chain.Run(ctx, message)
	if err != nil {
		log.Fatalf("Chain execution failed: %v", err)
	}

	fmt.Printf("✅ Chain completed in %v\n", result.Duration)
	fmt.Printf("📊 Steps: %d | Success: %v\n\n", len(result.Steps), result.Success)

	if chainType == "sequential" {
		fmt.Printf("🎯 Final output: %s\n", result.Output)
	} else {
		outputs := result.Output.([]interface{})
		fmt.Printf("🎯 Parallel outputs:\n")
		for i, output := range outputs {
			fmt.Printf("  %d: %s\n", i+1, output)
		}
	}
}

func handleMemory() {
	if len(os.Args) < 3 {
		fmt.Println("Usage: go-ai-cli memory <store|retrieve|list|clear> [args...]")
		os.Exit(1)
	}

	action := os.Args[2]

	cli, err := initCLI()
	if err != nil {
		log.Fatalf("Failed to initialize CLI: %v", err)
	}
	defer cli.cleanup()

	if cli.memory == nil {
		log.Fatal("Memory system not configured")
	}

	ctx := context.Background()

	switch action {
	case "store":
		if len(os.Args) < 4 {
			fmt.Println("Usage: go-ai-cli memory store <content>")
			os.Exit(1)
		}
		content := strings.Join(os.Args[3:], " ")

		err := cli.memory.Store(ctx, content, map[string]interface{}{
			"source":    "cli",
			"timestamp": time.Now().Unix(),
		})
		if err != nil {
			log.Fatalf("Failed to store memory: %v", err)
		}

		fmt.Printf("💾 Stored: %s\n", content)

	case "retrieve":
		if len(os.Args) < 4 {
			fmt.Println("Usage: go-ai-cli memory retrieve <query>")
			os.Exit(1)
		}
		query := strings.Join(os.Args[3:], " ")

		memories, err := cli.memory.Retrieve(ctx, query, 5)
		if err != nil {
			log.Fatalf("Failed to retrieve memories: %v", err)
		}

		fmt.Printf("🔍 Query: %s\n", query)
		fmt.Printf("📚 Found %d memories:\n\n", len(memories))

		for i, mem := range memories {
			fmt.Printf("%d. %s\n", i+1, mem.Content)
			fmt.Printf("   Score: %.4f | Time: %s\n\n",
				mem.Score, mem.Timestamp.Format("2006-01-02 15:04:05"))
		}

	case "list":
		memories, err := cli.memory.GetAll(ctx)
		if err != nil {
			log.Fatalf("Failed to list memories: %v", err)
		}

		fmt.Printf("📚 All memories (%d total):\n\n", len(memories))

		for i, mem := range memories {
			fmt.Printf("%d. %s\n", i+1, mem.Content)
			fmt.Printf("   ID: %s | Time: %s\n\n",
				mem.ID, mem.Timestamp.Format("2006-01-02 15:04:05"))
		}

	case "clear":
		err := cli.memory.Clear(ctx)
		if err != nil {
			log.Fatalf("Failed to clear memories: %v", err)
		}

		fmt.Println("🗑️  All memories cleared")

	default:
		fmt.Printf("Unknown memory action: %s\n", action)
		fmt.Println("Available actions: store, retrieve, list, clear")
		os.Exit(1)
	}
}

func handleMetrics() {
	cli, err := initCLI()
	if err != nil {
		log.Fatalf("Failed to initialize CLI: %v", err)
	}
	defer cli.cleanup()

	ctx := context.Background()

	// Get aggregated metrics
	aggregated, err := cli.metricsCollector.GetAggregatedMetrics(ctx, time.Hour)
	if err != nil {
		log.Fatalf("Failed to get metrics: %v", err)
	}

	fmt.Println("📊 Metrics Summary (last hour):")
	fmt.Printf("  🤖 LLM Calls: %d\n", aggregated.LLMCalls)
	fmt.Printf("  🔢 Embedding Calls: %d\n", aggregated.EmbeddingCalls)
	fmt.Printf("  🔍 Vector Queries: %d\n", aggregated.VectorQueries)
	fmt.Printf("  🔗 Chain Runs: %d\n", aggregated.ChainRuns)
	fmt.Printf("  🎯 Total Tokens: %d\n", aggregated.TotalTokens)
	fmt.Printf("  ⏱️  Average Latency: %v\n", aggregated.AvgLatency)
	fmt.Printf("  ❌ Error Rate: %.2f%%\n", aggregated.ErrorRate*100)

	// Export as JSON if requested
	if len(os.Args) > 2 && os.Args[2] == "json" {
		jsonData, err := cli.metricsCollector.ExportJSON()
		if err != nil {
			log.Fatalf("Failed to export JSON: %v", err)
		}

		fmt.Println("\n📄 JSON Export:")
		fmt.Println(string(jsonData))
	}
}

func handleConfig() {
	cli, err := initCLI()
	if err != nil {
		log.Fatalf("Failed to initialize CLI: %v", err)
	}
	defer cli.cleanup()

	fmt.Println("⚙️  Current Configuration:")

	configJSON, err := json.MarshalIndent(cli.config, "", "  ")
	if err != nil {
		log.Fatalf("Failed to marshal config: %v", err)
	}

	fmt.Println(string(configJSON))
}

func (cli *CLI) cleanup() {
	if cli.llm != nil {
		cli.llm.Close()
	}
	if cli.embedder != nil {
		cli.embedder.Close()
	}
	if cli.vectorStore != nil {
		cli.vectorStore.Close()
	}
	if cli.memory != nil {
		cli.memory.Close()
	}
	if cli.metricsCollector != nil {
		cli.metricsCollector.Close()
	}
}

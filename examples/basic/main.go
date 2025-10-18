package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/klejdi94/kk-go-chain/pkg/chains"
	"github.com/klejdi94/kk-go-chain/pkg/config"
	"github.com/klejdi94/kk-go-chain/pkg/embeddings"
	"github.com/klejdi94/kk-go-chain/pkg/embeddings/openai"
	"github.com/klejdi94/kk-go-chain/pkg/llms"
	openaillm "github.com/klejdi94/kk-go-chain/pkg/llms/openai"
	"github.com/klejdi94/kk-go-chain/pkg/memory"
	"github.com/klejdi94/kk-go-chain/pkg/metrics"
	"github.com/klejdi94/kk-go-chain/pkg/prompt"
	"github.com/klejdi94/kk-go-chain/pkg/vectorstores"
	"github.com/klejdi94/kk-go-chain/pkg/vectorstores/weaviate"
)

func main() {
	ctx := context.Background()

	// Load configuration
	cfg, err := loadConfig()
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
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
	defer metricsCollector.Close()

	// Initialize providers
	llmClient, embedder, vectorStore, err := initializeProviders(cfg)
	if err != nil {
		log.Fatalf("Failed to initialize providers: %v", err)
	}
	defer llmClient.Close()
	defer embedder.Close()
	defer vectorStore.Close()

	// Initialize memory system
	memorySystem := initializeMemory(embedder, vectorStore)
	defer memorySystem.Close()

	// Run examples
	fmt.Println("🧠 Go AI Framework Demo")
	fmt.Println("========================")

	// Example 1: Basic LLM usage
	fmt.Println("\n1. Basic LLM Usage")
	if err := basicLLMExample(ctx, llmClient); err != nil {
		log.Printf("Basic LLM example failed: %v", err)
	}

	// Example 2: Prompt templates
	fmt.Println("\n2. Prompt Templates")
	if err := promptTemplateExample(ctx, llmClient); err != nil {
		log.Printf("Prompt template example failed: %v", err)
	}

	// Example 3: Sequential chains
	fmt.Println("\n3. Sequential Chains")
	if err := sequentialChainExample(ctx, llmClient, metricsCollector); err != nil {
		log.Printf("Sequential chain example failed: %v", err)
	}

	// Example 4: Parallel chains
	fmt.Println("\n4. Parallel Chains")
	if err := parallelChainExample(ctx, llmClient, metricsCollector); err != nil {
		log.Printf("Parallel chain example failed: %v", err)
	}

	// Example 5: Embeddings and vector search
	fmt.Println("\n5. Embeddings and Vector Search")
	if err := embeddingExample(ctx, embedder, vectorStore); err != nil {
		log.Printf("Embedding example failed: %v", err)
	}

	// Example 6: Memory system
	fmt.Println("\n6. Memory System")
	if err := memoryExample(ctx, memorySystem); err != nil {
		log.Printf("Memory example failed: %v", err)
	}

	// Example 7: Complex workflow
	fmt.Println("\n7. Complex Workflow (RAG Pipeline)")
	if err := ragWorkflowExample(ctx, llmClient, embedder, vectorStore, memorySystem); err != nil {
		log.Printf("RAG workflow example failed: %v", err)
	}

	// Example 8: Metrics and monitoring
	fmt.Println("\n8. Metrics and Monitoring")
	if err := metricsExample(ctx, metricsCollector); err != nil {
		log.Printf("Metrics example failed: %v", err)
	}

	fmt.Println("\n✅ All examples completed!")
}

func loadConfig() (*config.Config, error) {
	// Try to load from file first, fallback to environment variables
	cfg, err := config.Load("config.yaml")
	if err != nil {
		log.Printf("Config file not found, loading from environment variables: %v", err)
		return config.LoadFromEnv()
	}
	return cfg, nil
}

func initializeProviders(cfg *config.Config) (llms.LLM, embeddings.Embedder, vectorstores.VectorStore, error) {
	// Initialize OpenAI LLM
	var llmClient llms.LLM
	if openaiConfig, exists := cfg.Providers["openai"]; exists {
		llmClient = openaillm.New(openaillm.Config{
			APIKey:  openaiConfig.APIKey,
			Model:   openaiConfig.Model,
			Timeout: openaiConfig.Timeout,
		})
	} else {
		return nil, nil, nil, fmt.Errorf("OpenAI provider not configured")
	}

	// Initialize OpenAI embeddings
	var embedder embeddings.Embedder
	if embeddingConfig, exists := cfg.Embeddings["openai"]; exists {
		embedder = openai.New(openai.Config{
			APIKey:  embeddingConfig.APIKey,
			Model:   embeddingConfig.Model,
			Timeout: embeddingConfig.Timeout,
		})
	} else {
		return nil, nil, nil, fmt.Errorf("OpenAI embeddings not configured")
	}

	// Initialize Weaviate vector store
	var vectorStore vectorstores.VectorStore
	if weaviateConfig, exists := cfg.VectorStores["weaviate"]; exists {
		vectorStore = weaviate.New(weaviate.Config{
			URL:       weaviateConfig.URL,
			APIKey:    weaviateConfig.APIKey,
			ClassName: "AIFrameworkDemo",
			Timeout:   weaviateConfig.Timeout,
		})
	} else {
		log.Println("Weaviate not configured, using mock vector store")
		vectorStore = &mockVectorStore{}
	}

	return llmClient, embedder, vectorStore, nil
}

func initializeMemory(embedder embeddings.Embedder, vectorStore vectorstores.VectorStore) memory.Memory {
	// Use in-memory storage for this demo
	return memory.NewInMemoryStorage(embedder, memory.InMemoryConfig{
		MaxSize:             100,
		TTL:                 time.Hour,
		SimilarityThreshold: 0.7,
	})
}

func basicLLMExample(ctx context.Context, llm llms.LLM) error {
	fmt.Println("Generating a simple completion...")

	response, err := llm.Generate(ctx, "Explain quantum computing in simple terms.")
	if err != nil {
		return err
	}

	fmt.Printf("Response: %s\n", response.Text)
	fmt.Printf("Tokens used: %d\n", response.TokensUsed.TotalTokens)
	fmt.Printf("Duration: %v\n", response.Duration)

	return nil
}

func promptTemplateExample(ctx context.Context, llm llms.LLM) error {
	fmt.Println("Using prompt templates...")

	// Create a template
	tmpl, err := prompt.New("Explain {{.Topic}} to a {{.Audience}} in {{.Style}} style.")
	if err != nil {
		return err
	}

	// Render the template
	promptText, err := tmpl.Render(map[string]interface{}{
		"Topic":    "machine learning",
		"Audience": "5-year-old",
		"Style":    "friendly",
	})
	if err != nil {
		return err
	}

	fmt.Printf("Generated prompt: %s\n", promptText)

	// Use with LLM
	response, err := llm.Generate(ctx, promptText)
	if err != nil {
		return err
	}

	fmt.Printf("Response: %s\n", response.Text)

	return nil
}

func sequentialChainExample(ctx context.Context, llm llms.LLM, collector metrics.KPICollector) error {
	fmt.Println("Running sequential chain...")

	// Create a sequential chain
	chain := chains.NewSequentialChain(
		[]llms.LLM{llm, llm}, // Use same LLM twice for demo
		chains.ChainConfig{
			Timeout:          30 * time.Second,
			MaxRetries:       2,
			MetricsCollector: collector,
		},
	)

	// Run the chain
	result, err := chain.Run(ctx, "Write a short story about AI. Then summarize it in one sentence.")
	if err != nil {
		return err
	}

	fmt.Printf("Chain completed in %v\n", result.Duration)
	fmt.Printf("Steps: %d\n", len(result.Steps))
	fmt.Printf("Final output: %s\n", result.Output)

	return nil
}

func parallelChainExample(ctx context.Context, llm llms.LLM, collector metrics.KPICollector) error {
	fmt.Println("Running parallel chain...")

	// Create a parallel chain
	chain := chains.NewParallelChain(
		[]llms.LLM{llm, llm, llm}, // Use same LLM three times for demo
		chains.ChainConfig{
			Timeout:          30 * time.Second,
			MaxRetries:       2,
			MetricsCollector: collector,
		},
	)

	// Run the chain
	result, err := chain.Run(ctx, "What are the benefits of renewable energy?")
	if err != nil {
		return err
	}

	fmt.Printf("Parallel chain completed in %v\n", result.Duration)
	fmt.Printf("Parallel outputs: %d\n", len(result.Output.([]interface{})))

	return nil
}

func embeddingExample(ctx context.Context, embedder embeddings.Embedder, vectorStore vectorstores.VectorStore) error {
	fmt.Println("Working with embeddings and vector search...")

	// Create embeddings for some sample texts
	texts := []string{
		"The quick brown fox jumps over the lazy dog",
		"Machine learning is a subset of artificial intelligence",
		"Vector databases are used for similarity search",
		"Natural language processing helps computers understand text",
	}

	result, err := embedder.Embed(ctx, texts)
	if err != nil {
		return err
	}

	fmt.Printf("Generated %d embeddings with %d dimensions\n",
		len(result.Embeddings), len(result.Embeddings[0]))

	// Store in vector database
	documents := make([]vectorstores.Document, len(texts))
	for i, text := range texts {
		documents[i] = vectorstores.Document{
			ID:      fmt.Sprintf("doc_%d", i),
			Content: text,
			Vector:  result.Embeddings[i],
			Metadata: map[string]any{
				"index": i,
				"type":  "demo",
			},
		}
	}

	if err := vectorStore.Upsert(ctx, documents); err != nil {
		return err
	}

	// Query for similar documents
	queryText := "AI and machine learning"
	queryEmbedding, err := embedder.EmbedSingle(ctx, queryText)
	if err != nil {
		return err
	}

	searchResult, err := vectorStore.Query(ctx, queryEmbedding,
		vectorstores.WithTopK(2))
	if err != nil {
		return err
	}

	fmt.Printf("Query: %s\n", queryText)
	fmt.Printf("Found %d similar documents:\n", len(searchResult.Results))
	for _, doc := range searchResult.Results {
		fmt.Printf("  - %s (score: %.3f)\n", doc.Content, doc.Score)
	}

	return nil
}

func memoryExample(ctx context.Context, mem memory.Memory) error {
	fmt.Println("Working with memory system...")

	// Store some memories
	memories := []string{
		"The user prefers concise explanations",
		"The user is interested in machine learning",
		"The user works in the healthcare industry",
		"The user has experience with Python programming",
	}

	for i, memText := range memories {
		err := mem.Store(ctx, memText, map[string]interface{}{
			"category": "user_preference",
			"index":    i,
		})
		if err != nil {
			return err
		}
	}

	// Retrieve relevant memories
	query := "What does the user like?"
	retrieved, err := mem.Retrieve(ctx, query, 3)
	if err != nil {
		return err
	}

	fmt.Printf("Query: %s\n", query)
	fmt.Printf("Retrieved %d relevant memories:\n", len(retrieved))
	for _, entry := range retrieved {
		fmt.Printf("  - %s (score: %.3f)\n", entry.Content, entry.Score)
	}

	return nil
}

func ragWorkflowExample(ctx context.Context, llm llms.LLM, embedder embeddings.Embedder,
	vectorStore vectorstores.VectorStore, mem memory.Memory) error {
	fmt.Println("Running RAG (Retrieval-Augmented Generation) workflow...")

	// 1. Store some knowledge in vector store
	knowledge := []string{
		"Go is a programming language developed by Google",
		"Go has excellent concurrency support with goroutines",
		"Go compiles to native machine code for fast execution",
		"Go has a simple syntax and strong typing system",
	}

	for i, text := range knowledge {
		embedding, err := embedder.EmbedSingle(ctx, text)
		if err != nil {
			continue
		}

		doc := vectorstores.Document{
			ID:      fmt.Sprintf("kb_%d", i),
			Content: text,
			Vector:  embedding,
			Metadata: map[string]any{
				"source": "knowledge_base",
				"topic":  "golang",
			},
		}

		vectorStore.Upsert(ctx, []vectorstores.Document{doc})
	}

	// 2. User query
	userQuery := "What are the advantages of Go programming language?"

	// 3. Retrieve relevant context
	queryEmbedding, err := embedder.EmbedSingle(ctx, userQuery)
	if err != nil {
		return err
	}

	searchResult, err := vectorStore.Query(ctx, queryEmbedding,
		vectorstores.WithTopK(3))
	if err != nil {
		return err
	}

	// 4. Build context from retrieved documents
	context := "Based on the following information:\n"
	for _, doc := range searchResult.Results {
		context += fmt.Sprintf("- %s\n", doc.Content)
	}

	// 5. Create prompt template for RAG
	ragTemplate, err := prompt.New(`{{.Context}}

Question: {{.Question}}

Please provide a comprehensive answer based on the information above.`)
	if err != nil {
		return err
	}

	ragPrompt, err := ragTemplate.Render(map[string]interface{}{
		"Context":  context,
		"Question": userQuery,
	})
	if err != nil {
		return err
	}

	// 6. Generate response
	response, err := llm.Generate(ctx, ragPrompt)
	if err != nil {
		return err
	}

	// 7. Store interaction in memory
	mem.Store(ctx, fmt.Sprintf("User asked: %s", userQuery), map[string]interface{}{
		"type": "user_query",
	})
	mem.Store(ctx, "Assistant answered about Go advantages", map[string]interface{}{
		"type": "assistant_response",
	})

	fmt.Printf("User Query: %s\n", userQuery)
	fmt.Printf("Retrieved %d relevant documents\n", len(searchResult.Results))
	fmt.Printf("RAG Response: %s\n", response.Text)

	return nil
}

func metricsExample(ctx context.Context, collector metrics.KPICollector) error {
	fmt.Println("Displaying collected metrics...")

	// Get aggregated metrics for the last hour
	aggregated, err := collector.GetAggregatedMetrics(ctx, time.Hour)
	if err != nil {
		return err
	}

	fmt.Printf("Metrics Summary (last hour):\n")
	fmt.Printf("  LLM Calls: %d\n", aggregated.LLMCalls)
	fmt.Printf("  Embedding Calls: %d\n", aggregated.EmbeddingCalls)
	fmt.Printf("  Vector Queries: %d\n", aggregated.VectorQueries)
	fmt.Printf("  Chain Runs: %d\n", aggregated.ChainRuns)
	fmt.Printf("  Total Tokens: %d\n", aggregated.TotalTokens)
	fmt.Printf("  Average Latency: %v\n", aggregated.AvgLatency)
	fmt.Printf("  Error Rate: %.2f%%\n", aggregated.ErrorRate*100)

	// Export metrics as JSON
	jsonMetrics, err := collector.ExportJSON()
	if err != nil {
		return err
	}

	fmt.Printf("Exported %d bytes of metrics data\n", len(jsonMetrics))

	return nil
}

// mockVectorStore is a simple mock implementation for demo purposes
type mockVectorStore struct{}

func (m *mockVectorStore) Upsert(ctx context.Context, documents []vectorstores.Document, opts ...vectorstores.UpsertOption) error {
	fmt.Printf("Mock: Upserted %d documents\n", len(documents))
	return nil
}

func (m *mockVectorStore) Query(ctx context.Context, vector []float32, opts ...vectorstores.QueryOption) (vectorstores.QueryResult, error) {
	// Return mock results
	return vectorstores.QueryResult{
		Results: []vectorstores.SearchResult{
			{ID: "mock_1", Content: "Mock result 1", Score: 0.9},
			{ID: "mock_2", Content: "Mock result 2", Score: 0.8},
		},
		Duration: 10 * time.Millisecond,
	}, nil
}

func (m *mockVectorStore) QueryByText(ctx context.Context, text string, opts ...vectorstores.QueryOption) (vectorstores.QueryResult, error) {
	return m.Query(ctx, []float32{0.1, 0.2, 0.3}, opts...)
}

func (m *mockVectorStore) Delete(ctx context.Context, ids []string, opts ...vectorstores.UpsertOption) error {
	fmt.Printf("Mock: Deleted %d documents\n", len(ids))
	return nil
}

func (m *mockVectorStore) GetByID(ctx context.Context, ids []string, opts ...vectorstores.QueryOption) ([]vectorstores.Document, error) {
	return []vectorstores.Document{}, nil
}

func (m *mockVectorStore) ListCollections(ctx context.Context) ([]string, error) {
	return []string{"mock_collection"}, nil
}

func (m *mockVectorStore) CreateCollection(ctx context.Context, name string, dimension int, metadata map[string]any) error {
	return nil
}

func (m *mockVectorStore) DeleteCollection(ctx context.Context, name string) error {
	return nil
}

func (m *mockVectorStore) GetProvider() string {
	return "mock"
}

func (m *mockVectorStore) Close() error {
	return nil
}

//go:build integration

package tests

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/klejdi94/kk-go-chain/pkg/config"
	"github.com/klejdi94/kk-go-chain/pkg/llms"
	"github.com/klejdi94/kk-go-chain/pkg/llms/openai"
	"github.com/klejdi94/kk-go-chain/pkg/metrics"
	"github.com/klejdi94/kk-go-chain/pkg/tools"
	"github.com/klejdi94/kk-go-chain/pkg/tracing"
)

func TestOpenAIIntegration(t *testing.T) {
	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		t.Skip("OPENAI_API_KEY not set, skipping OpenAI integration test")
	}

	client, err := openai.NewClient(apiKey, "gpt-3.5-turbo")
	if err != nil {
		t.Fatalf("Failed to create OpenAI client: %v", err)
	}
	defer client.Close()

	ctx := context.Background()

	t.Run("simple generation", func(t *testing.T) {
		response, err := client.Generate(ctx, "Say hello in one word")
		if err != nil {
			t.Fatalf("Failed to generate response: %v", err)
		}

		if response.Text == "" {
			t.Error("Expected non-empty response text")
		}
		if response.TokensUsed.TotalTokens == 0 {
			t.Error("Expected non-zero token usage")
		}
		if response.Provider != "openai" {
			t.Errorf("Expected provider 'openai', got %s", response.Provider)
		}
	})

	t.Run("generation with options", func(t *testing.T) {
		response, err := client.Generate(ctx, "Count from 1 to 3",
			llms.WithTemperature(0.1),
			llms.WithMaxTokens(50),
		)
		if err != nil {
			t.Fatalf("Failed to generate response: %v", err)
		}

		if response.Text == "" {
			t.Error("Expected non-empty response text")
		}
	})

	t.Run("streaming", func(t *testing.T) {
		tokenChan, err := client.Stream(ctx, "Count from 1 to 5")
		if err != nil {
			t.Fatalf("Failed to start streaming: %v", err)
		}

		var tokens []string
		for token := range tokenChan {
			if token.Text != "" {
				tokens = append(tokens, token.Text)
			}
			if token.IsComplete {
				break
			}
		}

		if len(tokens) == 0 {
			t.Error("Expected to receive tokens from stream")
		}
	})

	t.Run("structured output", func(t *testing.T) {
		schema := &llms.JSONSchema{
			Name:        "person",
			Description: "A person object",
			Schema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"name": map[string]interface{}{
						"type": "string",
					},
					"age": map[string]interface{}{
						"type": "number",
					},
				},
				"required": []string{"name", "age"},
			},
		}

		response, err := client.Generate(ctx,
			"Generate a person with name John and age 30",
			llms.WithJSONSchema(schema),
		)
		if err != nil {
			t.Fatalf("Failed to generate structured response: %v", err)
		}

		if response.Text == "" {
			t.Error("Expected non-empty response text")
		}

		// Response should be valid JSON
		if response.Text[0] != '{' {
			t.Error("Expected JSON response to start with '{'")
		}
	})
}

func TestToolsIntegration(t *testing.T) {
	registry := tools.NewRegistry()

	// Register built-in tools
	httpTool := tools.NewHTTPTool()
	err := registry.Register(httpTool)
	if err != nil {
		t.Fatalf("Failed to register HTTP tool: %v", err)
	}

	jsonTool := tools.NewJSONTool()
	err = registry.Register(jsonTool)
	if err != nil {
		t.Fatalf("Failed to register JSON tool: %v", err)
	}

	ctx := context.Background()

	t.Run("JSON tool operations", func(t *testing.T) {
		// Test JSON parsing
		parseParams := map[string]interface{}{
			"operation": "parse",
			"data":      `{"name": "Alice", "age": 25}`,
		}

		result, err := registry.Execute(ctx, "json_operations", parseParams)
		if err != nil {
			t.Fatalf("Failed to execute JSON parse: %v", err)
		}

		if result.Error != "" {
			t.Errorf("JSON parse failed: %s", result.Error)
		}

		parsed, ok := result.Output.(map[string]interface{})
		if !ok {
			t.Fatal("Expected parsed JSON to be map[string]interface{}")
		}

		if parsed["name"] != "Alice" {
			t.Errorf("Expected name 'Alice', got %v", parsed["name"])
		}
	})

	t.Run("HTTP tool request", func(t *testing.T) {
		// Test HTTP GET request to a public API
		params := map[string]interface{}{
			"url":    "https://httpbin.org/json",
			"method": "GET",
		}

		result, err := registry.Execute(ctx, "http_request", params)
		if err != nil {
			t.Fatalf("Failed to execute HTTP request: %v", err)
		}

		if result.Error != "" {
			t.Errorf("HTTP request failed: %s", result.Error)
		}

		response, ok := result.Output.(map[string]interface{})
		if !ok {
			t.Fatal("Expected HTTP response to be map[string]interface{}")
		}

		statusCode, ok := response["status_code"].(int)
		if !ok || statusCode != 200 {
			t.Errorf("Expected status code 200, got %v", response["status_code"])
		}
	})
}

func TestTracingIntegration(t *testing.T) {
	config := tracing.DefaultConfig()
	provider := tracing.NewInMemoryProvider(config)
	tracing.SetGlobalTracerProvider(provider)

	ctx := context.Background()

	t.Run("LLM tracing", func(t *testing.T) {
		ctx, span := tracing.StartLLMSpan(ctx, "openai", "gpt-3.5-turbo")

		// Simulate LLM operation
		time.Sleep(10 * time.Millisecond)

		tracing.RecordLLMTokens(span, 50, 25, 75)
		tracing.RecordLLMDuration(span, 100*time.Millisecond)

		span.End()

		spans := provider.GetSpans()
		if len(spans) == 0 {
			t.Fatal("Expected at least one span")
		}

		llmSpan := spans[len(spans)-1] // Get the last span
		if llmSpan.Name != tracing.LLMOperationName {
			t.Errorf("Expected span name '%s', got %s", tracing.LLMOperationName, llmSpan.Name)
		}

		// Check attributes
		hasTokens := false
		hasDuration := false
		for _, attr := range llmSpan.Attributes {
			if attr.Key == "llm.tokens.total" && attr.Value == 75 {
				hasTokens = true
			}
			if attr.Key == "llm.duration_ms" && attr.Value == int64(100) {
				hasDuration = true
			}
		}

		if !hasTokens {
			t.Error("Expected token usage to be recorded")
		}
		if !hasDuration {
			t.Error("Expected duration to be recorded")
		}
	})

	t.Run("nested spans", func(t *testing.T) {
		ctx, parentSpan := tracing.StartChainSpan(ctx, "sequential", 2)

		// First step
		ctx, step1Span := tracing.StartLLMSpan(ctx, "openai", "gpt-3.5-turbo")
		time.Sleep(5 * time.Millisecond)
		step1Span.End()

		// Second step
		ctx, step2Span := tracing.StartToolSpan(ctx, "http_request")
		time.Sleep(5 * time.Millisecond)
		step2Span.End()

		tracing.RecordChainResult(parentSpan, true, []bool{true, true})
		parentSpan.End()

		spans := provider.GetSpans()
		if len(spans) < 3 {
			t.Errorf("Expected at least 3 spans, got %d", len(spans))
		}

		// Find the chain span
		var chainSpan *tracing.SpanData
		for i := range spans {
			if spans[i].Name == tracing.ChainOperationName {
				chainSpan = &spans[i]
				break
			}
		}

		if chainSpan == nil {
			t.Fatal("Chain span not found")
		}

		// Check chain attributes
		hasSuccess := false
		for _, attr := range chainSpan.Attributes {
			if attr.Key == "chain.success" && attr.Value == true {
				hasSuccess = true
			}
		}

		if !hasSuccess {
			t.Error("Expected chain success to be recorded")
		}
	})
}

func TestMetricsIntegration(t *testing.T) {
	metricsConfig := metrics.MetricsConfig{
		Enabled: true,
		Port:    0, // Use random port for testing
	}

	collector := metrics.NewInMemoryCollector(metricsConfig)

	t.Run("record metrics", func(t *testing.T) {
		// Record some metrics
		collector.RecordLLMCall("openai", "gpt-3.5-turbo", 100*time.Millisecond, 50, 25, true)
		collector.RecordEmbedding("openai", "text-embedding-ada-002", 50*time.Millisecond, 10, true)
		collector.RecordVectorStoreQuery("weaviate", 30*time.Millisecond, 5, true)

		// Get metrics
		llmMetrics := collector.GetLLMMetrics()
		embeddingMetrics := collector.GetEmbeddingMetrics()
		vectorStoreMetrics := collector.GetVectorStoreMetrics()

		if len(llmMetrics) != 1 {
			t.Errorf("Expected 1 LLM metric, got %d", len(llmMetrics))
		}
		if len(embeddingMetrics) != 1 {
			t.Errorf("Expected 1 embedding metric, got %d", len(embeddingMetrics))
		}
		if len(vectorStoreMetrics) != 1 {
			t.Errorf("Expected 1 vector store metric, got %d", len(vectorStoreMetrics))
		}

		// Check LLM metrics
		llmMetric := llmMetrics[0]
		if llmMetric.Provider != "openai" {
			t.Errorf("Expected LLM provider 'openai', got %s", llmMetric.Provider)
		}
		if llmMetric.Model != "gpt-3.5-turbo" {
			t.Errorf("Expected LLM model 'gpt-3.5-turbo', got %s", llmMetric.Model)
		}
		if llmMetric.TotalCalls != 1 {
			t.Errorf("Expected 1 total call, got %d", llmMetric.TotalCalls)
		}
		if llmMetric.SuccessfulCalls != 1 {
			t.Errorf("Expected 1 successful call, got %d", llmMetric.SuccessfulCalls)
		}
		if llmMetric.TotalTokens != 75 {
			t.Errorf("Expected 75 total tokens, got %d", llmMetric.TotalTokens)
		}
	})
}

func TestConfigIntegration(t *testing.T) {
	t.Run("load and validate config", func(t *testing.T) {
		// Create a temporary config file
		tempDir := t.TempDir()
		configFile := tempDir + "/test_config.yaml"

		configContent := `
llm:
  provider: "openai"
  model: "gpt-3.5-turbo"
  api_key: "test-key"
  temperature: 0.7
  max_tokens: 1000

embeddings:
  provider: "openai"
  model: "text-embedding-ada-002"
  api_key: "test-embed-key"

vectorstore:
  provider: "weaviate"
  url: "http://localhost:8080"

metrics:
  enabled: true
  port: 8080
`

		err := os.WriteFile(configFile, []byte(configContent), 0644)
		if err != nil {
			t.Fatalf("Failed to write config file: %v", err)
		}

		// Load config
		cfg, err := config.LoadFromFile(configFile)
		if err != nil {
			t.Fatalf("Failed to load config: %v", err)
		}

		// Validate config
		err = config.ValidateConfig(cfg)
		if err != nil {
			t.Fatalf("Config validation failed: %v", err)
		}

		// Check loaded values
		if cfg.LLM.Provider != "openai" {
			t.Errorf("Expected LLM provider 'openai', got %s", cfg.LLM.Provider)
		}
		if cfg.LLM.Temperature != 0.7 {
			t.Errorf("Expected LLM temperature 0.7, got %f", cfg.LLM.Temperature)
		}
	})

	t.Run("environment override", func(t *testing.T) {
		// Set environment variable
		os.Setenv("OPENAI_API_KEY", "env-override-key")
		defer os.Unsetenv("OPENAI_API_KEY")

		// Load from environment
		envConfig := config.LoadFromEnv()

		if envConfig.LLM.APIKey != "env-override-key" {
			t.Errorf("Expected API key from env, got %s", envConfig.LLM.APIKey)
		}
	})
}

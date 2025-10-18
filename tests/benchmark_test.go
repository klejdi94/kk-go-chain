package tests

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/klejdi94/kk-go-chain/pkg/llms"
	"github.com/klejdi94/kk-go-chain/pkg/metrics"
	"github.com/klejdi94/kk-go-chain/pkg/tools"
	"github.com/klejdi94/kk-go-chain/pkg/tracing"
)

// Mock LLM for benchmarking
type mockLLM struct {
	provider string
	model    string
	delay    time.Duration
}

func (m *mockLLM) Generate(ctx context.Context, prompt string, opts ...llms.Option) (llms.Response, error) {
	if m.delay > 0 {
		time.Sleep(m.delay)
	}

	return llms.Response{
		Text: "Mock response for: " + prompt,
		TokensUsed: llms.TokenUsage{
			PromptTokens:     10,
			CompletionTokens: 20,
			TotalTokens:      30,
		},
		Model:        m.model,
		Provider:     m.provider,
		Duration:     m.delay,
		FinishReason: "stop",
	}, nil
}

func (m *mockLLM) Stream(ctx context.Context, prompt string, opts ...llms.Option) (<-chan llms.Token, error) {
	tokenChan := make(chan llms.Token, 10)

	go func() {
		defer close(tokenChan)

		tokens := []string{"Mock", " streaming", " response", " for:", " " + prompt}
		for i, token := range tokens {
			if m.delay > 0 {
				time.Sleep(m.delay / time.Duration(len(tokens)))
			}

			tokenChan <- llms.Token{
				Text:         token,
				IsComplete:   i == len(tokens)-1,
				TokenIndex:   i,
				FinishReason: "",
			}
		}
	}()

	return tokenChan, nil
}

func (m *mockLLM) GetProvider() string {
	return m.provider
}

func (m *mockLLM) GetModel() string {
	return m.model
}

func (m *mockLLM) Close() error {
	return nil
}

func BenchmarkLLMGenerate(b *testing.B) {
	llm := &mockLLM{
		provider: "mock",
		model:    "mock-model",
		delay:    1 * time.Millisecond,
	}

	ctx := context.Background()
	prompt := "Generate a short response"

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		_, err := llm.Generate(ctx, prompt)
		if err != nil {
			b.Fatalf("Generate failed: %v", err)
		}
	}
}

func BenchmarkLLMGenerateWithOptions(b *testing.B) {
	llm := &mockLLM{
		provider: "mock",
		model:    "mock-model",
		delay:    1 * time.Millisecond,
	}

	ctx := context.Background()
	prompt := "Generate a short response"
	opts := []llms.Option{
		llms.WithTemperature(0.7),
		llms.WithMaxTokens(100),
		llms.WithSystemPrompt("You are a helpful assistant"),
	}

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		_, err := llm.Generate(ctx, prompt, opts...)
		if err != nil {
			b.Fatalf("Generate failed: %v", err)
		}
	}
}

func BenchmarkLLMStream(b *testing.B) {
	llm := &mockLLM{
		provider: "mock",
		model:    "mock-model",
		delay:    1 * time.Millisecond,
	}

	ctx := context.Background()
	prompt := "Stream a response"

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		tokenChan, err := llm.Stream(ctx, prompt)
		if err != nil {
			b.Fatalf("Stream failed: %v", err)
		}

		// Consume all tokens
		for range tokenChan {
		}
	}
}

func BenchmarkRetryMechanism(b *testing.B) {
	config := llms.RetryConfig{
		MaxRetries:      3,
		BaseDelay:       1 * time.Millisecond,
		MaxDelay:        10 * time.Millisecond,
		Multiplier:      2.0,
		Jitter:          false,
		RetryableErrors: []string{"retryable"},
	}

	ctx := context.Background()

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		attempts := 0
		err := llms.RetryWithBackoff(ctx, config, func() error {
			attempts++
			if attempts < 2 {
				return &llms.RetryableError{Err: errors.New("retryable error")}
			}
			return nil
		})

		if err != nil {
			b.Fatalf("Retry failed: %v", err)
		}
	}
}

func BenchmarkRateLimiter(b *testing.B) {
	rl := llms.NewRateLimiter(1000) // 1000 requests per second
	defer rl.Close()

	ctx := context.Background()

	b.ResetTimer()

	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			err := rl.Wait(ctx)
			if err != nil {
				b.Fatalf("Rate limiter failed: %v", err)
			}
		}
	})
}

func BenchmarkToolRegistry(b *testing.B) {
	registry := tools.NewRegistry()

	// Register tools
	httpTool := tools.NewHTTPTool()
	registry.Register(httpTool)

	jsonTool := tools.NewJSONTool()
	registry.Register(jsonTool)

	shellTool := tools.NewShellTool([]string{"echo"})
	registry.Register(shellTool)

	b.ResetTimer()

	b.Run("Get", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, exists := registry.Get("json_operations")
			if !exists {
				b.Fatal("Tool should exist")
			}
		}
	})

	b.Run("List", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			definitions := registry.List()
			if len(definitions) != 3 {
				b.Fatalf("Expected 3 tools, got %d", len(definitions))
			}
		}
	})

	b.Run("Execute", func(b *testing.B) {
		ctx := context.Background()
		params := map[string]interface{}{
			"operation": "parse",
			"data":      `{"test": "value"}`,
		}

		for i := 0; i < b.N; i++ {
			_, err := registry.Execute(ctx, "json_operations", params)
			if err != nil {
				b.Fatalf("Tool execution failed: %v", err)
			}
		}
	})
}

func BenchmarkJSONTool(b *testing.B) {
	tool := tools.NewJSONTool()
	ctx := context.Background()

	b.Run("Parse", func(b *testing.B) {
		params := map[string]interface{}{
			"operation": "parse",
			"data":      `{"name": "John", "age": 30, "city": "New York"}`,
		}

		for i := 0; i < b.N; i++ {
			_, err := tool.Execute(ctx, params)
			if err != nil {
				b.Fatalf("JSON parse failed: %v", err)
			}
		}
	})

	b.Run("Stringify", func(b *testing.B) {
		params := map[string]interface{}{
			"operation": "stringify",
			"data":      `{"name":"John","age":30,"city":"New York"}`,
		}

		for i := 0; i < b.N; i++ {
			_, err := tool.Execute(ctx, params)
			if err != nil {
				b.Fatalf("JSON stringify failed: %v", err)
			}
		}
	})

	b.Run("Extract", func(b *testing.B) {
		params := map[string]interface{}{
			"operation": "extract",
			"data":      `{"user": {"profile": {"name": "John", "age": 30}}}`,
			"path":      "user.profile.name",
		}

		for i := 0; i < b.N; i++ {
			_, err := tool.Execute(ctx, params)
			if err != nil {
				b.Fatalf("JSON extract failed: %v", err)
			}
		}
	})
}

func BenchmarkTracing(b *testing.B) {
	config := tracing.DefaultConfig()
	provider := tracing.NewInMemoryProvider(config)
	tracing.SetGlobalTracerProvider(provider)

	b.Run("SpanCreation", func(b *testing.B) {
		tracer := provider.Tracer("benchmark")

		for i := 0; i < b.N; i++ {
			_, span := tracer.Start(context.Background(), "test-operation")
			span.End()
		}
	})

	b.Run("SpanWithAttributes", func(b *testing.B) {
		tracer := provider.Tracer("benchmark")

		for i := 0; i < b.N; i++ {
			_, span := tracer.Start(context.Background(), "test-operation")
			span.SetAttributes(
				tracing.String("test.key1", "value1"),
				tracing.String("test.key2", "value2"),
				tracing.Int("test.number", 42),
			)
			span.End()
		}
	})

	b.Run("NestedSpans", func(b *testing.B) {
		tracer := provider.Tracer("benchmark")

		for i := 0; i < b.N; i++ {
			ctx, parentSpan := tracer.Start(context.Background(), "parent-operation")

			_, childSpan := tracer.Start(ctx, "child-operation")
			childSpan.End()

			parentSpan.End()
		}
	})

	b.Run("LLMInstrumentation", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, span := tracing.StartLLMSpan(context.Background(), "openai", "gpt-3.5-turbo")
			tracing.RecordLLMTokens(span, 50, 25, 75)
			tracing.RecordLLMDuration(span, 100*time.Millisecond)
			span.End()
		}
	})
}

func BenchmarkMetrics(b *testing.B) {
	metricsConfig := metrics.DefaultMetricsConfig()

	collector := metrics.NewInMemoryCollector(metricsConfig)

	b.Run("RecordLLMCall", func(b *testing.B) {
		ctx := context.Background()
		for i := 0; i < b.N; i++ {
			metric := metrics.LLMMetrics{
				Provider:         "openai",
				Model:            "gpt-3.5-turbo",
				Duration:         100 * time.Millisecond,
				PromptTokens:     50,
				CompletionTokens: 25,
				TotalTokens:      75,
				Success:          true,
				Timestamp:        time.Now(),
			}
			collector.RecordLLMCall(ctx, metric)
		}
	})

	b.Run("RecordEmbedding", func(b *testing.B) {
		ctx := context.Background()
		for i := 0; i < b.N; i++ {
			metric := metrics.EmbeddingMetrics{
				Provider:   "openai",
				Model:      "text-embedding-ada-002",
				Duration:   50 * time.Millisecond,
				TextCount:  3,
				TokensUsed: 10,
				Success:    true,
				Timestamp:  time.Now(),
			}
			collector.RecordEmbedding(ctx, metric)
		}
	})

	b.Run("GetMetrics", func(b *testing.B) {
		ctx := context.Background()
		// Add some data first
		for i := 0; i < 100; i++ {
			metric := metrics.LLMMetrics{
				Provider:         "openai",
				Model:            "gpt-3.5-turbo",
				Duration:         100 * time.Millisecond,
				PromptTokens:     50,
				CompletionTokens: 25,
				TotalTokens:      75,
				Success:          true,
				Timestamp:        time.Now(),
			}
			collector.RecordLLMCall(ctx, metric)
		}

		for i := 0; i < b.N; i++ {
			_, _ = collector.GetLLMMetrics(ctx, "openai", time.Now().Add(-time.Hour))
		}
	})
}

func BenchmarkConcurrentOperations(b *testing.B) {
	llm := &mockLLM{
		provider: "mock",
		model:    "mock-model",
		delay:    1 * time.Millisecond,
	}

	registry := tools.NewRegistry()
	jsonTool := tools.NewJSONTool()
	registry.Register(jsonTool)

	metricsConfig := metrics.DefaultMetricsConfig()
	collector := metrics.NewInMemoryCollector(metricsConfig)

	b.ResetTimer()

	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			// Simulate concurrent LLM calls
			go func() {
				llm.Generate(context.Background(), "test prompt")
			}()

			// Simulate concurrent tool executions
			go func() {
				params := map[string]interface{}{
					"operation": "parse",
					"data":      `{"test": "value"}`,
				}
				registry.Execute(context.Background(), "json_operations", params)
			}()

			// Simulate concurrent metrics recording
			go func() {
				metric := metrics.LLMMetrics{
					Provider:         "mock",
					Model:            "mock-model",
					Duration:         time.Millisecond,
					PromptTokens:     10,
					CompletionTokens: 20,
					TotalTokens:      30,
					Success:          true,
					Timestamp:        time.Now(),
				}
				collector.RecordLLMCall(context.Background(), metric)
			}()
		}
	})
}

func BenchmarkMemoryUsage(b *testing.B) {
	config := tracing.DefaultConfig()
	provider := tracing.NewInMemoryProvider(config)

	b.ResetTimer()

	// Test memory usage with many spans
	for i := 0; i < b.N; i++ {
		tracer := provider.Tracer("memory-test")
		_, span := tracer.Start(context.Background(), "memory-operation")

		// Add many attributes
		for j := 0; j < 10; j++ {
			span.SetAttributes(tracing.String("key"+string(rune(j)), "value"+string(rune(j))))
		}

		// Add many events
		for j := 0; j < 5; j++ {
			span.AddEvent("event"+string(rune(j)), tracing.String("event.key", "event.value"))
		}

		span.End()
	}
}

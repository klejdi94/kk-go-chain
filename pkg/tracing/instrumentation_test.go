package tracing

import (
	"context"
	"testing"
	"time"
)

func TestStartLLMSpan(t *testing.T) {
	provider := NewInMemoryProvider(DefaultConfig())
	SetGlobalTracerProvider(provider)

	ctx := context.Background()
	ctx, span := StartLLMSpan(ctx, "openai", "gpt-3.5-turbo")

	if span == nil {
		t.Fatal("Expected span to be non-nil")
	}

	span.End()

	spans := provider.GetSpans()
	if len(spans) != 1 {
		t.Errorf("Expected 1 span, got %d", len(spans))
	}

	spanData := spans[0]
	if spanData.Name != LLMOperationName {
		t.Errorf("Expected span name '%s', got %s", LLMOperationName, spanData.Name)
	}
	if spanData.Kind != SpanKindClient {
		t.Errorf("Expected span kind client, got %v", spanData.Kind)
	}

	// Check attributes
	hasProvider := false
	hasModel := false
	for _, attr := range spanData.Attributes {
		if attr.Key == "llm.provider" && attr.Value == "openai" {
			hasProvider = true
		}
		if attr.Key == "llm.model" && attr.Value == "gpt-3.5-turbo" {
			hasModel = true
		}
	}

	if !hasProvider {
		t.Error("Expected llm.provider attribute")
	}
	if !hasModel {
		t.Error("Expected llm.model attribute")
	}
}

func TestStartEmbeddingSpan(t *testing.T) {
	provider := NewInMemoryProvider(DefaultConfig())
	SetGlobalTracerProvider(provider)

	ctx := context.Background()
	ctx, span := StartEmbeddingSpan(ctx, "openai", "text-embedding-ada-002", 5)

	if span == nil {
		t.Fatal("Expected span to be non-nil")
	}

	span.End()

	spans := provider.GetSpans()
	if len(spans) != 1 {
		t.Errorf("Expected 1 span, got %d", len(spans))
	}

	spanData := spans[0]
	if spanData.Name != EmbeddingOperationName {
		t.Errorf("Expected span name '%s', got %s", EmbeddingOperationName, spanData.Name)
	}

	// Check attributes
	hasProvider := false
	hasModel := false
	hasTextCount := false
	for _, attr := range spanData.Attributes {
		if attr.Key == "embedding.provider" && attr.Value == "openai" {
			hasProvider = true
		}
		if attr.Key == "embedding.model" && attr.Value == "text-embedding-ada-002" {
			hasModel = true
		}
		if attr.Key == "embedding.text_count" && attr.Value == 5 {
			hasTextCount = true
		}
	}

	if !hasProvider {
		t.Error("Expected embedding.provider attribute")
	}
	if !hasModel {
		t.Error("Expected embedding.model attribute")
	}
	if !hasTextCount {
		t.Error("Expected embedding.text_count attribute")
	}
}

func TestStartVectorStoreSpan(t *testing.T) {
	provider := NewInMemoryProvider(DefaultConfig())
	SetGlobalTracerProvider(provider)

	ctx := context.Background()
	ctx, span := StartVectorStoreSpan(ctx, "weaviate", "query")

	if span == nil {
		t.Fatal("Expected span to be non-nil")
	}

	span.End()

	spans := provider.GetSpans()
	if len(spans) != 1 {
		t.Errorf("Expected 1 span, got %d", len(spans))
	}

	spanData := spans[0]
	if spanData.Name != VectorStoreOperationName {
		t.Errorf("Expected span name '%s', got %s", VectorStoreOperationName, spanData.Name)
	}

	// Check attributes
	hasProvider := false
	hasOperation := false
	for _, attr := range spanData.Attributes {
		if attr.Key == "vectorstore.provider" && attr.Value == "weaviate" {
			hasProvider = true
		}
		if attr.Key == "vectorstore.operation" && attr.Value == "query" {
			hasOperation = true
		}
	}

	if !hasProvider {
		t.Error("Expected vectorstore.provider attribute")
	}
	if !hasOperation {
		t.Error("Expected vectorstore.operation attribute")
	}
}

func TestStartChainSpan(t *testing.T) {
	provider := NewInMemoryProvider(DefaultConfig())
	SetGlobalTracerProvider(provider)

	ctx := context.Background()
	ctx, span := StartChainSpan(ctx, "sequential", 3)

	if span == nil {
		t.Fatal("Expected span to be non-nil")
	}

	span.End()

	spans := provider.GetSpans()
	if len(spans) != 1 {
		t.Errorf("Expected 1 span, got %d", len(spans))
	}

	spanData := spans[0]
	if spanData.Name != ChainOperationName {
		t.Errorf("Expected span name '%s', got %s", ChainOperationName, spanData.Name)
	}
	if spanData.Kind != SpanKindInternal {
		t.Errorf("Expected span kind internal, got %v", spanData.Kind)
	}

	// Check attributes
	hasType := false
	hasStepCount := false
	for _, attr := range spanData.Attributes {
		if attr.Key == "chain.type" && attr.Value == "sequential" {
			hasType = true
		}
		if attr.Key == "chain.step_count" && attr.Value == 3 {
			hasStepCount = true
		}
	}

	if !hasType {
		t.Error("Expected chain.type attribute")
	}
	if !hasStepCount {
		t.Error("Expected chain.step_count attribute")
	}
}

func TestStartToolSpan(t *testing.T) {
	provider := NewInMemoryProvider(DefaultConfig())
	SetGlobalTracerProvider(provider)

	ctx := context.Background()
	ctx, span := StartToolSpan(ctx, "http_request")

	if span == nil {
		t.Fatal("Expected span to be non-nil")
	}

	span.End()

	spans := provider.GetSpans()
	if len(spans) != 1 {
		t.Errorf("Expected 1 span, got %d", len(spans))
	}

	spanData := spans[0]
	if spanData.Name != ToolOperationName {
		t.Errorf("Expected span name '%s', got %s", ToolOperationName, spanData.Name)
	}

	// Check attributes
	hasToolName := false
	for _, attr := range spanData.Attributes {
		if attr.Key == "tool.name" && attr.Value == "http_request" {
			hasToolName = true
		}
	}

	if !hasToolName {
		t.Error("Expected tool.name attribute")
	}
}

func TestRecordLLMTokens(t *testing.T) {
	provider := NewInMemoryProvider(DefaultConfig())
	SetGlobalTracerProvider(provider)

	ctx := context.Background()
	ctx, span := StartLLMSpan(ctx, "openai", "gpt-3.5-turbo")

	RecordLLMTokens(span, 100, 50, 150)
	span.End()

	spans := provider.GetSpans()
	spanData := spans[0]

	// Check token attributes
	hasPromptTokens := false
	hasCompletionTokens := false
	hasTotalTokens := false

	for _, attr := range spanData.Attributes {
		if attr.Key == "llm.tokens.prompt" && attr.Value == 100 {
			hasPromptTokens = true
		}
		if attr.Key == "llm.tokens.completion" && attr.Value == 50 {
			hasCompletionTokens = true
		}
		if attr.Key == "llm.tokens.total" && attr.Value == 150 {
			hasTotalTokens = true
		}
	}

	if !hasPromptTokens {
		t.Error("Expected llm.tokens.prompt attribute")
	}
	if !hasCompletionTokens {
		t.Error("Expected llm.tokens.completion attribute")
	}
	if !hasTotalTokens {
		t.Error("Expected llm.tokens.total attribute")
	}
}

func TestRecordLLMDuration(t *testing.T) {
	provider := NewInMemoryProvider(DefaultConfig())
	SetGlobalTracerProvider(provider)

	ctx := context.Background()
	ctx, span := StartLLMSpan(ctx, "openai", "gpt-3.5-turbo")

	duration := 500 * time.Millisecond
	RecordLLMDuration(span, duration)
	span.End()

	spans := provider.GetSpans()
	spanData := spans[0]

	// Check duration attribute
	hasDuration := false
	for _, attr := range spanData.Attributes {
		if attr.Key == "llm.duration_ms" && attr.Value == int64(500) {
			hasDuration = true
		}
	}

	if !hasDuration {
		t.Error("Expected llm.duration_ms attribute")
	}
}

func TestRecordEmbeddingTokens(t *testing.T) {
	provider := NewInMemoryProvider(DefaultConfig())
	SetGlobalTracerProvider(provider)

	ctx := context.Background()
	ctx, span := StartEmbeddingSpan(ctx, "openai", "text-embedding-ada-002", 3)

	RecordEmbeddingTokens(span, 75)
	span.End()

	spans := provider.GetSpans()
	spanData := spans[0]

	// Check tokens used attribute
	hasTokensUsed := false
	for _, attr := range spanData.Attributes {
		if attr.Key == "embedding.tokens_used" && attr.Value == 75 {
			hasTokensUsed = true
		}
	}

	if !hasTokensUsed {
		t.Error("Expected embedding.tokens_used attribute")
	}
}

func TestRecordVectorStoreResults(t *testing.T) {
	provider := NewInMemoryProvider(DefaultConfig())
	SetGlobalTracerProvider(provider)

	ctx := context.Background()
	ctx, span := StartVectorStoreSpan(ctx, "weaviate", "query")

	RecordVectorStoreResults(span, 10)
	span.End()

	spans := provider.GetSpans()
	spanData := spans[0]

	// Check result count attribute
	hasResultCount := false
	for _, attr := range spanData.Attributes {
		if attr.Key == "vectorstore.result_count" && attr.Value == 10 {
			hasResultCount = true
		}
	}

	if !hasResultCount {
		t.Error("Expected vectorstore.result_count attribute")
	}
}

func TestRecordChainResult(t *testing.T) {
	provider := NewInMemoryProvider(DefaultConfig())
	SetGlobalTracerProvider(provider)

	ctx := context.Background()
	ctx, span := StartChainSpan(ctx, "sequential", 3)

	stepResults := []bool{true, true, false}
	RecordChainResult(span, false, stepResults)
	span.End()

	spans := provider.GetSpans()
	spanData := spans[0]

	// Check chain result attributes
	hasSuccess := false
	hasCompletedSteps := false

	for _, attr := range spanData.Attributes {
		if attr.Key == "chain.success" && attr.Value == false {
			hasSuccess = true
		}
		if attr.Key == "chain.completed_steps" && attr.Value == 2 {
			hasCompletedSteps = true
		}
	}

	if !hasSuccess {
		t.Error("Expected chain.success attribute")
	}
	if !hasCompletedSteps {
		t.Error("Expected chain.completed_steps attribute")
	}
}

func TestRecordToolResult(t *testing.T) {
	provider := NewInMemoryProvider(DefaultConfig())
	SetGlobalTracerProvider(provider)

	ctx := context.Background()
	ctx, span := StartToolSpan(ctx, "http_request")

	RecordToolResult(span, true, 1024)
	span.End()

	spans := provider.GetSpans()
	spanData := spans[0]

	// Check tool result attributes
	hasSuccess := false
	hasOutputSize := false

	for _, attr := range spanData.Attributes {
		if attr.Key == "tool.success" && attr.Value == true {
			hasSuccess = true
		}
		if attr.Key == "tool.output_size" && attr.Value == 1024 {
			hasOutputSize = true
		}
	}

	if !hasSuccess {
		t.Error("Expected tool.success attribute")
	}
	if !hasOutputSize {
		t.Error("Expected tool.output_size attribute")
	}
}

func TestCountTrue(t *testing.T) {
	tests := []struct {
		input    []bool
		expected int
	}{
		{[]bool{}, 0},
		{[]bool{true}, 1},
		{[]bool{false}, 0},
		{[]bool{true, false, true}, 2},
		{[]bool{false, false, false}, 0},
		{[]bool{true, true, true}, 3},
	}

	for _, tt := range tests {
		result := countTrue(tt.input)
		if result != tt.expected {
			t.Errorf("countTrue(%v) = %d, expected %d", tt.input, result, tt.expected)
		}
	}
}

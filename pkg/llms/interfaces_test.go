package llms

import (
	"testing"
	"time"
)

func TestWithTemperature(t *testing.T) {
	opts := &CallOptions{}
	WithTemperature(0.7)(opts)

	if opts.Temperature == nil {
		t.Fatal("Temperature should not be nil")
	}
	if *opts.Temperature != 0.7 {
		t.Errorf("Expected temperature 0.7, got %f", *opts.Temperature)
	}
}

func TestWithMaxTokens(t *testing.T) {
	opts := &CallOptions{}
	WithMaxTokens(1000)(opts)

	if opts.MaxTokens == nil {
		t.Fatal("MaxTokens should not be nil")
	}
	if *opts.MaxTokens != 1000 {
		t.Errorf("Expected max tokens 1000, got %d", *opts.MaxTokens)
	}
}

func TestWithJSONOutput(t *testing.T) {
	opts := &CallOptions{}
	WithJSONOutput()(opts)

	if opts.ResponseFormat == nil {
		t.Fatal("ResponseFormat should not be nil")
	}
	if opts.ResponseFormat.Type != "json_object" {
		t.Errorf("Expected response format type 'json_object', got %s", opts.ResponseFormat.Type)
	}
}

func TestWithJSONSchema(t *testing.T) {
	schema := &JSONSchema{
		Name:        "test_schema",
		Description: "Test schema",
		Schema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"name": map[string]interface{}{
					"type": "string",
				},
			},
		},
		Strict: true,
	}

	opts := &CallOptions{}
	WithJSONSchema(schema)(opts)

	if opts.ResponseFormat == nil {
		t.Fatal("ResponseFormat should not be nil")
	}
	if opts.ResponseFormat.Type != "json_schema" {
		t.Errorf("Expected response format type 'json_schema', got %s", opts.ResponseFormat.Type)
	}
	if opts.ResponseFormat.JSONSchema == nil {
		t.Fatal("JSONSchema should not be nil")
	}
	if opts.ResponseFormat.JSONSchema.Name != "test_schema" {
		t.Errorf("Expected schema name 'test_schema', got %s", opts.ResponseFormat.JSONSchema.Name)
	}
}

func TestApplyOptions(t *testing.T) {
	opts := ApplyOptions(
		WithTemperature(0.8),
		WithMaxTokens(500),
		WithSystemPrompt("You are a helpful assistant"),
	)

	if opts.Temperature == nil || *opts.Temperature != 0.8 {
		t.Error("Temperature not applied correctly")
	}
	if opts.MaxTokens == nil || *opts.MaxTokens != 500 {
		t.Error("MaxTokens not applied correctly")
	}
	if opts.SystemPrompt != "You are a helpful assistant" {
		t.Error("SystemPrompt not applied correctly")
	}
}

func TestTokenUsage(t *testing.T) {
	usage := TokenUsage{
		PromptTokens:     100,
		CompletionTokens: 200,
		TotalTokens:      300,
	}

	if usage.PromptTokens != 100 {
		t.Errorf("Expected prompt tokens 100, got %d", usage.PromptTokens)
	}
	if usage.CompletionTokens != 200 {
		t.Errorf("Expected completion tokens 200, got %d", usage.CompletionTokens)
	}
	if usage.TotalTokens != 300 {
		t.Errorf("Expected total tokens 300, got %d", usage.TotalTokens)
	}
}

func TestResponse(t *testing.T) {
	response := Response{
		Text: "Hello, world!",
		TokensUsed: TokenUsage{
			PromptTokens:     10,
			CompletionTokens: 5,
			TotalTokens:      15,
		},
		Model:        "test-model",
		Provider:     "test-provider",
		Duration:     100 * time.Millisecond,
		FinishReason: "stop",
		Metadata: map[string]any{
			"test": "value",
		},
	}

	if response.Text != "Hello, world!" {
		t.Errorf("Expected text 'Hello, world!', got %s", response.Text)
	}
	if response.Model != "test-model" {
		t.Errorf("Expected model 'test-model', got %s", response.Model)
	}
	if response.Provider != "test-provider" {
		t.Errorf("Expected provider 'test-provider', got %s", response.Provider)
	}
	if response.Duration != 100*time.Millisecond {
		t.Errorf("Expected duration 100ms, got %v", response.Duration)
	}
}

func TestToken(t *testing.T) {
	token := Token{
		Text:         "Hello",
		IsComplete:   false,
		TokenIndex:   0,
		FinishReason: "",
		Metadata: map[string]any{
			"confidence": 0.95,
		},
	}

	if token.Text != "Hello" {
		t.Errorf("Expected text 'Hello', got %s", token.Text)
	}
	if token.IsComplete {
		t.Error("Expected IsComplete to be false")
	}
	if token.TokenIndex != 0 {
		t.Errorf("Expected token index 0, got %d", token.TokenIndex)
	}
}

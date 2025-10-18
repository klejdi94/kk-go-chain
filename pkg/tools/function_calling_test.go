package tools

import (
	"context"
	"testing"

	"github.com/klejdi94/kk-go-chain/pkg/llms"
)

type mockLLMForFunctionCalling struct {
	response string
	err      error
}

func (m *mockLLMForFunctionCalling) Generate(ctx context.Context, prompt string, opts ...llms.Option) (llms.Response, error) {
	if m.err != nil {
		return llms.Response{}, m.err
	}
	return llms.Response{Text: m.response}, nil
}

func (m *mockLLMForFunctionCalling) Stream(ctx context.Context, prompt string, opts ...llms.Option) (<-chan llms.Token, error) {
	ch := make(chan llms.Token)
	close(ch)
	return ch, nil
}

func (m *mockLLMForFunctionCalling) Close() error {
	return nil
}

func (m *mockLLMForFunctionCalling) GetModel() string {
	return "mock-model"
}

func (m *mockLLMForFunctionCalling) GetProvider() string {
	return "mock-provider"
}

func TestNewFunctionCallExecutor(t *testing.T) {
	registry := NewRegistry()
	llm := &mockLLMForFunctionCalling{}

	executor := NewFunctionCallExecutor(registry, llm)

	if executor == nil {
		t.Fatal("Expected non-nil executor")
	}
	if executor.registry != registry {
		t.Error("Expected registry to be set")
	}
	if executor.llm != llm {
		t.Error("Expected LLM to be set")
	}
}

func TestFunctionCallExecutor_SelectAndExecuteTools(t *testing.T) {
	registry := NewRegistry()

	httpTool := NewHTTPTool()
	registry.Register(httpTool)

	t.Run("successful tool selection and execution", func(t *testing.T) {
		llm := &mockLLMForFunctionCalling{
			response: `[{"name": "http_request", "arguments": {"url": "https://api.example.com", "method": "GET"}}]`,
		}

		executor := NewFunctionCallExecutor(registry, llm)

		responses, err := executor.SelectAndExecuteTools(context.Background(), "Make a GET request to https://api.example.com")

		if err != nil {
			t.Errorf("Unexpected error: %v", err)
		}

		if len(responses) != 1 {
			t.Errorf("Expected 1 response, got %d", len(responses))
		}

		if responses[0].Name != "http_request" {
			t.Errorf("Expected tool name 'http_request', got %s", responses[0].Name)
		}
	})

	t.Run("empty tool selection", func(t *testing.T) {
		llm := &mockLLMForFunctionCalling{
			response: `[]`,
		}

		executor := NewFunctionCallExecutor(registry, llm)

		responses, err := executor.SelectAndExecuteTools(context.Background(), "Do nothing")

		if err != nil {
			t.Errorf("Unexpected error: %v", err)
		}

		if len(responses) != 0 {
			t.Errorf("Expected 0 responses, got %d", len(responses))
		}
	})

	t.Run("invalid JSON response", func(t *testing.T) {
		llm := &mockLLMForFunctionCalling{
			response: `invalid json`,
		}

		executor := NewFunctionCallExecutor(registry, llm)

		responses, err := executor.SelectAndExecuteTools(context.Background(), "Make an http request")

		if err != nil {
			t.Errorf("Unexpected error: %v", err)
		}

		if len(responses) == 0 {
			t.Error("Expected fallback execution")
		}
	})
}

func TestFunctionCallExecutor_buildToolDescriptions(t *testing.T) {
	registry := NewRegistry()
	httpTool := NewHTTPTool()
	registry.Register(httpTool)

	llm := &mockLLMForFunctionCalling{}
	executor := NewFunctionCallExecutor(registry, llm)

	tools := []string{"http_request"}
	description := executor.buildToolDescriptions(tools)

	if description == "" {
		t.Error("Expected non-empty description")
	}

	if !contains(description, "http_request") {
		t.Error("Expected description to contain 'http_request'")
	}
}

func TestFunctionCallExecutor_parseFunctionCalls(t *testing.T) {
	registry := NewRegistry()
	llm := &mockLLMForFunctionCalling{}
	executor := NewFunctionCallExecutor(registry, llm)

	t.Run("valid JSON", func(t *testing.T) {
		json := `[{"name": "http_request", "arguments": {"url": "test"}}]`

		calls, err := executor.parseFunctionCalls(json)

		if err != nil {
			t.Errorf("Unexpected error: %v", err)
		}

		if len(calls) != 1 {
			t.Errorf("Expected 1 call, got %d", len(calls))
		}

		if calls[0].Name != "http_request" {
			t.Errorf("Expected name 'http_request', got %s", calls[0].Name)
		}
	})

	t.Run("empty array", func(t *testing.T) {
		json := `[]`

		calls, err := executor.parseFunctionCalls(json)

		if err != nil {
			t.Errorf("Unexpected error: %v", err)
		}

		if len(calls) != 0 {
			t.Errorf("Expected 0 calls, got %d", len(calls))
		}
	})

	t.Run("invalid JSON", func(t *testing.T) {
		json := `invalid`

		_, err := executor.parseFunctionCalls(json)

		if err == nil {
			t.Error("Expected error for invalid JSON")
		}
	})
}

func TestFunctionCallExecutor_isToolRelevant(t *testing.T) {
	registry := NewRegistry()
	llm := &mockLLMForFunctionCalling{}
	executor := NewFunctionCallExecutor(registry, llm)

	def := ToolDefinition{
		Name:        "http",
		Description: "Make HTTP requests",
	}

	tests := []struct {
		name     string
		request  string
		expected bool
	}{
		{"exact name match", "use http tool", true},
		{"keyword match", "make an api request", true},
		{"no match", "calculate math", false},
		{"description match", "make HTTP requests", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := executor.isToolRelevant(tt.request, def)
			if result != tt.expected {
				t.Errorf("Expected %t, got %t for request: %s", tt.expected, result, tt.request)
			}
		})
	}
}

func TestFunctionCallExecutor_extractURL(t *testing.T) {
	registry := NewRegistry()
	llm := &mockLLMForFunctionCalling{}
	executor := NewFunctionCallExecutor(registry, llm)

	tests := []struct {
		name     string
		request  string
		expected string
	}{
		{"http URL", "fetch data from http://example.com", "http://example.com"},
		{"https URL", "get https://api.test.com/data", "https://api.test.com/data"},
		{"no URL", "just some text", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := executor.extractURL(tt.request)
			if result != tt.expected {
				t.Errorf("Expected %s, got %s", tt.expected, result)
			}
		})
	}
}

func TestFunctionCallExecutor_extractHTTPMethod(t *testing.T) {
	registry := NewRegistry()
	llm := &mockLLMForFunctionCalling{}
	executor := NewFunctionCallExecutor(registry, llm)

	tests := []struct {
		name     string
		request  string
		expected string
	}{
		{"POST method", "make a post request", "POST"},
		{"GET method", "get the data", "GET"},
		{"PUT method", "put the file", "PUT"},
		{"no method", "make a request", "GET"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := executor.extractHTTPMethod(tt.request)
			if result != tt.expected {
				t.Errorf("Expected %s, got %s", tt.expected, result)
			}
		})
	}
}

func TestFunctionCallExecutor_extractCommand(t *testing.T) {
	registry := NewRegistry()
	llm := &mockLLMForFunctionCalling{}
	executor := NewFunctionCallExecutor(registry, llm)

	tests := []struct {
		name     string
		request  string
		expected string
	}{
		{"run command", "run ls -la", "ls -la"},
		{"execute command", "execute echo hello", "echo hello"},
		{"no command", "just text", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := executor.extractCommand(tt.request)
			if result != tt.expected {
				t.Errorf("Expected %s, got %s", tt.expected, result)
			}
		})
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(substr) == 0 ||
		(len(s) > len(substr) && (s[:len(substr)] == substr || s[len(s)-len(substr):] == substr ||
			containsInMiddle(s, substr))))
}

func containsInMiddle(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

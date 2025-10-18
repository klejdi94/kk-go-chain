package tools

import (
	"context"
	"testing"
)

func TestNewToolSelector(t *testing.T) {
	registry := NewRegistry()
	llm := &mockLLMForFunctionCalling{}

	selector := NewToolSelector(registry, llm)

	if selector == nil {
		t.Fatal("Expected non-nil selector")
	}
	if selector.registry != registry {
		t.Error("Expected registry to be set")
	}
	if selector.llm != llm {
		t.Error("Expected LLM to be set")
	}
}

func TestToolSelector_SelectTools(t *testing.T) {
	registry := NewRegistry()
	httpTool := NewHTTPTool()
	registry.Register(httpTool)

	t.Run("successful selection", func(t *testing.T) {
		llm := &mockLLMForFunctionCalling{
			response: `{
				"recommendations": [
					{
						"name": "http_request",
						"confidence": 0.9,
						"reasoning": "User wants to make HTTP request",
						"parameters": {"url": "https://api.example.com", "method": "GET"},
						"order": 1
					}
				],
				"execution_plan": "Make HTTP GET request",
				"confidence": 0.85
			}`,
		}

		selector := NewToolSelector(registry, llm)

		result, err := selector.SelectTools(context.Background(), "Make a GET request to https://api.example.com")

		if err != nil {
			t.Errorf("Unexpected error: %v", err)
		}

		if len(result.Recommendations) != 1 {
			t.Errorf("Expected 1 recommendation, got %d", len(result.Recommendations))
		}

		if result.Recommendations[0].Name != "http_request" {
			t.Errorf("Expected tool name 'http_request', got %s", result.Recommendations[0].Name)
		}

		if result.Confidence != 0.85 {
			t.Errorf("Expected confidence 0.85, got %f", result.Confidence)
		}
	})

	t.Run("invalid JSON response", func(t *testing.T) {
		llm := &mockLLMForFunctionCalling{
			response: `invalid json`,
		}

		selector := NewToolSelector(registry, llm)

		result, err := selector.SelectTools(context.Background(), "Make a request")

		if err != nil {
			t.Errorf("Unexpected error: %v", err)
		}

		if result == nil {
			t.Error("Expected fallback result")
		}

		if result.Confidence > 0.5 {
			t.Errorf("Expected low confidence for fallback, got %f", result.Confidence)
		}
	})

	t.Run("no tools available", func(t *testing.T) {
		emptyRegistry := NewRegistry()
		llm := &mockLLMForFunctionCalling{}

		selector := NewToolSelector(emptyRegistry, llm)

		_, err := selector.SelectTools(context.Background(), "Do something")

		if err == nil {
			t.Error("Expected error when no tools available")
		}
	})
}

func TestToolSelector_buildToolSpecifications(t *testing.T) {
	registry := NewRegistry()
	httpTool := NewHTTPTool()
	registry.Register(httpTool)

	llm := &mockLLMForFunctionCalling{}
	selector := NewToolSelector(registry, llm)

	specs := selector.buildToolSpecifications([]string{"http_request"})

	if specs == "" {
		t.Error("Expected non-empty specifications")
	}

	if !contains(specs, "http_request") {
		t.Error("Expected specifications to contain 'http_request'")
	}

	if !contains(specs, "url") {
		t.Error("Expected specifications to contain parameter 'url'")
	}
}

func TestToolSelector_calculateFallbackConfidence(t *testing.T) {
	registry := NewRegistry()
	llm := &mockLLMForFunctionCalling{}
	selector := NewToolSelector(registry, llm)

	def := ToolDefinition{
		Name:        "http",
		Description: "Make HTTP requests to web APIs",
	}

	tests := []struct {
		name    string
		request string
		minConf float64
		maxConf float64
	}{
		{"exact match", "use http tool", 0.7, 1.0},
		{"keyword match", "make api request", 0.1, 0.5},
		{"no match", "calculate numbers", 0.0, 0.1},
		{"description match", "web API call", 0.2, 0.6},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			confidence := selector.calculateFallbackConfidence(tt.request, def)

			if confidence < tt.minConf || confidence > tt.maxConf {
				t.Errorf("Expected confidence between %f and %f, got %f", tt.minConf, tt.maxConf, confidence)
			}
		})
	}
}

func TestToolSelector_getToolKeywords(t *testing.T) {
	registry := NewRegistry()
	llm := &mockLLMForFunctionCalling{}
	selector := NewToolSelector(registry, llm)

	tests := []struct {
		toolName string
		expected []string
	}{
		{"http", []string{"api", "request", "get", "post", "web", "url", "endpoint"}},
		{"shell", []string{"command", "execute", "run", "bash", "terminal", "cmd"}},
		{"file", []string{"file", "read", "write", "save", "load", "document", "text"}},
		{"json", []string{"json", "parse", "data", "object", "format", "stringify"}},
		{"unknown", []string{}},
	}

	for _, tt := range tests {
		t.Run(tt.toolName, func(t *testing.T) {
			keywords := selector.getToolKeywords(tt.toolName)

			if len(keywords) != len(tt.expected) {
				t.Errorf("Expected %d keywords, got %d", len(tt.expected), len(keywords))
			}

			for i, expected := range tt.expected {
				if i < len(keywords) && keywords[i] != expected {
					t.Errorf("Expected keyword %s, got %s", expected, keywords[i])
				}
			}
		})
	}
}

func TestToolSelector_extractURLFromRequest(t *testing.T) {
	registry := NewRegistry()
	llm := &mockLLMForFunctionCalling{}
	selector := NewToolSelector(registry, llm)

	tests := []struct {
		name     string
		request  string
		expected string
	}{
		{"http URL", "fetch from http://example.com", "http://example.com"},
		{"https URL", "get https://api.test.com", "https://api.test.com"},
		{"no URL", "just text", ""},
		{"multiple URLs", "http://first.com and https://second.com", "http://first.com"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := selector.extractURLFromRequest(tt.request)
			if result != tt.expected {
				t.Errorf("Expected %s, got %s", tt.expected, result)
			}
		})
	}
}

func TestToolSelector_extractCommandFromRequest(t *testing.T) {
	registry := NewRegistry()
	llm := &mockLLMForFunctionCalling{}
	selector := NewToolSelector(registry, llm)

	tests := []struct {
		name     string
		request  string
		expected string
	}{
		{"run command", "run ls -la", "ls -la"},
		{"execute command", "execute echo hello world", "echo hello world"},
		{"command keyword", "command pwd", "pwd"},
		{"no command", "just text", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := selector.extractCommandFromRequest(tt.request)
			if result != tt.expected {
				t.Errorf("Expected %s, got %s", tt.expected, result)
			}
		})
	}
}

func TestToolSelector_extractPathFromRequest(t *testing.T) {
	registry := NewRegistry()
	llm := &mockLLMForFunctionCalling{}
	selector := NewToolSelector(registry, llm)

	tests := []struct {
		name     string
		request  string
		expected string
	}{
		{"unix path", "read file /home/user/file.txt", "/home/user/file.txt"},
		{"windows path", "save to C:\\Users\\file.json", "C:\\Users\\file.json"},
		{"relative path", "load ./config.txt", "./config.txt"},
		{"no path", "just text", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := selector.extractPathFromRequest(tt.request)
			if result != tt.expected {
				t.Errorf("Expected %s, got %s", tt.expected, result)
			}
		})
	}
}

func TestToolSelector_extractDataFromRequest(t *testing.T) {
	registry := NewRegistry()
	llm := &mockLLMForFunctionCalling{}
	selector := NewToolSelector(registry, llm)

	tests := []struct {
		name     string
		request  string
		expected string
	}{
		{"JSON object", `parse {"name": "test", "value": 123}`, `{"name": "test", "value": 123}`},
		{"nested JSON", `handle {"user": {"id": 1}} data`, `{"user": {"id": 1}}`},
		{"no JSON", "just text", ""},
		{"incomplete JSON", "parse {incomplete", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := selector.extractDataFromRequest(tt.request)
			if result != tt.expected {
				t.Errorf("Expected %s, got %s", tt.expected, result)
			}
		})
	}
}

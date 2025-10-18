package tools

import (
	"context"
	"testing"
	"time"

	"github.com/klejdi94/kk-go-chain/pkg/tracing"
)

type mockTracerProvider struct{}

func (m *mockTracerProvider) Tracer(name string, opts ...tracing.TracerOption) tracing.Tracer {
	return &mockTracer{}
}

func (m *mockTracerProvider) Shutdown(ctx context.Context) error {
	return nil
}

type mockTracer struct{}

func (m *mockTracer) Start(ctx context.Context, name string, opts ...tracing.SpanOption) (context.Context, tracing.Span) {
	return ctx, &mockSpan{}
}

type mockSpan struct{}

func (m *mockSpan) End()                                                    {}
func (m *mockSpan) Context() context.Context                                { return context.Background() }
func (m *mockSpan) AddEvent(name string, attrs ...tracing.Attribute)        {}
func (m *mockSpan) RecordError(err error)                                   {}
func (m *mockSpan) SetStatus(status tracing.SpanStatus, description string) {}
func (m *mockSpan) SetAttributes(attrs ...tracing.Attribute)                {}
func (m *mockSpan) SetName(name string)                                     {}

func TestNewOrchestrator(t *testing.T) {
	registry := NewRegistry()
	llm := &mockLLMForFunctionCalling{}
	tracer := &mockTracerProvider{}

	orchestrator := NewOrchestrator(registry, llm, tracer)

	if orchestrator == nil {
		t.Fatal("Expected non-nil orchestrator")
	}
	if orchestrator.registry != registry {
		t.Error("Expected registry to be set")
	}
	if orchestrator.llm != llm {
		t.Error("Expected LLM to be set")
	}
	if orchestrator.tracer != tracer {
		t.Error("Expected tracer to be set")
	}
}

func TestDefaultOrchestratorConfig(t *testing.T) {
	config := DefaultOrchestratorConfig()

	if config.MaxRetries != 3 {
		t.Errorf("Expected MaxRetries 3, got %d", config.MaxRetries)
	}
	if config.RetryDelay != time.Second {
		t.Errorf("Expected RetryDelay 1s, got %v", config.RetryDelay)
	}
	if config.Timeout != 30*time.Second {
		t.Errorf("Expected Timeout 30s, got %v", config.Timeout)
	}
	if !config.EnableTracing {
		t.Error("Expected EnableTracing to be true")
	}
	if !config.EnableSummary {
		t.Error("Expected EnableSummary to be true")
	}
}

func TestOrchestrator_Execute(t *testing.T) {
	registry := NewRegistry()
	httpTool := NewHTTPTool()
	registry.Register(httpTool)

	t.Run("successful execution", func(t *testing.T) {
		llm := &mockLLMForFunctionCalling{
			response: `{
				"recommendations": [
					{
						"name": "http_request",
						"confidence": 0.9,
						"reasoning": "User wants HTTP request",
						"parameters": {"url": "https://httpbin.org/get", "method": "GET"},
						"order": 1
					}
				],
				"execution_plan": "Make HTTP GET request",
				"confidence": 0.85
			}`,
		}

		tracer := &mockTracerProvider{}
		orchestrator := NewOrchestrator(registry, llm, tracer)

		config := DefaultOrchestratorConfig()
		config.EnableSummary = false

		result, err := orchestrator.Execute(context.Background(), "Make a GET request to https://httpbin.org/get", config)

		if err != nil {
			t.Errorf("Unexpected error: %v", err)
		}

		if result == nil {
			t.Fatal("Expected non-nil result")
		}

		if result.Request != "Make a GET request to https://httpbin.org/get" {
			t.Errorf("Expected request to be preserved")
		}

		if result.Selection == nil {
			t.Error("Expected selection to be set")
		}

		if len(result.Executions) == 0 {
			t.Error("Expected at least one execution")
		}

		if result.Duration == 0 {
			t.Error("Expected non-zero duration")
		}
	})

	t.Run("no tools available", func(t *testing.T) {
		emptyRegistry := NewRegistry()
		llm := &mockLLMForFunctionCalling{}
		tracer := &mockTracerProvider{}

		orchestrator := NewOrchestrator(emptyRegistry, llm, tracer)

		config := DefaultOrchestratorConfig()

		_, err := orchestrator.Execute(context.Background(), "Do something", config)

		if err == nil {
			t.Error("Expected error when no tools available")
		}
	})

	t.Run("timeout handling", func(t *testing.T) {
		llm := &mockLLMForFunctionCalling{
			response: `{
				"recommendations": [],
				"execution_plan": "No tools needed",
				"confidence": 0.1
			}`,
		}

		tracer := &mockTracerProvider{}
		orchestrator := NewOrchestrator(registry, llm, tracer)

		config := DefaultOrchestratorConfig()
		config.Timeout = 1 * time.Millisecond

		result, err := orchestrator.Execute(context.Background(), "Quick task", config)

		if err != nil && result == nil {
			t.Error("Expected result even with timeout")
		}
	})
}

func TestOrchestrator_executeRecommendations(t *testing.T) {
	registry := NewRegistry()
	httpTool := NewHTTPTool()
	registry.Register(httpTool)

	llm := &mockLLMForFunctionCalling{}
	tracer := &mockTracerProvider{}
	orchestrator := NewOrchestrator(registry, llm, tracer)

	recommendations := []*ToolRecommendation{
		{
			Name:       "http_request",
			Confidence: 0.9,
			Parameters: map[string]interface{}{
				"url":    "https://httpbin.org/get",
				"method": "GET",
			},
			Order: 1,
		},
	}

	config := DefaultOrchestratorConfig()

	executions, err := orchestrator.executeRecommendations(context.Background(), recommendations, config)

	if err != nil {
		t.Errorf("Unexpected error: %v", err)
	}

	if len(executions) != 1 {
		t.Errorf("Expected 1 execution, got %d", len(executions))
	}

	if executions[0].Name != "http_request" {
		t.Errorf("Expected execution name 'http_request', got %s", executions[0].Name)
	}
}

func TestOrchestrator_isToolCritical(t *testing.T) {
	registry := NewRegistry()
	llm := &mockLLMForFunctionCalling{}
	tracer := &mockTracerProvider{}
	orchestrator := NewOrchestrator(registry, llm, tracer)

	tests := []struct {
		name         string
		confidence   float64
		order        int
		expectedCrit bool
	}{
		{"high confidence", 0.9, 2, true},
		{"first order", 0.5, 1, true},
		{"low confidence", 0.3, 3, false},
		{"medium confidence", 0.6, 2, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := &ToolRecommendation{
				Confidence: tt.confidence,
				Order:      tt.order,
			}

			result := orchestrator.isToolCritical(rec)
			if result != tt.expectedCrit {
				t.Errorf("Expected %t, got %t", tt.expectedCrit, result)
			}
		})
	}
}

func TestOrchestrator_allExecutionsSuccessful(t *testing.T) {
	registry := NewRegistry()
	llm := &mockLLMForFunctionCalling{}
	tracer := &mockTracerProvider{}
	orchestrator := NewOrchestrator(registry, llm, tracer)

	tests := []struct {
		name       string
		executions []*FunctionCallResponse
		expected   bool
	}{
		{
			name:       "all successful",
			executions: []*FunctionCallResponse{{Success: true}, {Success: true}},
			expected:   true,
		},
		{
			name:       "one failed",
			executions: []*FunctionCallResponse{{Success: true}, {Success: false}},
			expected:   false,
		},
		{
			name:       "empty executions",
			executions: []*FunctionCallResponse{},
			expected:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := orchestrator.allExecutionsSuccessful(tt.executions)
			if result != tt.expected {
				t.Errorf("Expected %t, got %t", tt.expected, result)
			}
		})
	}
}

func TestOrchestrator_GetAvailableTools(t *testing.T) {
	registry := NewRegistry()
	httpTool := NewHTTPTool()
	shellTool := NewShellTool([]string{"echo", "ls"})

	registry.Register(httpTool)
	registry.Register(shellTool)

	llm := &mockLLMForFunctionCalling{}
	tracer := &mockTracerProvider{}
	orchestrator := NewOrchestrator(registry, llm, tracer)

	tools := orchestrator.GetAvailableTools()

	if len(tools) != 2 {
		t.Errorf("Expected 2 tools, got %d", len(tools))
	}

	expectedTools := map[string]bool{"http_request": true, "shell_command": true}
	for _, tool := range tools {
		if !expectedTools[tool] {
			t.Errorf("Unexpected tool: %s", tool)
		}
	}
}

func TestOrchestrator_GetToolDefinition(t *testing.T) {
	registry := NewRegistry()
	httpTool := NewHTTPTool()
	registry.Register(httpTool)

	llm := &mockLLMForFunctionCalling{}
	tracer := &mockTracerProvider{}
	orchestrator := NewOrchestrator(registry, llm, tracer)

	t.Run("existing tool", func(t *testing.T) {
		def, err := orchestrator.GetToolDefinition("http_request")

		if err != nil {
			t.Errorf("Unexpected error: %v", err)
		}

		if def == nil {
			t.Fatal("Expected non-nil definition")
		}

		if def.Name != "http_request" {
			t.Errorf("Expected name 'http_request', got %s", def.Name)
		}
	})

	t.Run("non-existent tool", func(t *testing.T) {
		_, err := orchestrator.GetToolDefinition("nonexistent")

		if err == nil {
			t.Error("Expected error for non-existent tool")
		}
	})
}

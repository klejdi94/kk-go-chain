package tools

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

type mockTool struct {
	name       string
	definition ToolDefinition
	result     ToolResult
	err        error
}

func (m *mockTool) GetDefinition() ToolDefinition {
	return m.definition
}

func (m *mockTool) Execute(ctx context.Context, params map[string]interface{}) (ToolResult, error) {
	return m.result, m.err
}

func TestDefaultRegistry_Register(t *testing.T) {
	registry := NewRegistry()

	tool := &mockTool{
		name: "test_tool",
		definition: ToolDefinition{
			Name:        "test_tool",
			Description: "Test tool",
			Parameters: []ToolParameter{
				{Name: "param1", Type: "string", Required: true},
			},
		},
	}

	t.Run("successful registration", func(t *testing.T) {
		err := registry.Register(tool)
		if err != nil {
			t.Errorf("Expected no error, got %v", err)
		}

		// Verify tool is registered
		retrievedTool, exists := registry.Get("test_tool")
		if !exists {
			t.Error("Tool should exist after registration")
		}
		if retrievedTool != tool {
			t.Error("Retrieved tool should be the same as registered tool")
		}
	})

	t.Run("duplicate registration", func(t *testing.T) {
		err := registry.Register(tool)
		if err == nil {
			t.Error("Expected error for duplicate registration")
		}
		if err.Error() != "tool 'test_tool' already registered" {
			t.Errorf("Unexpected error message: %s", err.Error())
		}
	})

	t.Run("empty name registration", func(t *testing.T) {
		emptyNameTool := &mockTool{
			definition: ToolDefinition{
				Name: "",
			},
		}

		err := registry.Register(emptyNameTool)
		if err == nil {
			t.Error("Expected error for empty tool name")
		}
		if err.Error() != "tool name cannot be empty" {
			t.Errorf("Unexpected error message: %s", err.Error())
		}
	})
}

func TestDefaultRegistry_Get(t *testing.T) {
	registry := NewRegistry()

	tool := &mockTool{
		definition: ToolDefinition{
			Name: "existing_tool",
		},
	}

	registry.Register(tool)

	t.Run("get existing tool", func(t *testing.T) {
		retrievedTool, exists := registry.Get("existing_tool")
		if !exists {
			t.Error("Tool should exist")
		}
		if retrievedTool != tool {
			t.Error("Retrieved tool should match registered tool")
		}
	})

	t.Run("get non-existing tool", func(t *testing.T) {
		_, exists := registry.Get("non_existing_tool")
		if exists {
			t.Error("Non-existing tool should not exist")
		}
	})
}

func TestDefaultRegistry_List(t *testing.T) {
	registry := NewRegistry()

	tools := []*mockTool{
		{
			definition: ToolDefinition{
				Name:        "tool1",
				Description: "First tool",
			},
		},
		{
			definition: ToolDefinition{
				Name:        "tool2",
				Description: "Second tool",
			},
		},
	}

	for _, tool := range tools {
		registry.Register(tool)
	}

	definitions := registry.List()
	if len(definitions) != 2 {
		t.Errorf("Expected 2 tool definitions, got %d", len(definitions))
	}

	// Check that both tools are in the list
	foundTool1, foundTool2 := false, false
	for _, def := range definitions {
		if def.Name == "tool1" {
			foundTool1 = true
		}
		if def.Name == "tool2" {
			foundTool2 = true
		}
	}

	if !foundTool1 {
		t.Error("tool1 not found in list")
	}
	if !foundTool2 {
		t.Error("tool2 not found in list")
	}
}

func TestDefaultRegistry_Execute(t *testing.T) {
	registry := NewRegistry()

	t.Run("successful execution", func(t *testing.T) {
		tool := &mockTool{
			definition: ToolDefinition{
				Name: "success_tool",
				Parameters: []ToolParameter{
					{Name: "param1", Type: "string", Required: true},
				},
			},
			result: ToolResult{
				Output: "success",
			},
		}

		registry.Register(tool)

		params := map[string]interface{}{
			"param1": "test_value",
		}

		result, err := registry.Execute(context.Background(), "success_tool", params)
		if err != nil {
			t.Errorf("Expected no error, got %v", err)
		}
		if result.Output != "success" {
			t.Errorf("Expected output 'success', got %v", result.Output)
		}
	})

	t.Run("tool not found", func(t *testing.T) {
		_, err := registry.Execute(context.Background(), "non_existing_tool", nil)
		if err == nil {
			t.Error("Expected error for non-existing tool")
		}
		if err.Error() != "tool 'non_existing_tool' not found" {
			t.Errorf("Unexpected error message: %s", err.Error())
		}
	})

	t.Run("parameter validation failure", func(t *testing.T) {
		tool := &mockTool{
			definition: ToolDefinition{
				Name: "validation_tool",
				Parameters: []ToolParameter{
					{Name: "required_param", Type: "string", Required: true},
				},
			},
		}

		registry.Register(tool)

		params := map[string]interface{}{
			"wrong_param": "value",
		}

		result, err := registry.Execute(context.Background(), "validation_tool", params)
		if err == nil {
			t.Error("Expected validation error")
		}
		if result.Error == "" {
			t.Error("Expected error in result")
		}
	})

	t.Run("tool execution error", func(t *testing.T) {
		tool := &mockTool{
			definition: ToolDefinition{
				Name: "error_tool",
				Parameters: []ToolParameter{
					{Name: "param1", Type: "string", Required: true},
				},
			},
			result: ToolResult{
				Error: "execution failed",
			},
			err: errors.New("execution failed"),
		}

		registry.Register(tool)

		params := map[string]interface{}{
			"param1": "test",
		}

		result, err := registry.Execute(context.Background(), "error_tool", params)
		if err == nil {
			t.Error("Expected execution error")
		}
		if result.Error != "execution failed" {
			t.Errorf("Expected error 'execution failed', got %s", result.Error)
		}
	})
}

func TestDefaultRegistry_ConcurrentAccess(t *testing.T) {
	registry := NewRegistry()

	// Test concurrent registration and access
	done := make(chan bool, 10)

	// Start multiple goroutines registering tools
	for i := 0; i < 5; i++ {
		go func(id int) {
			tool := &mockTool{
				definition: ToolDefinition{
					Name: fmt.Sprintf("concurrent_tool_%d", id),
				},
			}
			registry.Register(tool)
			done <- true
		}(i)
	}

	// Start multiple goroutines accessing tools
	for i := 0; i < 5; i++ {
		go func(id int) {
			registry.Get(fmt.Sprintf("concurrent_tool_%d", id))
			registry.List()
			done <- true
		}(i)
	}

	// Wait for all goroutines to complete
	for i := 0; i < 10; i++ {
		<-done
	}

	// Verify all tools were registered
	definitions := registry.List()
	if len(definitions) != 5 {
		t.Errorf("Expected 5 tools, got %d", len(definitions))
	}
}

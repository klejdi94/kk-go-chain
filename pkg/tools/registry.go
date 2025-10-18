package tools

import (
	"context"
	"fmt"
	"sync"
)

type DefaultRegistry struct {
	mu    sync.RWMutex
	tools map[string]Tool
}

func NewRegistry() *DefaultRegistry {
	return &DefaultRegistry{
		tools: make(map[string]Tool),
	}
}

func (r *DefaultRegistry) Register(tool Tool) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	definition := tool.GetDefinition()
	if definition.Name == "" {
		return fmt.Errorf("tool name cannot be empty")
	}

	if _, exists := r.tools[definition.Name]; exists {
		return fmt.Errorf("tool '%s' already registered", definition.Name)
	}

	r.tools[definition.Name] = tool
	return nil
}

func (r *DefaultRegistry) Get(name string) (Tool, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	tool, exists := r.tools[name]
	return tool, exists
}

func (r *DefaultRegistry) List() []ToolDefinition {
	r.mu.RLock()
	defer r.mu.RUnlock()

	definitions := make([]ToolDefinition, 0, len(r.tools))
	for _, tool := range r.tools {
		definitions = append(definitions, tool.GetDefinition())
	}

	return definitions
}

func (r *DefaultRegistry) Execute(ctx context.Context, name string, params map[string]interface{}) (ToolResult, error) {
	tool, exists := r.Get(name)
	if !exists {
		return ToolResult{}, fmt.Errorf("tool '%s' not found", name)
	}

	definition := tool.GetDefinition()
	if err := ValidateParameters(params, definition); err != nil {
		return ToolResult{
			Error: err.Error(),
		}, err
	}

	return tool.Execute(ctx, params)
}

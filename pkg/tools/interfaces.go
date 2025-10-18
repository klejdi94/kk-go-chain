package tools

import (
	"context"
	"encoding/json"
)

type ToolResult struct {
	Output   interface{}    `json:"output"`
	Error    string         `json:"error,omitempty"`
	Metadata map[string]any `json:"metadata,omitempty"`
}

type ToolParameter struct {
	Name        string      `json:"name"`
	Type        string      `json:"type"`
	Description string      `json:"description"`
	Required    bool        `json:"required"`
	Default     interface{} `json:"default,omitempty"`
}

type ToolDefinition struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  []ToolParameter `json:"parameters"`
}

type Tool interface {
	GetDefinition() ToolDefinition
	Execute(ctx context.Context, params map[string]interface{}) (ToolResult, error)
}

type ToolRegistry interface {
	Register(tool Tool) error
	Get(name string) (Tool, bool)
	List() []ToolDefinition
	Execute(ctx context.Context, name string, params map[string]interface{}) (ToolResult, error)
}

type ToolCall struct {
	ID         string                 `json:"id"`
	Name       string                 `json:"name"`
	Parameters map[string]interface{} `json:"parameters"`
}

type ToolResponse struct {
	ID     string     `json:"id"`
	Result ToolResult `json:"result"`
}

func ValidateParameters(params map[string]interface{}, definition ToolDefinition) error {
	for _, param := range definition.Parameters {
		value, exists := params[param.Name]

		if param.Required && !exists {
			return &ValidationError{
				Parameter: param.Name,
				Message:   "required parameter missing",
			}
		}

		if exists && !isValidType(value, param.Type) {
			return &ValidationError{
				Parameter: param.Name,
				Message:   "invalid parameter type",
			}
		}
	}

	return nil
}

func isValidType(value interface{}, expectedType string) bool {
	switch expectedType {
	case "string":
		_, ok := value.(string)
		return ok
	case "number":
		switch value.(type) {
		case int, int32, int64, float32, float64:
			return true
		default:
			return false
		}
	case "boolean":
		_, ok := value.(bool)
		return ok
	case "object":
		_, ok := value.(map[string]interface{})
		return ok
	case "array":
		_, ok := value.([]interface{})
		return ok
	default:
		return true
	}
}

type ValidationError struct {
	Parameter string
	Message   string
}

func (e *ValidationError) Error() string {
	return "parameter '" + e.Parameter + "': " + e.Message
}

func SerializeToolCall(call ToolCall) ([]byte, error) {
	return json.Marshal(call)
}

func DeserializeToolCall(data []byte) (ToolCall, error) {
	var call ToolCall
	err := json.Unmarshal(data, &call)
	return call, err
}

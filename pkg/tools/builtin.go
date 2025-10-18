package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"
)

type HTTPTool struct {
	client *http.Client
}

func NewHTTPTool() *HTTPTool {
	return &HTTPTool{
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

func (t *HTTPTool) GetDefinition() ToolDefinition {
	return ToolDefinition{
		Name:        "http_request",
		Description: "Make HTTP requests to external APIs",
		Parameters: []ToolParameter{
			{Name: "url", Type: "string", Description: "Target URL", Required: true},
			{Name: "method", Type: "string", Description: "HTTP method", Required: false, Default: "GET"},
			{Name: "headers", Type: "object", Description: "HTTP headers", Required: false},
			{Name: "body", Type: "string", Description: "Request body", Required: false},
		},
	}
}

func (t *HTTPTool) Execute(ctx context.Context, params map[string]interface{}) (ToolResult, error) {
	url, _ := params["url"].(string)
	method, _ := params["method"].(string)
	if method == "" {
		method = "GET"
	}

	var body io.Reader
	if bodyStr, ok := params["body"].(string); ok && bodyStr != "" {
		body = strings.NewReader(bodyStr)
	}

	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return ToolResult{Error: err.Error()}, err
	}

	if headers, ok := params["headers"].(map[string]interface{}); ok {
		for key, value := range headers {
			if valueStr, ok := value.(string); ok {
				req.Header.Set(key, valueStr)
			}
		}
	}

	resp, err := t.client.Do(req)
	if err != nil {
		return ToolResult{Error: err.Error()}, err
	}
	defer resp.Body.Close()

	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return ToolResult{Error: err.Error()}, err
	}

	result := map[string]interface{}{
		"status_code": resp.StatusCode,
		"headers":     resp.Header,
		"body":        string(responseBody),
	}

	return ToolResult{Output: result}, nil
}

type ShellTool struct {
	allowedCommands []string
}

func NewShellTool(allowedCommands []string) *ShellTool {
	return &ShellTool{
		allowedCommands: allowedCommands,
	}
}

func (t *ShellTool) GetDefinition() ToolDefinition {
	return ToolDefinition{
		Name:        "shell_command",
		Description: "Execute shell commands",
		Parameters: []ToolParameter{
			{Name: "command", Type: "string", Description: "Command to execute", Required: true},
			{Name: "args", Type: "array", Description: "Command arguments", Required: false},
			{Name: "timeout", Type: "number", Description: "Timeout in seconds", Required: false, Default: 30},
		},
	}
}

func (t *ShellTool) Execute(ctx context.Context, params map[string]interface{}) (ToolResult, error) {
	command, _ := params["command"].(string)

	if len(t.allowedCommands) > 0 {
		allowed := false
		for _, allowedCmd := range t.allowedCommands {
			if command == allowedCmd {
				allowed = true
				break
			}
		}
		if !allowed {
			return ToolResult{Error: "command not allowed"}, fmt.Errorf("command '%s' not in allowed list", command)
		}
	}

	var args []string
	if argsInterface, ok := params["args"].([]interface{}); ok {
		for _, arg := range argsInterface {
			if argStr, ok := arg.(string); ok {
				args = append(args, argStr)
			}
		}
	}

	timeout := 30 * time.Second
	if timeoutFloat, ok := params["timeout"].(float64); ok {
		timeout = time.Duration(timeoutFloat) * time.Second
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, command, args...)
	output, err := cmd.CombinedOutput()

	result := map[string]interface{}{
		"output":    string(output),
		"exit_code": cmd.ProcessState.ExitCode(),
	}

	if err != nil {
		result["error"] = err.Error()
	}

	return ToolResult{Output: result}, nil
}

type FileTool struct {
	basePath string
}

func NewFileTool(basePath string) *FileTool {
	return &FileTool{basePath: basePath}
}

func (t *FileTool) GetDefinition() ToolDefinition {
	return ToolDefinition{
		Name:        "file_operations",
		Description: "Read and write files",
		Parameters: []ToolParameter{
			{Name: "operation", Type: "string", Description: "Operation: read, write, append", Required: true},
			{Name: "path", Type: "string", Description: "File path", Required: true},
			{Name: "content", Type: "string", Description: "Content to write", Required: false},
		},
	}
}

func (t *FileTool) Execute(ctx context.Context, params map[string]interface{}) (ToolResult, error) {
	operation, _ := params["operation"].(string)
	path, _ := params["path"].(string)

	if t.basePath != "" && !strings.HasPrefix(path, t.basePath) {
		return ToolResult{Error: "path outside allowed directory"}, fmt.Errorf("path '%s' outside base path", path)
	}

	switch operation {
	case "read":
		content, err := os.ReadFile(path)
		if err != nil {
			return ToolResult{Error: err.Error()}, err
		}
		return ToolResult{Output: string(content)}, nil

	case "write":
		content, _ := params["content"].(string)
		err := os.WriteFile(path, []byte(content), 0644)
		if err != nil {
			return ToolResult{Error: err.Error()}, err
		}
		return ToolResult{Output: "file written successfully"}, nil

	case "append":
		content, _ := params["content"].(string)
		file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
		if err != nil {
			return ToolResult{Error: err.Error()}, err
		}
		defer file.Close()

		_, err = file.WriteString(content)
		if err != nil {
			return ToolResult{Error: err.Error()}, err
		}
		return ToolResult{Output: "content appended successfully"}, nil

	default:
		return ToolResult{Error: "invalid operation"}, fmt.Errorf("operation '%s' not supported", operation)
	}
}

type JSONTool struct{}

func NewJSONTool() *JSONTool {
	return &JSONTool{}
}

func (t *JSONTool) GetDefinition() ToolDefinition {
	return ToolDefinition{
		Name:        "json_operations",
		Description: "Parse and manipulate JSON data",
		Parameters: []ToolParameter{
			{Name: "operation", Type: "string", Description: "Operation: parse, stringify, extract", Required: true},
			{Name: "data", Type: "string", Description: "JSON data", Required: true},
			{Name: "path", Type: "string", Description: "JSON path for extraction", Required: false},
		},
	}
}

func (t *JSONTool) Execute(ctx context.Context, params map[string]interface{}) (ToolResult, error) {
	operation, _ := params["operation"].(string)
	data, _ := params["data"].(string)

	switch operation {
	case "parse":
		var result interface{}
		err := json.Unmarshal([]byte(data), &result)
		if err != nil {
			return ToolResult{Error: err.Error()}, err
		}
		return ToolResult{Output: result}, nil

	case "stringify":
		var input interface{}
		err := json.Unmarshal([]byte(data), &input)
		if err != nil {
			return ToolResult{Error: err.Error()}, err
		}

		output, err := json.MarshalIndent(input, "", "  ")
		if err != nil {
			return ToolResult{Error: err.Error()}, err
		}
		return ToolResult{Output: string(output)}, nil

	case "extract":
		path, _ := params["path"].(string)
		var jsonData interface{}
		err := json.Unmarshal([]byte(data), &jsonData)
		if err != nil {
			return ToolResult{Error: err.Error()}, err
		}

		result := extractJSONPath(jsonData, path)
		return ToolResult{Output: result}, nil

	default:
		return ToolResult{Error: "invalid operation"}, fmt.Errorf("operation '%s' not supported", operation)
	}
}

func extractJSONPath(data interface{}, path string) interface{} {
	if path == "" {
		return data
	}

	parts := strings.Split(path, ".")
	current := data

	for _, part := range parts {
		if part == "" {
			continue
		}

		switch v := current.(type) {
		case map[string]interface{}:
			current = v[part]
		default:
			return nil
		}
	}

	return current
}

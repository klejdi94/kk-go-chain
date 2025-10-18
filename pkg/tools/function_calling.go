package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"github.com/klejdi94/kk-go-chain/pkg/llms"
)

type FunctionCallRequest struct {
	Name      string                 `json:"name"`
	Arguments map[string]interface{} `json:"arguments"`
}

type FunctionCallResponse struct {
	Name    string      `json:"name"`
	Result  interface{} `json:"result"`
	Error   string      `json:"error,omitempty"`
	Success bool        `json:"success"`
}

type FunctionCallExecutor struct {
	registry ToolRegistry
	llm      llms.LLM
}

func NewFunctionCallExecutor(registry ToolRegistry, llm llms.LLM) *FunctionCallExecutor {
	return &FunctionCallExecutor{
		registry: registry,
		llm:      llm,
	}
}

func (f *FunctionCallExecutor) SelectAndExecuteTools(ctx context.Context, userRequest string) ([]*FunctionCallResponse, error) {
	availableTools := f.registry.List()
	if len(availableTools) == 0 {
		return nil, fmt.Errorf("no tools available")
	}

	toolNames := f.extractToolNames(availableTools)
	toolDescriptions := f.buildToolDescriptions(toolNames)

	prompt := f.buildFunctionSelectionPrompt(userRequest, toolDescriptions)

	response, err := f.llm.Generate(ctx, prompt, llms.WithJSONOutput())
	if err != nil {
		return nil, fmt.Errorf("failed to generate tool selection: %w", err)
	}

	functionCalls, err := f.parseFunctionCalls(response.Text)
	if err != nil {
		log.Printf("Failed to parse function calls, attempting direct execution: %v", err)
		return f.attemptDirectExecution(ctx, userRequest, toolNames)
	}

	return f.executeFunctionCalls(ctx, functionCalls)
}

func (f *FunctionCallExecutor) extractToolNames(toolDefs []ToolDefinition) []string {
	var names []string
	for _, def := range toolDefs {
		names = append(names, def.Name)
	}
	return names
}

func (f *FunctionCallExecutor) buildToolDescriptions(tools []string) string {
	var descriptions []string

	for _, toolName := range tools {
		tool, exists := f.registry.Get(toolName)
		if !exists {
			continue
		}

		def := tool.GetDefinition()
		desc := fmt.Sprintf("- %s: %s", def.Name, def.Description)

		if len(def.Parameters) > 0 {
			var params []string
			for _, param := range def.Parameters {
				required := ""
				if param.Required {
					required = " (required)"
				}
				params = append(params, fmt.Sprintf("%s (%s)%s", param.Name, param.Type, required))
			}
			desc += fmt.Sprintf("\n  Parameters: %s", strings.Join(params, ", "))
		}

		descriptions = append(descriptions, desc)
	}

	return strings.Join(descriptions, "\n")
}

func (f *FunctionCallExecutor) buildFunctionSelectionPrompt(userRequest, toolDescriptions string) string {
	return fmt.Sprintf(`You are a function calling assistant. Based on the user's request, select and configure the appropriate tools to execute.

User Request: %s

Available Tools:
%s

Respond with a JSON array of function calls in this exact format:
[
  {
    "name": "tool_name",
    "arguments": {
      "param1": "value1",
      "param2": "value2"
    }
  }
]

Rules:
1. Only use tools that are listed above
2. Provide all required parameters for each tool
3. Use appropriate values based on the user's request
4. If multiple tools are needed, include them all in the array
5. If no tools are needed, return an empty array []

Response:`, userRequest, toolDescriptions)
}

func (f *FunctionCallExecutor) parseFunctionCalls(responseText string) ([]*FunctionCallRequest, error) {
	responseText = strings.TrimSpace(responseText)

	if responseText == "[]" {
		return []*FunctionCallRequest{}, nil
	}

	var functionCalls []*FunctionCallRequest
	if err := json.Unmarshal([]byte(responseText), &functionCalls); err != nil {
		return nil, fmt.Errorf("failed to parse function calls JSON: %w", err)
	}

	return functionCalls, nil
}

func (f *FunctionCallExecutor) executeFunctionCalls(ctx context.Context, calls []*FunctionCallRequest) ([]*FunctionCallResponse, error) {
	var responses []*FunctionCallResponse

	for _, call := range calls {
		response := &FunctionCallResponse{
			Name: call.Name,
		}

		result, err := f.registry.Execute(ctx, call.Name, call.Arguments)
		if err != nil {
			response.Error = err.Error()
			response.Success = false
			log.Printf("Function call failed: %s - %v", call.Name, err)
		} else {
			response.Result = result
			response.Success = true
			log.Printf("Function call succeeded: %s", call.Name)
		}

		responses = append(responses, response)
	}

	return responses, nil
}

func (f *FunctionCallExecutor) attemptDirectExecution(ctx context.Context, userRequest string, availableTools []string) ([]*FunctionCallResponse, error) {
	for _, toolName := range availableTools {
		tool, exists := f.registry.Get(toolName)
		if !exists {
			continue
		}

		def := tool.GetDefinition()

		if f.isToolRelevant(userRequest, def) {
			params := f.extractParametersFromRequest(userRequest, def)

			result, err := f.registry.Execute(ctx, toolName, params)
			response := &FunctionCallResponse{
				Name: toolName,
			}

			if err != nil {
				response.Error = err.Error()
				response.Success = false
			} else {
				response.Result = result
				response.Success = true
			}

			return []*FunctionCallResponse{response}, nil
		}
	}

	return nil, fmt.Errorf("no suitable tools found for request: %s", userRequest)
}

func (f *FunctionCallExecutor) isToolRelevant(userRequest string, def ToolDefinition) bool {
	request := strings.ToLower(userRequest)
	name := strings.ToLower(def.Name)
	description := strings.ToLower(def.Description)

	return strings.Contains(request, name) ||
		strings.Contains(description, request) ||
		f.containsKeywords(request, def)
}

func (f *FunctionCallExecutor) containsKeywords(request string, def ToolDefinition) bool {
	keywords := map[string][]string{
		"http":  {"http", "api", "request", "get", "post", "url", "web"},
		"shell": {"shell", "command", "execute", "run", "bash", "cmd"},
		"file":  {"file", "read", "write", "save", "load", "document"},
		"json":  {"json", "parse", "data", "object", "format"},
	}

	toolKeywords, exists := keywords[strings.ToLower(def.Name)]
	if !exists {
		return false
	}

	for _, keyword := range toolKeywords {
		if strings.Contains(request, keyword) {
			return true
		}
	}

	return false
}

func (f *FunctionCallExecutor) extractParametersFromRequest(userRequest string, def ToolDefinition) map[string]interface{} {
	params := make(map[string]interface{})

	switch strings.ToLower(def.Name) {
	case "http":
		if url := f.extractURL(userRequest); url != "" {
			params["url"] = url
		}
		if method := f.extractHTTPMethod(userRequest); method != "" {
			params["method"] = method
		}

	case "shell":
		if command := f.extractCommand(userRequest); command != "" {
			params["command"] = command
		}

	case "file":
		if path := f.extractFilePath(userRequest); path != "" {
			params["path"] = path
		}
		if operation := f.extractFileOperation(userRequest); operation != "" {
			params["operation"] = operation
		}

	case "json":
		if data := f.extractJSONData(userRequest); data != "" {
			params["data"] = data
		}
		if operation := f.extractJSONOperation(userRequest); operation != "" {
			params["operation"] = operation
		}
	}

	return params
}

func (f *FunctionCallExecutor) extractURL(request string) string {
	words := strings.Fields(request)
	for _, word := range words {
		if strings.HasPrefix(word, "http://") || strings.HasPrefix(word, "https://") {
			return word
		}
	}
	return ""
}

func (f *FunctionCallExecutor) extractHTTPMethod(request string) string {
	request = strings.ToLower(request)
	methods := []string{"get", "post", "put", "delete", "patch"}

	for _, method := range methods {
		if strings.Contains(request, method) {
			return strings.ToUpper(method)
		}
	}
	return "GET"
}

func (f *FunctionCallExecutor) extractCommand(request string) string {
	if idx := strings.Index(request, "run "); idx != -1 {
		return strings.TrimSpace(request[idx+4:])
	}
	if idx := strings.Index(request, "execute "); idx != -1 {
		return strings.TrimSpace(request[idx+8:])
	}
	return ""
}

func (f *FunctionCallExecutor) extractFilePath(request string) string {
	words := strings.Fields(request)
	for _, word := range words {
		if strings.Contains(word, "/") || strings.Contains(word, "\\") || strings.Contains(word, ".") {
			return word
		}
	}
	return ""
}

func (f *FunctionCallExecutor) extractFileOperation(request string) string {
	request = strings.ToLower(request)
	if strings.Contains(request, "read") || strings.Contains(request, "load") {
		return "read"
	}
	if strings.Contains(request, "write") || strings.Contains(request, "save") {
		return "write"
	}
	if strings.Contains(request, "append") {
		return "append"
	}
	return "read"
}

func (f *FunctionCallExecutor) extractJSONData(request string) string {
	if start := strings.Index(request, "{"); start != -1 {
		if end := strings.LastIndex(request, "}"); end != -1 && end > start {
			return request[start : end+1]
		}
	}
	return ""
}

func (f *FunctionCallExecutor) extractJSONOperation(request string) string {
	request = strings.ToLower(request)
	if strings.Contains(request, "parse") {
		return "parse"
	}
	if strings.Contains(request, "stringify") {
		return "stringify"
	}
	if strings.Contains(request, "extract") {
		return "extract"
	}
	return "parse"
}

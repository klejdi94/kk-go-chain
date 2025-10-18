package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"github.com/klejdi94/kk-go-chain/pkg/llms"
)

type ToolSelector struct {
	registry ToolRegistry
	llm      llms.LLM
}

type ToolRecommendation struct {
	Name       string                 `json:"name"`
	Confidence float64                `json:"confidence"`
	Reasoning  string                 `json:"reasoning"`
	Parameters map[string]interface{} `json:"parameters"`
	Order      int                    `json:"order"`
}

type SelectionResult struct {
	Recommendations []*ToolRecommendation `json:"recommendations"`
	ExecutionPlan   string                `json:"execution_plan"`
	Confidence      float64               `json:"confidence"`
}

func NewToolSelector(registry ToolRegistry, llm llms.LLM) *ToolSelector {
	return &ToolSelector{
		registry: registry,
		llm:      llm,
	}
}

func (s *ToolSelector) SelectTools(ctx context.Context, userRequest string) (*SelectionResult, error) {
	availableTools := s.registry.List()
	if len(availableTools) == 0 {
		return nil, fmt.Errorf("no tools available")
	}

	toolNames := s.extractToolNames(availableTools)
	toolSpecs := s.buildToolSpecifications(toolNames)

	prompt := s.buildSelectionPrompt(userRequest, toolSpecs)

	response, err := s.llm.Generate(ctx, prompt, llms.WithJSONOutput())
	if err != nil {
		return nil, fmt.Errorf("failed to generate tool selection: %w", err)
	}

	result, err := s.parseSelectionResult(response.Text)
	if err != nil {
		log.Printf("Failed to parse selection result: %v", err)
		return s.fallbackSelection(userRequest, toolNames), nil
	}

	return result, nil
}

func (s *ToolSelector) extractToolNames(toolDefs []ToolDefinition) []string {
	var names []string
	for _, def := range toolDefs {
		names = append(names, def.Name)
	}
	return names
}

func (s *ToolSelector) buildToolSpecifications(toolNames []string) string {
	var specs []string

	for _, name := range toolNames {
		tool, exists := s.registry.Get(name)
		if !exists {
			continue
		}

		def := tool.GetDefinition()
		spec := fmt.Sprintf(`{
  "name": "%s",
  "description": "%s",
  "parameters": [`, def.Name, def.Description)

		var paramSpecs []string
		for _, param := range def.Parameters {
			paramSpec := fmt.Sprintf(`    {
      "name": "%s",
      "type": "%s",
      "description": "%s",
      "required": %t
    }`, param.Name, param.Type, param.Description, param.Required)
			paramSpecs = append(paramSpecs, paramSpec)
		}

		spec += strings.Join(paramSpecs, ",\n")
		spec += "\n  ]\n}"

		specs = append(specs, spec)
	}

	return strings.Join(specs, ",\n")
}

func (s *ToolSelector) buildSelectionPrompt(userRequest, toolSpecs string) string {
	return fmt.Sprintf(`You are an intelligent tool selector. Analyze the user's request and recommend the best tools to accomplish their goal.

User Request: "%s"

Available Tools:
[%s]

Analyze the request and respond with a JSON object containing:
1. "recommendations": Array of recommended tools with confidence scores (0.0-1.0)
2. "execution_plan": Step-by-step plan explaining how to use the tools
3. "confidence": Overall confidence in the selection (0.0-1.0)

For each recommendation, include:
- "name": Tool name
- "confidence": How confident you are this tool is needed (0.0-1.0)
- "reasoning": Why this tool is recommended
- "parameters": Suggested parameter values based on the request
- "order": Execution order (1, 2, 3, etc.)

Example response format:
{
  "recommendations": [
    {
      "name": "http",
      "confidence": 0.9,
      "reasoning": "User wants to make an API call",
      "parameters": {"url": "https://api.example.com", "method": "GET"},
      "order": 1
    }
  ],
  "execution_plan": "1. Make HTTP GET request to the specified URL\n2. Process the response",
  "confidence": 0.85
}

Response:`, userRequest, toolSpecs)
}

func (s *ToolSelector) parseSelectionResult(responseText string) (*SelectionResult, error) {
	var result SelectionResult
	if err := json.Unmarshal([]byte(responseText), &result); err != nil {
		return nil, fmt.Errorf("failed to parse selection result: %w", err)
	}

	return &result, nil
}

func (s *ToolSelector) fallbackSelection(userRequest string, availableTools []string) *SelectionResult {
	var recommendations []*ToolRecommendation

	request := strings.ToLower(userRequest)

	for i, toolName := range availableTools {
		tool, exists := s.registry.Get(toolName)
		if !exists {
			continue
		}

		def := tool.GetDefinition()
		confidence := s.calculateFallbackConfidence(request, def)

		if confidence > 0.3 {
			recommendation := &ToolRecommendation{
				Name:       def.Name,
				Confidence: confidence,
				Reasoning:  fmt.Sprintf("Keyword match with %s functionality", def.Name),
				Parameters: s.extractBasicParameters(request, def),
				Order:      i + 1,
			}
			recommendations = append(recommendations, recommendation)
		}
	}

	if len(recommendations) == 0 {
		recommendations = append(recommendations, &ToolRecommendation{
			Name:       availableTools[0],
			Confidence: 0.2,
			Reasoning:  "Default fallback selection",
			Parameters: make(map[string]interface{}),
			Order:      1,
		})
	}

	return &SelectionResult{
		Recommendations: recommendations,
		ExecutionPlan:   "Execute tools in the recommended order based on keyword matching",
		Confidence:      0.4,
	}
}

func (s *ToolSelector) calculateFallbackConfidence(request string, def ToolDefinition) float64 {
	score := 0.0

	toolName := strings.ToLower(def.Name)
	description := strings.ToLower(def.Description)

	if strings.Contains(request, toolName) {
		score += 0.8
	}

	keywords := s.getToolKeywords(toolName)
	for _, keyword := range keywords {
		if strings.Contains(request, keyword) {
			score += 0.2
		}
	}

	if strings.Contains(description, request) || strings.Contains(request, description) {
		score += 0.3
	}

	if score > 1.0 {
		score = 1.0
	}

	return score
}

func (s *ToolSelector) getToolKeywords(toolName string) []string {
	keywords := map[string][]string{
		"http":  {"api", "request", "get", "post", "web", "url", "endpoint"},
		"shell": {"command", "execute", "run", "bash", "terminal", "cmd"},
		"file":  {"file", "read", "write", "save", "load", "document", "text"},
		"json":  {"json", "parse", "data", "object", "format", "stringify"},
	}

	if kw, exists := keywords[toolName]; exists {
		return kw
	}

	return []string{}
}

func (s *ToolSelector) extractBasicParameters(request string, def ToolDefinition) map[string]interface{} {
	params := make(map[string]interface{})

	for _, param := range def.Parameters {
		if param.Required {
			switch param.Type {
			case "string":
				if value := s.extractStringParameter(request, param.Name); value != "" {
					params[param.Name] = value
				}
			case "int":
				if value := s.extractIntParameter(request, param.Name); value != 0 {
					params[param.Name] = value
				}
			case "bool":
				params[param.Name] = s.extractBoolParameter(request, param.Name)
			}
		}
	}

	return params
}

func (s *ToolSelector) extractStringParameter(request, paramName string) string {
	switch paramName {
	case "url":
		return s.extractURLFromRequest(request)
	case "command":
		return s.extractCommandFromRequest(request)
	case "path":
		return s.extractPathFromRequest(request)
	case "data":
		return s.extractDataFromRequest(request)
	default:
		return ""
	}
}

func (s *ToolSelector) extractIntParameter(request, paramName string) int {
	return 0
}

func (s *ToolSelector) extractBoolParameter(request, paramName string) bool {
	return false
}

func (s *ToolSelector) extractURLFromRequest(request string) string {
	words := strings.Fields(request)
	for _, word := range words {
		if strings.HasPrefix(word, "http://") || strings.HasPrefix(word, "https://") {
			return word
		}
	}
	return ""
}

func (s *ToolSelector) extractCommandFromRequest(request string) string {
	patterns := []string{"run ", "execute ", "command "}
	for _, pattern := range patterns {
		if idx := strings.Index(strings.ToLower(request), pattern); idx != -1 {
			return strings.TrimSpace(request[idx+len(pattern):])
		}
	}
	return ""
}

func (s *ToolSelector) extractPathFromRequest(request string) string {
	words := strings.Fields(request)
	for _, word := range words {
		if strings.Contains(word, "/") || strings.Contains(word, "\\") ||
			strings.Contains(word, ".txt") || strings.Contains(word, ".json") {
			return word
		}
	}
	return ""
}

func (s *ToolSelector) extractDataFromRequest(request string) string {
	if start := strings.Index(request, "{"); start != -1 {
		if end := strings.LastIndex(request, "}"); end != -1 && end > start {
			return request[start : end+1]
		}
	}
	return ""
}

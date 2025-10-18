package tools

import (
	"context"
	"fmt"
	"log"
	"sort"
	"time"

	"github.com/klejdi94/kk-go-chain/pkg/llms"
	"github.com/klejdi94/kk-go-chain/pkg/tracing"
)

type Orchestrator struct {
	registry ToolRegistry
	selector *ToolSelector
	executor *FunctionCallExecutor
	llm      llms.LLM
	tracer   tracing.TracerProvider
}

type ExecutionResult struct {
	Request       string                  `json:"request"`
	Selection     *SelectionResult        `json:"selection"`
	Executions    []*FunctionCallResponse `json:"executions"`
	Summary       string                  `json:"summary"`
	Success       bool                    `json:"success"`
	Duration      time.Duration           `json:"duration"`
	ExecutedTools []string                `json:"executed_tools"`
}

type OrchestratorConfig struct {
	MaxRetries    int           `json:"max_retries"`
	RetryDelay    time.Duration `json:"retry_delay"`
	Timeout       time.Duration `json:"timeout"`
	EnableTracing bool          `json:"enable_tracing"`
	EnableSummary bool          `json:"enable_summary"`
}

func NewOrchestrator(registry ToolRegistry, llm llms.LLM, tracer tracing.TracerProvider) *Orchestrator {
	return &Orchestrator{
		registry: registry,
		selector: NewToolSelector(registry, llm),
		executor: NewFunctionCallExecutor(registry, llm),
		llm:      llm,
		tracer:   tracer,
	}
}

func DefaultOrchestratorConfig() OrchestratorConfig {
	return OrchestratorConfig{
		MaxRetries:    3,
		RetryDelay:    time.Second,
		Timeout:       30 * time.Second,
		EnableTracing: true,
		EnableSummary: true,
	}
}

func (o *Orchestrator) Execute(ctx context.Context, userRequest string, config OrchestratorConfig) (*ExecutionResult, error) {
	start := time.Now()

	var span tracing.Span
	if config.EnableTracing && o.tracer != nil {
		tracer := o.tracer.Tracer("orchestrator")
		ctx, span = tracer.Start(ctx, "tool_orchestration")
		defer span.End()

		span.AddEvent("user_request", tracing.String("request", userRequest))
	}

	if config.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, config.Timeout)
		defer cancel()
	}

	result := &ExecutionResult{
		Request:       userRequest,
		ExecutedTools: []string{},
		Duration:      0,
	}

	selection, err := o.selector.SelectTools(ctx, userRequest)
	if err != nil {
		if span != nil {
			span.RecordError(err)
		}
		return nil, fmt.Errorf("tool selection failed: %w", err)
	}

	result.Selection = selection
	if span != nil {
		span.AddEvent("tool_selection",
			tracing.Int("selected_tools_count", len(selection.Recommendations)),
			tracing.Float64("selection_confidence", selection.Confidence))
	}

	if len(selection.Recommendations) == 0 {
		result.Success = false
		result.Summary = "No suitable tools found for the request"
		result.Duration = time.Since(start)
		return result, nil
	}

	executions, err := o.executeRecommendations(ctx, selection.Recommendations, config)
	if err != nil {
		if span != nil {
			span.RecordError(err)
		}
		result.Success = false
		result.Executions = executions
		result.Duration = time.Since(start)
		return result, err
	}

	result.Executions = executions
	result.Success = o.allExecutionsSuccessful(executions)

	for _, execution := range executions {
		if execution.Success {
			result.ExecutedTools = append(result.ExecutedTools, execution.Name)
		}
	}

	if config.EnableSummary {
		summary, err := o.generateSummary(ctx, userRequest, executions)
		if err != nil {
			log.Printf("Failed to generate summary: %v", err)
			result.Summary = "Execution completed but summary generation failed"
		} else {
			result.Summary = summary
		}
	}

	result.Duration = time.Since(start)

	if span != nil {
		span.AddEvent("execution_complete",
			tracing.Bool("execution_success", result.Success),
			tracing.Int("executed_tools_count", len(result.ExecutedTools)),
			tracing.Int64("duration_ms", result.Duration.Milliseconds()))
	}

	log.Printf("Tool orchestration completed: success=%t, tools=%v, duration=%v",
		result.Success, result.ExecutedTools, result.Duration)

	return result, nil
}

func (o *Orchestrator) executeRecommendations(ctx context.Context, recommendations []*ToolRecommendation, config OrchestratorConfig) ([]*FunctionCallResponse, error) {
	sort.Slice(recommendations, func(i, j int) bool {
		return recommendations[i].Order < recommendations[j].Order
	})

	var executions []*FunctionCallResponse

	for _, rec := range recommendations {
		if rec.Confidence < 0.3 {
			log.Printf("Skipping tool %s due to low confidence: %f", rec.Name, rec.Confidence)
			continue
		}

		execution, err := o.executeWithRetry(ctx, rec, config)
		if err != nil {
			log.Printf("Failed to execute tool %s: %v", rec.Name, err)
			execution = &FunctionCallResponse{
				Name:    rec.Name,
				Error:   err.Error(),
				Success: false,
			}
		}

		executions = append(executions, execution)

		if !execution.Success && o.isToolCritical(rec) {
			return executions, fmt.Errorf("critical tool %s failed: %s", rec.Name, execution.Error)
		}
	}

	return executions, nil
}

func (o *Orchestrator) executeWithRetry(ctx context.Context, rec *ToolRecommendation, config OrchestratorConfig) (*FunctionCallResponse, error) {
	var lastErr error

	for attempt := 0; attempt <= config.MaxRetries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(config.RetryDelay):
			}
			log.Printf("Retrying tool %s (attempt %d/%d)", rec.Name, attempt+1, config.MaxRetries+1)
		}

		result, err := o.registry.Execute(ctx, rec.Name, rec.Parameters)
		if err != nil {
			lastErr = err
			continue
		}

		return &FunctionCallResponse{
			Name:    rec.Name,
			Result:  result,
			Success: true,
		}, nil
	}

	return nil, fmt.Errorf("tool execution failed after %d attempts: %w", config.MaxRetries+1, lastErr)
}

func (o *Orchestrator) isToolCritical(rec *ToolRecommendation) bool {
	return rec.Confidence > 0.8 || rec.Order == 1
}

func (o *Orchestrator) allExecutionsSuccessful(executions []*FunctionCallResponse) bool {
	for _, exec := range executions {
		if !exec.Success {
			return false
		}
	}
	return len(executions) > 0
}

func (o *Orchestrator) generateSummary(ctx context.Context, userRequest string, executions []*FunctionCallResponse) (string, error) {
	if len(executions) == 0 {
		return "No tools were executed", nil
	}

	prompt := fmt.Sprintf(`Summarize the execution of tools for the user's request.

User Request: %s

Tool Executions:`, userRequest)

	for _, exec := range executions {
		status := "SUCCESS"
		if !exec.Success {
			status = "FAILED"
		}

		prompt += fmt.Sprintf(`
- Tool: %s
  Status: %s`, exec.Name, status)

		if exec.Success && exec.Result != nil {
			prompt += fmt.Sprintf(`
  Result: %v`, exec.Result)
		}

		if exec.Error != "" {
			prompt += fmt.Sprintf(`
  Error: %s`, exec.Error)
		}
	}

	prompt += `

Provide a concise summary of what was accomplished, including:
1. What tools were used
2. Whether the user's request was fulfilled
3. Any important results or errors
4. Next steps if applicable

Keep the summary under 200 words and focus on actionable information.`

	response, err := o.llm.Generate(ctx, prompt)
	if err != nil {
		return "", fmt.Errorf("failed to generate summary: %w", err)
	}

	return response.Text, nil
}

func (o *Orchestrator) GetAvailableTools() []string {
	toolDefs := o.registry.List()
	var names []string
	for _, def := range toolDefs {
		names = append(names, def.Name)
	}
	return names
}

func (o *Orchestrator) GetToolDefinition(toolName string) (*ToolDefinition, error) {
	tool, exists := o.registry.Get(toolName)
	if !exists {
		return nil, fmt.Errorf("tool %s not found", toolName)
	}

	def := tool.GetDefinition()
	return &def, nil
}

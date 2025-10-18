package chains

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/klejdi94/kk-go-chain/pkg/llms"
	"github.com/klejdi94/kk-go-chain/pkg/metrics"
)

type ChainResult struct {
	Output   interface{}    `json:"output"`
	Steps    []StepResult   `json:"steps"`
	Duration time.Duration  `json:"duration"`
	Success  bool           `json:"success"`
	Error    string         `json:"error,omitempty"`
	Metadata map[string]any `json:"metadata,omitempty"`
}

type StepResult struct {
	StepIndex int            `json:"step_index"`
	Input     interface{}    `json:"input"`
	Output    interface{}    `json:"output"`
	Duration  time.Duration  `json:"duration"`
	Success   bool           `json:"success"`
	Error     string         `json:"error,omitempty"`
	Metadata  map[string]any `json:"metadata,omitempty"`
}

type Chain interface {
	Run(ctx context.Context, input interface{}) (ChainResult, error)
	GetType() string
	GetStepCount() int
}

type ChainConfig struct {
	Timeout          time.Duration
	MaxRetries       int
	RetryDelay       time.Duration
	MetricsCollector metrics.KPICollector
}

func DefaultChainConfig() ChainConfig {
	return ChainConfig{
		Timeout:    30 * time.Second,
		MaxRetries: 3,
		RetryDelay: time.Second,
	}
}

type SequentialChain struct {
	llms   []llms.LLM
	config ChainConfig
}

func NewSequentialChain(llmList []llms.LLM, config ...ChainConfig) *SequentialChain {
	cfg := DefaultChainConfig()
	if len(config) > 0 {
		cfg = config[0]
	}

	return &SequentialChain{
		llms:   llmList,
		config: cfg,
	}
}

func (c *SequentialChain) Run(ctx context.Context, input interface{}) (ChainResult, error) {
	startTime := time.Now()

	// Create context with timeout
	if c.config.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.config.Timeout)
		defer cancel()
	}

	steps := make([]StepResult, 0, len(c.llms))
	currentInput := input

	for i, llm := range c.llms {
		stepStart := time.Now()

		// Convert input to string for LLM
		prompt, err := convertToPrompt(currentInput)
		if err != nil {
			step := StepResult{
				StepIndex: i,
				Input:     currentInput,
				Duration:  time.Since(stepStart),
				Success:   false,
				Error:     fmt.Sprintf("failed to convert input to prompt: %v", err),
			}
			steps = append(steps, step)

			result := ChainResult{
				Steps:    steps,
				Duration: time.Since(startTime),
				Success:  false,
				Error:    step.Error,
			}

			// Record metrics
			c.recordMetrics(ctx, result)
			return result, fmt.Errorf("step %d failed: %w", i, err)
		}

		// Execute LLM with retries
		var response llms.Response
		var lastErr error

		for attempt := 0; attempt <= c.config.MaxRetries; attempt++ {
			response, lastErr = llm.Generate(ctx, prompt)
			if lastErr == nil {
				break
			}

			if attempt < c.config.MaxRetries {
				select {
				case <-ctx.Done():
					lastErr = ctx.Err()
					break
				case <-time.After(c.config.RetryDelay):
					continue
				}
			}
		}

		stepDuration := time.Since(stepStart)

		if lastErr != nil {
			step := StepResult{
				StepIndex: i,
				Input:     currentInput,
				Duration:  stepDuration,
				Success:   false,
				Error:     lastErr.Error(),
			}
			steps = append(steps, step)

			result := ChainResult{
				Steps:    steps,
				Duration: time.Since(startTime),
				Success:  false,
				Error:    fmt.Sprintf("step %d failed after %d retries: %v", i, c.config.MaxRetries, lastErr),
			}

			// Record metrics
			c.recordMetrics(ctx, result)
			return result, fmt.Errorf("step %d failed: %w", i, lastErr)
		}

		// Record successful step
		step := StepResult{
			StepIndex: i,
			Input:     currentInput,
			Output:    response.Text,
			Duration:  stepDuration,
			Success:   true,
			Metadata: map[string]any{
				"provider":      response.Provider,
				"model":         response.Model,
				"tokens_used":   response.TokensUsed,
				"finish_reason": response.FinishReason,
			},
		}
		steps = append(steps, step)

		// Use output as input for next step
		currentInput = response.Text
	}

	result := ChainResult{
		Output:   currentInput,
		Steps:    steps,
		Duration: time.Since(startTime),
		Success:  true,
	}

	// Record metrics
	c.recordMetrics(ctx, result)
	return result, nil
}

func (c *SequentialChain) GetType() string {
	return "sequential"
}

func (c *SequentialChain) GetStepCount() int {
	return len(c.llms)
}

type ParallelChain struct {
	llms   []llms.LLM
	config ChainConfig
}

func NewParallelChain(llmList []llms.LLM, config ...ChainConfig) *ParallelChain {
	cfg := DefaultChainConfig()
	if len(config) > 0 {
		cfg = config[0]
	}

	return &ParallelChain{
		llms:   llmList,
		config: cfg,
	}
}

func (c *ParallelChain) Run(ctx context.Context, input interface{}) (ChainResult, error) {
	startTime := time.Now()

	// Create context with timeout
	if c.config.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.config.Timeout)
		defer cancel()
	}

	// Convert input to string for LLM
	prompt, err := convertToPrompt(input)
	if err != nil {
		result := ChainResult{
			Duration: time.Since(startTime),
			Success:  false,
			Error:    fmt.Sprintf("failed to convert input to prompt: %v", err),
		}
		c.recordMetrics(ctx, result)
		return result, err
	}

	// Execute all LLMs in parallel
	type llmResult struct {
		index    int
		response llms.Response
		err      error
		duration time.Duration
	}

	resultChan := make(chan llmResult, len(c.llms))
	var wg sync.WaitGroup

	for i, llm := range c.llms {
		wg.Add(1)
		go func(index int, llm llms.LLM) {
			defer wg.Done()

			stepStart := time.Now()

			// Execute LLM with retries
			var response llms.Response
			var lastErr error

			for attempt := 0; attempt <= c.config.MaxRetries; attempt++ {
				response, lastErr = llm.Generate(ctx, prompt)
				if lastErr == nil {
					break
				}

				if attempt < c.config.MaxRetries {
					select {
					case <-ctx.Done():
						lastErr = ctx.Err()
						break
					case <-time.After(c.config.RetryDelay):
						continue
					}
				}
			}

			resultChan <- llmResult{
				index:    index,
				response: response,
				err:      lastErr,
				duration: time.Since(stepStart),
			}
		}(i, llm)
	}

	// Wait for all goroutines to complete
	go func() {
		wg.Wait()
		close(resultChan)
	}()

	// Collect results
	steps := make([]StepResult, len(c.llms))
	outputs := make([]interface{}, len(c.llms))
	hasError := false
	var firstError error

	for result := range resultChan {
		step := StepResult{
			StepIndex: result.index,
			Input:     input,
			Duration:  result.duration,
		}

		if result.err != nil {
			step.Success = false
			step.Error = result.err.Error()
			hasError = true
			if firstError == nil {
				firstError = result.err
			}
		} else {
			step.Success = true
			step.Output = result.response.Text
			step.Metadata = map[string]any{
				"provider":      result.response.Provider,
				"model":         result.response.Model,
				"tokens_used":   result.response.TokensUsed,
				"finish_reason": result.response.FinishReason,
			}
			outputs[result.index] = result.response.Text
		}

		steps[result.index] = step
	}

	chainResult := ChainResult{
		Output:   outputs,
		Steps:    steps,
		Duration: time.Since(startTime),
		Success:  !hasError,
	}

	if hasError {
		chainResult.Error = fmt.Sprintf("one or more parallel steps failed: %v", firstError)
	}

	// Record metrics
	c.recordMetrics(ctx, chainResult)

	if hasError {
		return chainResult, firstError
	}

	return chainResult, nil
}

func (c *ParallelChain) GetType() string {
	return "parallel"
}

func (c *ParallelChain) GetStepCount() int {
	return len(c.llms)
}

func (c *SequentialChain) recordMetrics(ctx context.Context, result ChainResult) {
	if c.config.MetricsCollector != nil {
		chainMetrics := metrics.ChainMetrics{
			ChainType: c.GetType(),
			Duration:  result.Duration,
			StepCount: len(result.Steps),
			Success:   result.Success,
			Error:     result.Error,
			Timestamp: time.Now(),
		}
		c.config.MetricsCollector.RecordChain(ctx, chainMetrics)
	}
}

func (c *ParallelChain) recordMetrics(ctx context.Context, result ChainResult) {
	if c.config.MetricsCollector != nil {
		chainMetrics := metrics.ChainMetrics{
			ChainType: c.GetType(),
			Duration:  result.Duration,
			StepCount: len(result.Steps),
			Success:   result.Success,
			Error:     result.Error,
			Timestamp: time.Now(),
		}
		c.config.MetricsCollector.RecordChain(ctx, chainMetrics)
	}
}

func convertToPrompt(input interface{}) (string, error) {
	switch v := input.(type) {
	case string:
		return v, nil
	case []byte:
		return string(v), nil
	case fmt.Stringer:
		return v.String(), nil
	default:
		return fmt.Sprintf("%v", v), nil
	}
}

type ChainBuilder struct {
	llms   []llms.LLM
	config ChainConfig
}

func NewChainBuilder() *ChainBuilder {
	return &ChainBuilder{
		llms:   make([]llms.LLM, 0),
		config: DefaultChainConfig(),
	}
}

func (b *ChainBuilder) AddLLM(llm llms.LLM) *ChainBuilder {
	b.llms = append(b.llms, llm)
	return b
}

func (b *ChainBuilder) WithTimeout(timeout time.Duration) *ChainBuilder {
	b.config.Timeout = timeout
	return b
}

func (b *ChainBuilder) WithRetries(maxRetries int, retryDelay time.Duration) *ChainBuilder {
	b.config.MaxRetries = maxRetries
	b.config.RetryDelay = retryDelay
	return b
}

func (b *ChainBuilder) WithMetrics(collector metrics.KPICollector) *ChainBuilder {
	b.config.MetricsCollector = collector
	return b
}

// BuildSequential builds a sequential chain
func (b *ChainBuilder) BuildSequential() *SequentialChain {
	return NewSequentialChain(b.llms, b.config)
}

// BuildParallel builds a parallel chain
func (b *ChainBuilder) BuildParallel() *ParallelChain {
	return NewParallelChain(b.llms, b.config)
}

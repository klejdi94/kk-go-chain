package health

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/klejdi94/kk-go-chain/pkg/llms"
)

type LLMHealthCheck struct {
	name       string
	llm        llms.LLM
	config     CheckConfig
	testPrompt string
}

func NewLLMHealthCheck(name string, llm llms.LLM, config CheckConfig) *LLMHealthCheck {
	return &LLMHealthCheck{
		name:       name,
		llm:        llm,
		config:     config,
		testPrompt: "Hello",
	}
}

func (l *LLMHealthCheck) Name() string {
	return l.name
}

func (l *LLMHealthCheck) Check(ctx context.Context) *CheckResult {
	result := &CheckResult{
		Name:      l.name,
		Timestamp: time.Now(),
		Metadata:  make(map[string]any),
	}

	response, err := l.llm.Generate(ctx, l.testPrompt)
	if err != nil {
		result.Status = StatusUnhealthy
		result.Message = "LLM generation failed"
		result.Error = err
		result.Metadata["error_type"] = "generation_error"
		return result
	}

	if response.Text == "" {
		result.Status = StatusUnhealthy
		result.Message = "Empty response from LLM"
		result.Metadata["response_empty"] = true
		return result
	}

	result.Status = StatusHealthy
	result.Message = "LLM responding normally"
	result.Metadata["response_length"] = len(response.Text)
	result.Metadata["tokens_used"] = response.TokensUsed.TotalTokens

	return result
}

type HTTPHealthCheck struct {
	name     string
	url      string
	method   string
	headers  map[string]string
	timeout  time.Duration
	expected int
}

func NewHTTPHealthCheck(name, url string) *HTTPHealthCheck {
	return &HTTPHealthCheck{
		name:     name,
		url:      url,
		method:   "GET",
		headers:  make(map[string]string),
		timeout:  30 * time.Second,
		expected: 200,
	}
}

func (h *HTTPHealthCheck) WithMethod(method string) *HTTPHealthCheck {
	h.method = method
	return h
}

func (h *HTTPHealthCheck) WithHeaders(headers map[string]string) *HTTPHealthCheck {
	h.headers = headers
	return h
}

func (h *HTTPHealthCheck) WithTimeout(timeout time.Duration) *HTTPHealthCheck {
	h.timeout = timeout
	return h
}

func (h *HTTPHealthCheck) WithExpectedStatus(status int) *HTTPHealthCheck {
	h.expected = status
	return h
}

func (h *HTTPHealthCheck) Name() string {
	return h.name
}

func (h *HTTPHealthCheck) Check(ctx context.Context) *CheckResult {
	result := &CheckResult{
		Name:      h.name,
		Timestamp: time.Now(),
		Metadata:  make(map[string]any),
	}

	client := &http.Client{
		Timeout: h.timeout,
	}

	req, err := http.NewRequestWithContext(ctx, h.method, h.url, nil)
	if err != nil {
		result.Status = StatusUnhealthy
		result.Message = "Failed to create HTTP request"
		result.Error = err
		return result
	}

	for key, value := range h.headers {
		req.Header.Set(key, value)
	}

	start := time.Now()
	resp, err := client.Do(req)
	latency := time.Since(start)

	result.Metadata["latency_ms"] = latency.Milliseconds()
	result.Metadata["url"] = h.url
	result.Metadata["method"] = h.method

	if err != nil {
		result.Status = StatusUnhealthy
		result.Message = "HTTP request failed"
		result.Error = err
		result.Metadata["error_type"] = "request_error"
		return result
	}
	defer resp.Body.Close()

	result.Metadata["status_code"] = resp.StatusCode
	result.Metadata["content_length"] = resp.ContentLength

	if resp.StatusCode != h.expected {
		result.Status = StatusUnhealthy
		result.Message = fmt.Sprintf("Unexpected status code: %d (expected %d)", resp.StatusCode, h.expected)
		result.Metadata["expected_status"] = h.expected
		return result
	}

	if latency > 5*time.Second {
		result.Status = StatusDegraded
		result.Message = "High latency detected"
	} else {
		result.Status = StatusHealthy
		result.Message = "HTTP endpoint responding normally"
	}

	return result
}

type DatabaseHealthCheck struct {
	name string
	ping func(ctx context.Context) error
}

func NewDatabaseHealthCheck(name string, pingFunc func(ctx context.Context) error) *DatabaseHealthCheck {
	return &DatabaseHealthCheck{
		name: name,
		ping: pingFunc,
	}
}

func (d *DatabaseHealthCheck) Name() string {
	return d.name
}

func (d *DatabaseHealthCheck) Check(ctx context.Context) *CheckResult {
	result := &CheckResult{
		Name:      d.name,
		Timestamp: time.Now(),
		Metadata:  make(map[string]any),
	}

	start := time.Now()
	err := d.ping(ctx)
	latency := time.Since(start)

	result.Metadata["latency_ms"] = latency.Milliseconds()

	if err != nil {
		result.Status = StatusUnhealthy
		result.Message = "Database ping failed"
		result.Error = err
		return result
	}

	if latency > 2*time.Second {
		result.Status = StatusDegraded
		result.Message = "High database latency"
	} else {
		result.Status = StatusHealthy
		result.Message = "Database responding normally"
	}

	return result
}

type OpenAIHealthCheck struct {
	name   string
	apiKey string
	model  string
}

func NewOpenAIHealthCheck(name, apiKey, model string) *OpenAIHealthCheck {
	return &OpenAIHealthCheck{
		name:   name,
		apiKey: apiKey,
		model:  model,
	}
}

func (o *OpenAIHealthCheck) Name() string {
	return o.name
}

func (o *OpenAIHealthCheck) Check(ctx context.Context) *CheckResult {
	result := &CheckResult{
		Name:      o.name,
		Timestamp: time.Now(),
		Metadata:  make(map[string]any),
	}

	client := &http.Client{Timeout: 30 * time.Second}

	reqBody := map[string]any{
		"model":      o.model,
		"messages":   []map[string]string{{"role": "user", "content": "ping"}},
		"max_tokens": 1,
	}

	reqData, _ := json.Marshal(reqBody)
	req, err := http.NewRequestWithContext(ctx, "POST", "https://api.openai.com/v1/chat/completions",
		strings.NewReader(string(reqData)))
	if err != nil {
		result.Status = StatusUnhealthy
		result.Error = err
		return result
	}

	req.Header.Set("Authorization", "Bearer "+o.apiKey)
	req.Header.Set("Content-Type", "application/json")

	start := time.Now()
	resp, err := client.Do(req)
	latency := time.Since(start)

	result.Metadata["latency_ms"] = latency.Milliseconds()
	result.Metadata["model"] = o.model

	if err != nil {
		result.Status = StatusUnhealthy
		result.Message = "OpenAI API request failed"
		result.Error = err
		return result
	}
	defer resp.Body.Close()

	result.Metadata["status_code"] = resp.StatusCode

	switch resp.StatusCode {
	case 200:
		result.Status = StatusHealthy
		result.Message = "OpenAI API responding normally"
	case 429:
		result.Status = StatusDegraded
		result.Message = "OpenAI API rate limited"
	case 401, 403:
		result.Status = StatusUnhealthy
		result.Message = "OpenAI API authentication failed"
	default:
		result.Status = StatusUnhealthy
		result.Message = fmt.Sprintf("OpenAI API returned status %d", resp.StatusCode)
	}

	return result
}

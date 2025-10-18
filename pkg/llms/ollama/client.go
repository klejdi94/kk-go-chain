package ollama

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/klejdi94/kk-go-chain/pkg/llms"
)

type Client struct {
	baseURL    string
	model      string
	httpClient *http.Client
	timeout    time.Duration
}

type Config struct {
	BaseURL    string
	Model      string
	Timeout    time.Duration
	HTTPClient *http.Client
}

type GenerateRequest struct {
	Model    string                 `json:"model"`
	Prompt   string                 `json:"prompt"`
	System   string                 `json:"system,omitempty"`
	Template string                 `json:"template,omitempty"`
	Context  []int                  `json:"context,omitempty"`
	Stream   bool                   `json:"stream,omitempty"`
	Raw      bool                   `json:"raw,omitempty"`
	Format   string                 `json:"format,omitempty"`
	Options  map[string]interface{} `json:"options,omitempty"`
}

type GenerateResponse struct {
	Model              string    `json:"model"`
	CreatedAt          time.Time `json:"created_at"`
	Response           string    `json:"response"`
	Done               bool      `json:"done"`
	Context            []int     `json:"context,omitempty"`
	TotalDuration      int64     `json:"total_duration,omitempty"`
	LoadDuration       int64     `json:"load_duration,omitempty"`
	PromptEvalCount    int       `json:"prompt_eval_count,omitempty"`
	PromptEvalDuration int64     `json:"prompt_eval_duration,omitempty"`
	EvalCount          int       `json:"eval_count,omitempty"`
	EvalDuration       int64     `json:"eval_duration,omitempty"`
}

func New(config Config) *Client {
	if config.BaseURL == "" {
		config.BaseURL = "http://localhost:11434"
	}
	if config.Model == "" {
		config.Model = "llama2"
	}
	if config.Timeout == 0 {
		config.Timeout = 60 * time.Second
	}
	if config.HTTPClient == nil {
		config.HTTPClient = &http.Client{
			Timeout: config.Timeout,
		}
	}

	return &Client{
		baseURL:    strings.TrimSuffix(config.BaseURL, "/"),
		model:      config.Model,
		httpClient: config.HTTPClient,
		timeout:    config.Timeout,
	}
}

func (c *Client) Generate(ctx context.Context, prompt string, opts ...llms.Option) (llms.Response, error) {
	startTime := time.Now()

	options := llms.ApplyOptions(opts...)
	retryConfig := llms.GetRetryConfig(options)

	var response llms.Response

	err := llms.RetryWithBackoff(ctx, retryConfig, func() error {
		req := c.buildRequest(prompt, options, false)

		resp, err := c.makeRequest(ctx, req)
		if err != nil {
			return fmt.Errorf("failed to make request: %w", err)
		}

		var genResp GenerateResponse
		if err := json.Unmarshal(resp, &genResp); err != nil {
			return fmt.Errorf("failed to parse response: %w", err)
		}

		response = llms.Response{
			Text: genResp.Response,
			TokensUsed: llms.TokenUsage{
				PromptTokens:     genResp.PromptEvalCount,
				CompletionTokens: genResp.EvalCount,
				TotalTokens:      genResp.PromptEvalCount + genResp.EvalCount,
			},
			Model:        genResp.Model,
			Provider:     "ollama",
			Duration:     time.Since(startTime),
			FinishReason: "stop",
			Metadata: map[string]any{
				"total_duration":       genResp.TotalDuration,
				"load_duration":        genResp.LoadDuration,
				"prompt_eval_duration": genResp.PromptEvalDuration,
				"eval_duration":        genResp.EvalDuration,
				"context":              genResp.Context,
			},
		}

		return nil
	})

	if err != nil {
		return llms.Response{}, err
	}

	return response, nil
}

func (c *Client) Stream(ctx context.Context, prompt string, opts ...llms.Option) (<-chan llms.Token, error) {
	options := llms.ApplyOptions(opts...)
	req := c.buildRequest(prompt, options, true)

	httpReq, err := c.buildHTTPRequest(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to build HTTP request: %w", err)
	}

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to make request: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("API request failed with status %d", resp.StatusCode)
	}

	tokenChan := make(chan llms.Token, 100)

	go func() {
		defer close(tokenChan)
		defer resp.Body.Close()

		decoder := json.NewDecoder(resp.Body)
		tokenIndex := 0

		for {
			select {
			case <-ctx.Done():
				return
			default:
			}

			var streamResp GenerateResponse
			if err := decoder.Decode(&streamResp); err != nil {
				if err == io.EOF {
					break
				}
				continue
			}

			if streamResp.Response != "" {
				tokenChan <- llms.Token{
					Text:       streamResp.Response,
					IsComplete: streamResp.Done,
					TokenIndex: tokenIndex,
				}
				tokenIndex++
			}

			if streamResp.Done {
				tokenChan <- llms.Token{
					Text:         "",
					IsComplete:   true,
					TokenIndex:   tokenIndex,
					FinishReason: "stop",
				}
				return
			}
		}
	}()

	return tokenChan, nil
}

func (c *Client) GetProvider() string {
	return "ollama"
}

func (c *Client) GetModel() string {
	return c.model
}

func (c *Client) Close() error {
	return nil
}

func (c *Client) buildRequest(prompt string, options *llms.CallOptions, stream bool) GenerateRequest {
	model := c.model
	if options.Model != "" {
		model = options.Model
	}

	req := GenerateRequest{
		Model:   model,
		Prompt:  prompt,
		Stream:  stream,
		Options: make(map[string]interface{}),
	}

	if options.SystemPrompt != "" {
		req.System = options.SystemPrompt
	}

	if options.Temperature != nil {
		req.Options["temperature"] = *options.Temperature
	}
	if options.MaxTokens != nil {
		req.Options["num_predict"] = *options.MaxTokens
	}
	if options.TopP != nil {
		req.Options["top_p"] = *options.TopP
	}
	if len(options.Stop) > 0 {
		req.Options["stop"] = options.Stop
	}

	if options.ResponseFormat != nil && options.ResponseFormat.Type == "json_object" {
		req.Format = "json"
	}

	return req
}

func (c *Client) makeRequest(ctx context.Context, req GenerateRequest) ([]byte, error) {
	httpReq, err := c.buildHTTPRequest(ctx, req)
	if err != nil {
		return nil, err
	}

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API request failed with status %d: %s", resp.StatusCode, string(body))
	}

	return body, nil
}

func (c *Client) buildHTTPRequest(ctx context.Context, req GenerateRequest) (*http.Request, error) {
	jsonData, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/api/generate", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, err
	}

	httpReq.Header.Set("Content-Type", "application/json")

	return httpReq, nil
}

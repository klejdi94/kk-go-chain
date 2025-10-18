package azure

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
	apiKey     string
	baseURL    string
	deployment string
	apiVersion string
	httpClient *http.Client
	timeout    time.Duration
}

type Config struct {
	APIKey     string
	BaseURL    string // e.g., https://your-resource.openai.azure.com
	Deployment string // deployment name in Azure
	APIVersion string
	Timeout    time.Duration
	HTTPClient *http.Client
}

type ChatCompletionRequest struct {
	Messages         []ChatMessage   `json:"messages"`
	Temperature      *float64        `json:"temperature,omitempty"`
	MaxTokens        *int            `json:"max_tokens,omitempty"`
	TopP             *float64        `json:"top_p,omitempty"`
	FrequencyPenalty *float64        `json:"frequency_penalty,omitempty"`
	PresencePenalty  *float64        `json:"presence_penalty,omitempty"`
	Stop             []string        `json:"stop,omitempty"`
	Stream           bool            `json:"stream,omitempty"`
	ResponseFormat   *ResponseFormat `json:"response_format,omitempty"`
}

type ResponseFormat struct {
	Type       string      `json:"type"` // "text", "json_object", "json_schema"
	JSONSchema *JSONSchema `json:"json_schema,omitempty"`
}

type JSONSchema struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description,omitempty"`
	Schema      map[string]interface{} `json:"schema"`
	Strict      bool                   `json:"strict,omitempty"`
}

type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ChatCompletionResponse struct {
	ID      string                 `json:"id"`
	Object  string                 `json:"object"`
	Created int64                  `json:"created"`
	Model   string                 `json:"model"`
	Choices []ChatCompletionChoice `json:"choices"`
	Usage   ChatCompletionUsage    `json:"usage"`
}

type ChatCompletionChoice struct {
	Index        int          `json:"index"`
	Message      ChatMessage  `json:"message"`
	FinishReason string       `json:"finish_reason"`
	Delta        *ChatMessage `json:"delta,omitempty"`
}

type ChatCompletionUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type StreamResponse struct {
	ID      string                 `json:"id"`
	Object  string                 `json:"object"`
	Created int64                  `json:"created"`
	Model   string                 `json:"model"`
	Choices []ChatCompletionChoice `json:"choices"`
}

func New(config Config) *Client {
	if config.APIVersion == "" {
		config.APIVersion = "2024-02-15-preview"
	}
	if config.Timeout == 0 {
		config.Timeout = 30 * time.Second
	}
	if config.HTTPClient == nil {
		config.HTTPClient = &http.Client{
			Timeout: config.Timeout,
		}
	}

	return &Client{
		apiKey:     config.APIKey,
		baseURL:    strings.TrimSuffix(config.BaseURL, "/"),
		deployment: config.Deployment,
		apiVersion: config.APIVersion,
		httpClient: config.HTTPClient,
		timeout:    config.Timeout,
	}
}

func (c *Client) Generate(ctx context.Context, prompt string, opts ...llms.Option) (llms.Response, error) {
	startTime := time.Now()

	// Apply options
	options := llms.ApplyOptions(opts...)

	// Get retry configuration
	retryConfig := llms.GetRetryConfig(options)

	var response llms.Response

	// Execute with retry
	err := llms.RetryWithBackoff(ctx, retryConfig, func() error {
		// Build request
		req := c.buildRequest(prompt, options, false)

		// Make HTTP request
		resp, err := c.makeRequest(ctx, req)
		if err != nil {
			return fmt.Errorf("failed to make request: %w", err)
		}

		// Parse response
		var chatResp ChatCompletionResponse
		if err := json.Unmarshal(resp, &chatResp); err != nil {
			return fmt.Errorf("failed to parse response: %w", err)
		}

		if len(chatResp.Choices) == 0 {
			return fmt.Errorf("no choices in response")
		}

		choice := chatResp.Choices[0]

		response = llms.Response{
			Text: choice.Message.Content,
			TokensUsed: llms.TokenUsage{
				PromptTokens:     chatResp.Usage.PromptTokens,
				CompletionTokens: chatResp.Usage.CompletionTokens,
				TotalTokens:      chatResp.Usage.TotalTokens,
			},
			Model:        chatResp.Model,
			Provider:     "azure",
			Duration:     time.Since(startTime),
			FinishReason: choice.FinishReason,
			Metadata: map[string]any{
				"id":         chatResp.ID,
				"created":    chatResp.Created,
				"deployment": c.deployment,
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
	// Apply options
	options := llms.ApplyOptions(opts...)

	// Build request
	req := c.buildRequest(prompt, options, true)

	// Make streaming HTTP request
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

	// Create channel for streaming tokens
	tokenChan := make(chan llms.Token, 100)

	go func() {
		defer close(tokenChan)
		defer resp.Body.Close()

		reader := resp.Body
		buffer := make([]byte, 4096)
		leftover := ""
		tokenIndex := 0

		for {
			select {
			case <-ctx.Done():
				return
			default:
			}

			n, err := reader.Read(buffer)
			if err != nil && err != io.EOF {
				return
			}

			if n == 0 {
				break
			}

			data := leftover + string(buffer[:n])
			lines := strings.Split(data, "\n")
			leftover = lines[len(lines)-1]

			for i := 0; i < len(lines)-1; i++ {
				line := strings.TrimSpace(lines[i])
				if line == "" || !strings.HasPrefix(line, "data: ") {
					continue
				}

				jsonData := strings.TrimPrefix(line, "data: ")
				if jsonData == "[DONE]" {
					tokenChan <- llms.Token{
						Text:       "",
						IsComplete: true,
						TokenIndex: tokenIndex,
					}
					return
				}

				var streamResp StreamResponse
				if err := json.Unmarshal([]byte(jsonData), &streamResp); err != nil {
					continue
				}

				if len(streamResp.Choices) > 0 {
					choice := streamResp.Choices[0]
					if choice.Delta != nil && choice.Delta.Content != "" {
						tokenChan <- llms.Token{
							Text:         choice.Delta.Content,
							IsComplete:   false,
							TokenIndex:   tokenIndex,
							FinishReason: choice.FinishReason,
						}
						tokenIndex++
					}

					if choice.FinishReason != "" {
						tokenChan <- llms.Token{
							Text:         "",
							IsComplete:   true,
							TokenIndex:   tokenIndex,
							FinishReason: choice.FinishReason,
						}
						return
					}
				}
			}
		}
	}()

	return tokenChan, nil
}

func (c *Client) GetProvider() string {
	return "azure"
}

func (c *Client) GetModel() string {
	return c.deployment
}

func (c *Client) Close() error {
	// Nothing to clean up for HTTP client
	return nil
}

// buildRequest builds a ChatCompletionRequest from the prompt and options
func (c *Client) buildRequest(prompt string, options *llms.CallOptions, stream bool) ChatCompletionRequest {
	messages := []ChatMessage{
		{Role: "user", Content: prompt},
	}

	// Add system prompt if provided
	if options.SystemPrompt != "" {
		messages = append([]ChatMessage{
			{Role: "system", Content: options.SystemPrompt},
		}, messages...)
	}

	req := ChatCompletionRequest{
		Messages:         messages,
		Temperature:      options.Temperature,
		MaxTokens:        options.MaxTokens,
		TopP:             options.TopP,
		FrequencyPenalty: options.FrequencyPenalty,
		PresencePenalty:  options.PresencePenalty,
		Stop:             options.Stop,
		Stream:           stream,
	}

	// Add structured output support
	if options.ResponseFormat != nil {
		req.ResponseFormat = &ResponseFormat{
			Type: options.ResponseFormat.Type,
		}
		if options.ResponseFormat.JSONSchema != nil {
			req.ResponseFormat.JSONSchema = &JSONSchema{
				Name:        options.ResponseFormat.JSONSchema.Name,
				Description: options.ResponseFormat.JSONSchema.Description,
				Schema:      options.ResponseFormat.JSONSchema.Schema,
				Strict:      options.ResponseFormat.JSONSchema.Strict,
			}
		}
	}

	return req
}

func (c *Client) makeRequest(ctx context.Context, req ChatCompletionRequest) ([]byte, error) {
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

// buildHTTPRequest builds an HTTP request from a ChatCompletionRequest
func (c *Client) buildHTTPRequest(ctx context.Context, req ChatCompletionRequest) (*http.Request, error) {
	jsonData, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}

	// Build Azure OpenAI endpoint URL
	url := fmt.Sprintf("%s/openai/deployments/%s/chat/completions?api-version=%s",
		c.baseURL, c.deployment, c.apiVersion)

	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, err
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("api-key", c.apiKey)

	return httpReq, nil
}

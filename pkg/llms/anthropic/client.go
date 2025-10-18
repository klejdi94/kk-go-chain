package anthropic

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
	model      string
	httpClient *http.Client
	timeout    time.Duration
}

type Config struct {
	APIKey     string
	BaseURL    string
	Model      string
	Timeout    time.Duration
	HTTPClient *http.Client
}

type MessageRequest struct {
	Model         string    `json:"model"`
	MaxTokens     int       `json:"max_tokens"`
	Messages      []Message `json:"messages"`
	System        string    `json:"system,omitempty"`
	Temperature   *float64  `json:"temperature,omitempty"`
	TopP          *float64  `json:"top_p,omitempty"`
	TopK          *int      `json:"top_k,omitempty"`
	StopSequences []string  `json:"stop_sequences,omitempty"`
	Stream        bool      `json:"stream,omitempty"`
}

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type MessageResponse struct {
	ID           string    `json:"id"`
	Type         string    `json:"type"`
	Role         string    `json:"role"`
	Content      []Content `json:"content"`
	Model        string    `json:"model"`
	StopReason   string    `json:"stop_reason"`
	StopSequence string    `json:"stop_sequence"`
	Usage        Usage     `json:"usage"`
}

type Content struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type Usage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

type StreamResponse struct {
	Type    string           `json:"type"`
	Message *MessageResponse `json:"message,omitempty"`
	Index   int              `json:"index,omitempty"`
	Delta   *Delta           `json:"delta,omitempty"`
	Usage   *Usage           `json:"usage,omitempty"`
}

type Delta struct {
	Type         string `json:"type"`
	Text         string `json:"text"`
	StopReason   string `json:"stop_reason"`
	StopSequence string `json:"stop_sequence"`
}

func New(config Config) *Client {
	if config.BaseURL == "" {
		config.BaseURL = "https://api.anthropic.com"
	}
	if config.Model == "" {
		config.Model = "claude-3-sonnet-20240229"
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
		baseURL:    config.BaseURL,
		model:      config.Model,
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
		var msgResp MessageResponse
		if err := json.Unmarshal(resp, &msgResp); err != nil {
			return fmt.Errorf("failed to parse response: %w", err)
		}

		if len(msgResp.Content) == 0 {
			return fmt.Errorf("no content in response")
		}

		// Extract text content
		var text strings.Builder
		for _, content := range msgResp.Content {
			if content.Type == "text" {
				text.WriteString(content.Text)
			}
		}

		response = llms.Response{
			Text: text.String(),
			TokensUsed: llms.TokenUsage{
				PromptTokens:     msgResp.Usage.InputTokens,
				CompletionTokens: msgResp.Usage.OutputTokens,
				TotalTokens:      msgResp.Usage.InputTokens + msgResp.Usage.OutputTokens,
			},
			Model:        msgResp.Model,
			Provider:     "anthropic",
			Duration:     time.Since(startTime),
			FinishReason: msgResp.StopReason,
			Metadata: map[string]any{
				"id":            msgResp.ID,
				"stop_sequence": msgResp.StopSequence,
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

				if streamResp.Type == "content_block_delta" && streamResp.Delta != nil {
					if streamResp.Delta.Text != "" {
						tokenChan <- llms.Token{
							Text:       streamResp.Delta.Text,
							IsComplete: false,
							TokenIndex: tokenIndex,
						}
						tokenIndex++
					}

					if streamResp.Delta.StopReason != "" {
						tokenChan <- llms.Token{
							Text:         "",
							IsComplete:   true,
							TokenIndex:   tokenIndex,
							FinishReason: streamResp.Delta.StopReason,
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
	return "anthropic"
}

func (c *Client) GetModel() string {
	return c.model
}

func (c *Client) Close() error {
	// Nothing to clean up for HTTP client
	return nil
}

// buildRequest builds a MessageRequest from the prompt and options
func (c *Client) buildRequest(prompt string, options *llms.CallOptions, stream bool) MessageRequest {
	messages := []Message{
		{Role: "user", Content: prompt},
	}

	model := c.model
	if options.Model != "" {
		model = options.Model
	}

	maxTokens := 1000 // Default for Anthropic
	if options.MaxTokens != nil {
		maxTokens = *options.MaxTokens
	}

	req := MessageRequest{
		Model:     model,
		MaxTokens: maxTokens,
		Messages:  messages,
		Stream:    stream,
	}

	// Add system prompt if provided
	if options.SystemPrompt != "" {
		req.System = options.SystemPrompt
	}

	// Add optional parameters
	if options.Temperature != nil {
		req.Temperature = options.Temperature
	}
	if options.TopP != nil {
		req.TopP = options.TopP
	}
	if len(options.Stop) > 0 {
		req.StopSequences = options.Stop
	}

	return req
}

func (c *Client) makeRequest(ctx context.Context, req MessageRequest) ([]byte, error) {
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

// buildHTTPRequest builds an HTTP request from a MessageRequest
func (c *Client) buildHTTPRequest(ctx context.Context, req MessageRequest) (*http.Request, error) {
	jsonData, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/v1/messages", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, err
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-api-key", c.apiKey)
	httpReq.Header.Set("anthropic-version", "2023-06-01")

	return httpReq, nil
}

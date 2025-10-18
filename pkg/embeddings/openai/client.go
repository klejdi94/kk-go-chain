package openai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/klejdi94/kk-go-chain/pkg/embeddings"
)

type Client struct {
	apiKey     string
	baseURL    string
	model      string
	dimensions int
	httpClient *http.Client
	timeout    time.Duration
}

type Config struct {
	APIKey     string
	BaseURL    string
	Model      string
	Dimensions int
	Timeout    time.Duration
	HTTPClient *http.Client
}

type EmbeddingRequest struct {
	Input          []string `json:"input"`
	Model          string   `json:"model"`
	EncodingFormat string   `json:"encoding_format,omitempty"`
	Dimensions     *int     `json:"dimensions,omitempty"`
}

type EmbeddingResponse struct {
	Object string          `json:"object"`
	Data   []EmbeddingData `json:"data"`
	Model  string          `json:"model"`
	Usage  EmbeddingUsage  `json:"usage"`
}

type EmbeddingData struct {
	Object    string    `json:"object"`
	Embedding []float32 `json:"embedding"`
	Index     int       `json:"index"`
}

type EmbeddingUsage struct {
	PromptTokens int `json:"prompt_tokens"`
	TotalTokens  int `json:"total_tokens"`
}

func New(config Config) *Client {
	if config.BaseURL == "" {
		config.BaseURL = "https://api.openai.com/v1"
	}
	if config.Model == "" {
		config.Model = "text-embedding-ada-002"
	}
	if config.Timeout == 0 {
		config.Timeout = 30 * time.Second
	}
	if config.HTTPClient == nil {
		config.HTTPClient = &http.Client{
			Timeout: config.Timeout,
		}
	}

	// Set dimensions based on model if not specified
	if config.Dimensions == 0 {
		switch config.Model {
		case "text-embedding-ada-002":
			config.Dimensions = 1536
		case "text-embedding-3-small":
			config.Dimensions = 1536
		case "text-embedding-3-large":
			config.Dimensions = 3072
		default:
			config.Dimensions = 1536 // Default fallback
		}
	}

	return &Client{
		apiKey:     config.APIKey,
		baseURL:    config.BaseURL,
		model:      config.Model,
		dimensions: config.Dimensions,
		httpClient: config.HTTPClient,
		timeout:    config.Timeout,
	}
}

func (c *Client) Embed(ctx context.Context, texts []string, opts ...embeddings.EmbeddingOption) (embeddings.EmbeddingResult, error) {
	startTime := time.Now()

	// Apply options
	options := embeddings.ApplyEmbeddingOptions(opts...)

	// Build request
	req := c.buildRequest(texts, options)

	// Make HTTP request
	resp, err := c.makeRequest(ctx, req)
	if err != nil {
		return embeddings.EmbeddingResult{}, fmt.Errorf("failed to make request: %w", err)
	}

	duration := time.Since(startTime)

	// Parse response
	var embResp EmbeddingResponse
	if err := json.Unmarshal(resp, &embResp); err != nil {
		return embeddings.EmbeddingResult{}, fmt.Errorf("failed to parse response: %w", err)
	}

	// Extract embeddings
	embeddingVectors := make([][]float32, len(embResp.Data))
	for _, data := range embResp.Data {
		embeddingVectors[data.Index] = data.Embedding
	}

	return embeddings.EmbeddingResult{
		Embeddings: embeddingVectors,
		Model:      embResp.Model,
		Provider:   "openai",
		Duration:   duration,
		TokensUsed: embResp.Usage.TotalTokens,
		Metadata: map[string]any{
			"object": embResp.Object,
			"usage":  embResp.Usage,
		},
	}, nil
}

func (c *Client) EmbedSingle(ctx context.Context, text string, opts ...embeddings.EmbeddingOption) ([]float32, error) {
	result, err := c.Embed(ctx, []string{text}, opts...)
	if err != nil {
		return nil, err
	}

	if len(result.Embeddings) == 0 {
		return nil, fmt.Errorf("no embeddings returned")
	}

	return result.Embeddings[0], nil
}

func (c *Client) GetProvider() string {
	return "openai"
}

func (c *Client) GetModel() string {
	return c.model
}

func (c *Client) GetDimensions() int {
	return c.dimensions
}

func (c *Client) Close() error {
	// Nothing to clean up for HTTP client
	return nil
}

// buildRequest builds an EmbeddingRequest from the texts and options
func (c *Client) buildRequest(texts []string, options *embeddings.EmbeddingOptions) EmbeddingRequest {
	model := c.model
	if options.Model != "" {
		model = options.Model
	}

	req := EmbeddingRequest{
		Input:          texts,
		Model:          model,
		EncodingFormat: "float",
	}

	// Set dimensions for newer models that support it
	if model == "text-embedding-3-small" || model == "text-embedding-3-large" {
		req.Dimensions = &c.dimensions
	}

	return req
}

func (c *Client) makeRequest(ctx context.Context, req EmbeddingRequest) ([]byte, error) {
	jsonData, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/embeddings", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to execute request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API request failed with status %d: %s", resp.StatusCode, string(body))
	}

	return body, nil
}

package google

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

type GenerateContentRequest struct {
	Contents          []Content         `json:"contents"`
	SystemInstruction *Content          `json:"systemInstruction,omitempty"`
	GenerationConfig  *GenerationConfig `json:"generationConfig,omitempty"`
	SafetySettings    []SafetySetting   `json:"safetySettings,omitempty"`
}

type Content struct {
	Role  string `json:"role,omitempty"`
	Parts []Part `json:"parts"`
}

type Part struct {
	Text string `json:"text"`
}

type GenerationConfig struct {
	Temperature      *float64 `json:"temperature,omitempty"`
	TopP             *float64 `json:"topP,omitempty"`
	TopK             *int     `json:"topK,omitempty"`
	MaxOutputTokens  *int     `json:"maxOutputTokens,omitempty"`
	StopSequences    []string `json:"stopSequences,omitempty"`
	ResponseMimeType string   `json:"responseMimeType,omitempty"`
	ResponseSchema   *Schema  `json:"responseSchema,omitempty"`
}

type Schema struct {
	Type        string             `json:"type"`
	Description string             `json:"description,omitempty"`
	Properties  map[string]*Schema `json:"properties,omitempty"`
	Items       *Schema            `json:"items,omitempty"`
	Required    []string           `json:"required,omitempty"`
}

type SafetySetting struct {
	Category  string `json:"category"`
	Threshold string `json:"threshold"`
}

type GenerateContentResponse struct {
	Candidates     []Candidate     `json:"candidates"`
	PromptFeedback *PromptFeedback `json:"promptFeedback,omitempty"`
	UsageMetadata  *UsageMetadata  `json:"usageMetadata,omitempty"`
}

type Candidate struct {
	Content       Content        `json:"content"`
	FinishReason  string         `json:"finishReason"`
	Index         int            `json:"index"`
	SafetyRatings []SafetyRating `json:"safetyRatings,omitempty"`
}

type SafetyRating struct {
	Category    string `json:"category"`
	Probability string `json:"probability"`
}

type PromptFeedback struct {
	BlockReason   string         `json:"blockReason,omitempty"`
	SafetyRatings []SafetyRating `json:"safetyRatings,omitempty"`
}

type UsageMetadata struct {
	PromptTokenCount     int `json:"promptTokenCount"`
	CandidatesTokenCount int `json:"candidatesTokenCount"`
	TotalTokenCount      int `json:"totalTokenCount"`
}

type StreamResponse struct {
	Candidates    []Candidate    `json:"candidates"`
	UsageMetadata *UsageMetadata `json:"usageMetadata,omitempty"`
}

func New(config Config) *Client {
	if config.BaseURL == "" {
		config.BaseURL = "https://generativelanguage.googleapis.com"
	}
	if config.Model == "" {
		config.Model = "gemini-1.5-flash"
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
		req := c.buildRequest(prompt, options)

		// Make HTTP request
		resp, err := c.makeRequest(ctx, req)
		if err != nil {
			return fmt.Errorf("failed to make request: %w", err)
		}

		// Parse response
		var genResp GenerateContentResponse
		if err := json.Unmarshal(resp, &genResp); err != nil {
			return fmt.Errorf("failed to parse response: %w", err)
		}

		if len(genResp.Candidates) == 0 {
			return fmt.Errorf("no candidates in response")
		}

		candidate := genResp.Candidates[0]
		if len(candidate.Content.Parts) == 0 {
			return fmt.Errorf("no content parts in response")
		}

		// Extract text content
		var text strings.Builder
		for _, part := range candidate.Content.Parts {
			text.WriteString(part.Text)
		}

		// Handle usage metadata
		var tokenUsage llms.TokenUsage
		if genResp.UsageMetadata != nil {
			tokenUsage = llms.TokenUsage{
				PromptTokens:     genResp.UsageMetadata.PromptTokenCount,
				CompletionTokens: genResp.UsageMetadata.CandidatesTokenCount,
				TotalTokens:      genResp.UsageMetadata.TotalTokenCount,
			}
		}

		response = llms.Response{
			Text:         text.String(),
			TokensUsed:   tokenUsage,
			Model:        c.model,
			Provider:     "google",
			Duration:     time.Since(startTime),
			FinishReason: candidate.FinishReason,
			Metadata: map[string]any{
				"index":          candidate.Index,
				"safety_ratings": candidate.SafetyRatings,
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
	req := c.buildRequest(prompt, options)

	// Make streaming HTTP request
	httpReq, err := c.buildHTTPRequest(ctx, req, true)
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
				if line == "" {
					continue
				}

				// Gemini streaming format is different from OpenAI
				var streamResp StreamResponse
				if err := json.Unmarshal([]byte(line), &streamResp); err != nil {
					continue
				}

				if len(streamResp.Candidates) > 0 {
					candidate := streamResp.Candidates[0]
					if len(candidate.Content.Parts) > 0 {
						for _, part := range candidate.Content.Parts {
							if part.Text != "" {
								tokenChan <- llms.Token{
									Text:       part.Text,
									IsComplete: false,
									TokenIndex: tokenIndex,
								}
								tokenIndex++
							}
						}
					}

					if candidate.FinishReason != "" && candidate.FinishReason != "STOP" {
						tokenChan <- llms.Token{
							Text:         "",
							IsComplete:   true,
							TokenIndex:   tokenIndex,
							FinishReason: candidate.FinishReason,
						}
						return
					}
				}
			}
		}

		// Send completion token
		tokenChan <- llms.Token{
			Text:       "",
			IsComplete: true,
			TokenIndex: tokenIndex,
		}
	}()

	return tokenChan, nil
}

func (c *Client) GetProvider() string {
	return "google"
}

func (c *Client) GetModel() string {
	return c.model
}

func (c *Client) Close() error {
	// Nothing to clean up for HTTP client
	return nil
}

// buildRequest builds a GenerateContentRequest from the prompt and options
func (c *Client) buildRequest(prompt string, options *llms.CallOptions) GenerateContentRequest {
	contents := []Content{
		{
			Role: "user",
			Parts: []Part{
				{Text: prompt},
			},
		},
	}

	req := GenerateContentRequest{
		Contents: contents,
	}

	// Add system instruction if provided
	if options.SystemPrompt != "" {
		req.SystemInstruction = &Content{
			Parts: []Part{
				{Text: options.SystemPrompt},
			},
		}
	}

	// Build generation config
	genConfig := &GenerationConfig{}
	hasConfig := false

	if options.Temperature != nil {
		genConfig.Temperature = options.Temperature
		hasConfig = true
	}
	if options.TopP != nil {
		genConfig.TopP = options.TopP
		hasConfig = true
	}
	if options.MaxTokens != nil {
		genConfig.MaxOutputTokens = options.MaxTokens
		hasConfig = true
	}
	if len(options.Stop) > 0 {
		genConfig.StopSequences = options.Stop
		hasConfig = true
	}

	// Handle structured output
	if options.ResponseFormat != nil {
		if options.ResponseFormat.Type == "json_object" {
			genConfig.ResponseMimeType = "application/json"
			hasConfig = true
		} else if options.ResponseFormat.Type == "json_schema" && options.ResponseFormat.JSONSchema != nil {
			genConfig.ResponseMimeType = "application/json"
			genConfig.ResponseSchema = convertToGeminiSchema(options.ResponseFormat.JSONSchema.Schema)
			hasConfig = true
		}
	}

	if hasConfig {
		req.GenerationConfig = genConfig
	}

	// Add default safety settings
	req.SafetySettings = []SafetySetting{
		{Category: "HARM_CATEGORY_HARASSMENT", Threshold: "BLOCK_MEDIUM_AND_ABOVE"},
		{Category: "HARM_CATEGORY_HATE_SPEECH", Threshold: "BLOCK_MEDIUM_AND_ABOVE"},
		{Category: "HARM_CATEGORY_SEXUALLY_EXPLICIT", Threshold: "BLOCK_MEDIUM_AND_ABOVE"},
		{Category: "HARM_CATEGORY_DANGEROUS_CONTENT", Threshold: "BLOCK_MEDIUM_AND_ABOVE"},
	}

	return req
}

func convertToGeminiSchema(schema map[string]interface{}) *Schema {
	geminiSchema := &Schema{}

	if schemaType, ok := schema["type"].(string); ok {
		geminiSchema.Type = schemaType
	}

	if description, ok := schema["description"].(string); ok {
		geminiSchema.Description = description
	}

	if properties, ok := schema["properties"].(map[string]interface{}); ok {
		geminiSchema.Properties = make(map[string]*Schema)
		for key, prop := range properties {
			if propMap, ok := prop.(map[string]interface{}); ok {
				geminiSchema.Properties[key] = convertToGeminiSchema(propMap)
			}
		}
	}

	if required, ok := schema["required"].([]interface{}); ok {
		geminiSchema.Required = make([]string, len(required))
		for i, req := range required {
			if reqStr, ok := req.(string); ok {
				geminiSchema.Required[i] = reqStr
			}
		}
	}

	if items, ok := schema["items"].(map[string]interface{}); ok {
		geminiSchema.Items = convertToGeminiSchema(items)
	}

	return geminiSchema
}

func (c *Client) makeRequest(ctx context.Context, req GenerateContentRequest) ([]byte, error) {
	httpReq, err := c.buildHTTPRequest(ctx, req, false)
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

// buildHTTPRequest builds an HTTP request from a GenerateContentRequest
func (c *Client) buildHTTPRequest(ctx context.Context, req GenerateContentRequest, stream bool) (*http.Request, error) {
	jsonData, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}

	// Build Gemini API endpoint URL
	endpoint := "generateContent"
	if stream {
		endpoint = "streamGenerateContent"
	}

	url := fmt.Sprintf("%s/v1beta/models/%s:%s?key=%s",
		c.baseURL, c.model, endpoint, c.apiKey)

	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, err
	}

	httpReq.Header.Set("Content-Type", "application/json")

	return httpReq, nil
}

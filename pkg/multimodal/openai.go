package multimodal

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type OpenAIMultiModalClient struct {
	apiKey     string
	baseURL    string
	model      string
	httpClient *http.Client
	processor  Processor
}

type OpenAIMultiModalConfig struct {
	APIKey    string
	BaseURL   string
	Model     string
	Processor Processor
	Timeout   time.Duration
}

func NewOpenAIMultiModalClient(config OpenAIMultiModalConfig) (*OpenAIMultiModalClient, error) {
	if config.APIKey == "" {
		return nil, fmt.Errorf("API key is required")
	}

	if config.BaseURL == "" {
		config.BaseURL = "https://api.openai.com/v1"
	}

	if config.Model == "" {
		config.Model = "gpt-4-vision-preview"
	}

	if config.Timeout == 0 {
		config.Timeout = 30 * time.Second
	}

	if config.Processor == nil {
		config.Processor = NewDefaultProcessor(ProcessorConfig{})
	}

	return &OpenAIMultiModalClient{
		apiKey:  config.APIKey,
		baseURL: config.BaseURL,
		model:   config.Model,
		httpClient: &http.Client{
			Timeout: config.Timeout,
		},
		processor: config.Processor,
	}, nil
}

func (c *OpenAIMultiModalClient) GenerateFromMultiModal(ctx context.Context, messages []*MultiModalMessage, opts ...MultiModalOption) (*MultiModalResponse, error) {
	startTime := time.Now()

	// Apply options
	callOpts := ApplyMultiModalOptions(opts...)

	// Build request
	request, err := c.buildMultiModalRequest(messages, callOpts)
	if err != nil {
		return nil, fmt.Errorf("failed to build request: %w", err)
	}

	// Make API call
	response, err := c.makeAPICall(ctx, request)
	if err != nil {
		return nil, fmt.Errorf("API call failed: %w", err)
	}

	// Parse response
	return c.parseMultiModalResponse(response, time.Since(startTime))
}

func (c *OpenAIMultiModalClient) StreamFromMultiModal(ctx context.Context, messages []*MultiModalMessage, opts ...MultiModalOption) (<-chan *MultiModalToken, error) {
	// Apply options
	callOpts := ApplyMultiModalOptions(opts...)

	// Build streaming request
	request, err := c.buildMultiModalRequest(messages, callOpts)
	if err != nil {
		return nil, fmt.Errorf("failed to build request: %w", err)
	}

	// Enable streaming
	request.Stream = true

	// Create token channel
	tokenChan := make(chan *MultiModalToken, 10)

	// Start streaming in goroutine
	go func() {
		defer close(tokenChan)

		if err := c.streamAPICall(ctx, request, tokenChan); err != nil {
			// Send error token
			tokenChan <- &MultiModalToken{
				Text:       "",
				IsComplete: true,
				Metadata:   map[string]interface{}{"error": err.Error()},
			}
		}
	}()

	return tokenChan, nil
}

func (c *OpenAIMultiModalClient) GetMultiModalCapabilities() MultiModalCapabilities {
	return MultiModalCapabilities{
		SupportedInputTypes:  []MediaType{MediaTypeImage, MediaTypeText},
		SupportedOutputTypes: []MediaType{MediaTypeText},
		MaxInputSize:         20 * 1024 * 1024, // 20MB
		MaxOutputSize:        4096,              // 4K tokens
		SupportedFormats: map[MediaType][]ContentFormat{
			MediaTypeImage: {FormatJPEG, FormatPNG, FormatGIF, FormatWEBP},
			MediaTypeText:  {FormatTXT, FormatMD},
		},
		Features: []string{
			"image_understanding",
			"text_generation",
			"image_description",
			"visual_question_answering",
		},
	}
}

type openAIMultiModalRequest struct {
	Model       string                    `json:"model"`
	Messages    []openAIMultiModalMessage `json:"messages"`
	MaxTokens   *int                      `json:"max_tokens,omitempty"`
	Temperature *float64                  `json:"temperature,omitempty"`
	TopP        *float64                  `json:"top_p,omitempty"`
	Stream      bool                      `json:"stream,omitempty"`
}

type openAIMultiModalMessage struct {
	Role    string                     `json:"role"`
	Content []openAIMultiModalContent  `json:"content"`
}

type openAIMultiModalContent struct {
	Type     string                    `json:"type"`
	Text     string                    `json:"text,omitempty"`
	ImageURL *openAIImageURL           `json:"image_url,omitempty"`
}

type openAIImageURL struct {
	URL    string `json:"url"`
	Detail string `json:"detail,omitempty"`
}

type openAIMultiModalResponse struct {
	ID      string                      `json:"id"`
	Object  string                      `json:"object"`
	Created int64                       `json:"created"`
	Model   string                      `json:"model"`
	Choices []openAIMultiModalChoice    `json:"choices"`
	Usage   openAITokenUsage            `json:"usage"`
}

type openAIMultiModalChoice struct {
	Index        int                     `json:"index"`
	Message      openAIMultiModalMessage `json:"message"`
	FinishReason string                  `json:"finish_reason"`
}

type openAITokenUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type openAIStreamResponse struct {
	ID      string                        `json:"id"`
	Object  string                        `json:"object"`
	Created int64                         `json:"created"`
	Model   string                        `json:"model"`
	Choices []openAIStreamChoice          `json:"choices"`
}

type openAIStreamChoice struct {
	Index int                           `json:"index"`
	Delta openAIStreamDelta             `json:"delta"`
	FinishReason *string                `json:"finish_reason"`
}

type openAIStreamDelta struct {
	Role    string `json:"role,omitempty"`
	Content string `json:"content,omitempty"`
}

// buildMultiModalRequest builds the API request
func (c *OpenAIMultiModalClient) buildMultiModalRequest(messages []*MultiModalMessage, opts *MultiModalCallOptions) (*openAIMultiModalRequest, error) {
	if len(messages) == 0 {
		return nil, fmt.Errorf("no messages provided")
	}

	// Convert messages to OpenAI format
	openAIMessages := make([]openAIMultiModalMessage, 0, len(messages))

	for _, msg := range messages {
		openAIMsg, err := c.convertMessage(msg)
		if err != nil {
			return nil, fmt.Errorf("failed to convert message: %w", err)
		}
		openAIMessages = append(openAIMessages, openAIMsg)
	}

	// Build request
	request := &openAIMultiModalRequest{
		Model:    c.model,
		Messages: openAIMessages,
	}

	// Apply options
	if opts != nil {
		if opts.Model != "" {
			request.Model = opts.Model
		}
		if opts.MaxTokens != nil {
			request.MaxTokens = opts.MaxTokens
		}
		if opts.Temperature != nil {
			request.Temperature = opts.Temperature
		}
		if opts.TopP != nil {
			request.TopP = opts.TopP
		}
	}

	return request, nil
}

func (c *OpenAIMultiModalClient) convertMessage(msg *MultiModalMessage) (openAIMultiModalMessage, error) {
	openAIMsg := openAIMultiModalMessage{
		Role:    msg.Role,
		Content: make([]openAIMultiModalContent, 0),
	}

	// Add text content if present
	if msg.Text != "" {
		openAIMsg.Content = append(openAIMsg.Content, openAIMultiModalContent{
			Type: "text",
			Text: msg.Text,
		})
	}

	// Add media content
	for _, content := range msg.Contents {
		switch content.Type {
		case MediaTypeImage:
			imageContent, err := c.convertImageContent(content)
			if err != nil {
				return openAIMsg, fmt.Errorf("failed to convert image content: %w", err)
			}
			openAIMsg.Content = append(openAIMsg.Content, imageContent)

		case MediaTypeText:
			openAIMsg.Content = append(openAIMsg.Content, openAIMultiModalContent{
				Type: "text",
				Text: string(content.Data),
			})

		default:
			return openAIMsg, fmt.Errorf("unsupported content type: %s", content.Type)
		}
	}

	return openAIMsg, nil
}

func (c *OpenAIMultiModalClient) convertImageContent(content *MediaContent) (openAIMultiModalContent, error) {
	var imageURL string

	if content.URL != "" {
		// Use provided URL
		imageURL = content.URL
	} else if len(content.Data) > 0 {
		// Encode image data as base64 data URL
		mimeType := content.MimeType
		if mimeType == "" {
			// Determine MIME type from format
			switch content.Format {
			case FormatJPEG:
				mimeType = "image/jpeg"
			case FormatPNG:
				mimeType = "image/png"
			case FormatGIF:
				mimeType = "image/gif"
			case FormatWEBP:
				mimeType = "image/webp"
			default:
				mimeType = "image/jpeg" // Default
			}
		}

		base64Data := base64.StdEncoding.EncodeToString(content.Data)
		imageURL = fmt.Sprintf("data:%s;base64,%s", mimeType, base64Data)
	} else {
		return openAIMultiModalContent{}, fmt.Errorf("no image data or URL provided")
	}

	return openAIMultiModalContent{
		Type: "image_url",
		ImageURL: &openAIImageURL{
			URL:    imageURL,
			Detail: "auto", // Can be "low", "high", or "auto"
		},
	}, nil
}

func (c *OpenAIMultiModalClient) makeAPICall(ctx context.Context, request *openAIMultiModalRequest) (*openAIMultiModalResponse, error) {
	// Serialize request
	requestBody, err := json.Marshal(request)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	// Create HTTP request
	url := c.baseURL + "/chat/completions"
	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(requestBody))
	if err != nil {
		return nil, fmt.Errorf("failed to create HTTP request: %w", err)
	}

	// Set headers
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)

	// Make request
	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("HTTP request failed: %w", err)
	}
	defer resp.Body.Close()

	// Read response
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	// Check status code
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API request failed with status %d: %s", resp.StatusCode, string(responseBody))
	}

	// Parse response
	var openAIResp openAIMultiModalResponse
	if err := json.Unmarshal(responseBody, &openAIResp); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	return &openAIResp, nil
}

func (c *OpenAIMultiModalClient) streamAPICall(ctx context.Context, request *openAIMultiModalRequest, tokenChan chan<- *MultiModalToken) error {
	// Serialize request
	requestBody, err := json.Marshal(request)
	if err != nil {
		return fmt.Errorf("failed to marshal request: %w", err)
	}

	// Create HTTP request
	url := c.baseURL + "/chat/completions"
	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(requestBody))
	if err != nil {
		return fmt.Errorf("failed to create HTTP request: %w", err)
	}

	// Set headers
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	httpReq.Header.Set("Accept", "text/event-stream")

	// Make request
	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return fmt.Errorf("HTTP request failed: %w", err)
	}
	defer resp.Body.Close()

	// Check status code
	if resp.StatusCode != http.StatusOK {
		responseBody, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("API request failed with status %d: %s", resp.StatusCode, string(responseBody))
	}

	// Process streaming response
	return c.processStreamingResponse(resp.Body, tokenChan)
}

func (c *OpenAIMultiModalClient) processStreamingResponse(reader io.Reader, tokenChan chan<- *MultiModalToken) error {
	decoder := json.NewDecoder(reader)
	tokenIndex := 0

	for {
		var line string
		if err := decoder.Decode(&line); err != nil {
			if err == io.EOF {
				break
			}
			return fmt.Errorf("failed to decode stream line: %w", err)
		}

		// Skip empty lines and comments
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, ":") {
			continue
		}

		// Parse SSE format
		if strings.HasPrefix(line, "data: ") {
			data := strings.TrimPrefix(line, "data: ")
			
			// Check for stream end
			if data == "[DONE]" {
				tokenChan <- &MultiModalToken{
					IsComplete:  true,
					TokenIndex:  tokenIndex,
				}
				break
			}

			// Parse JSON data
			var streamResp openAIStreamResponse
			if err := json.Unmarshal([]byte(data), &streamResp); err != nil {
				continue // Skip malformed data
			}

			// Process choices
			for _, choice := range streamResp.Choices {
				token := &MultiModalToken{
					Text:       choice.Delta.Content,
					IsComplete: choice.FinishReason != nil,
					TokenIndex: tokenIndex,
				}

				if choice.FinishReason != nil {
					token.FinishReason = *choice.FinishReason
				}

				tokenChan <- token
				tokenIndex++
			}
		}
	}

	return nil
}

func (c *OpenAIMultiModalClient) parseMultiModalResponse(openAIResp *openAIMultiModalResponse, duration time.Duration) (*MultiModalResponse, error) {
	if len(openAIResp.Choices) == 0 {
		return nil, fmt.Errorf("no choices in response")
	}

	choice := openAIResp.Choices[0]
	
	// Extract text from content
	var text string
	for _, content := range choice.Message.Content {
		if content.Type == "text" {
			text += content.Text
		}
	}

	return &MultiModalResponse{
		Text: text,
		TokensUsed: TokenUsage{
			PromptTokens:     openAIResp.Usage.PromptTokens,
			CompletionTokens: openAIResp.Usage.CompletionTokens,
			TotalTokens:      openAIResp.Usage.TotalTokens,
		},
		Model:        openAIResp.Model,
		Provider:     "openai",
		Duration:     duration,
		FinishReason: choice.FinishReason,
		Metadata: map[string]interface{}{
			"id":      openAIResp.ID,
			"created": openAIResp.Created,
		},
	}, nil
}

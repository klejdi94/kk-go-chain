package llms

import (
	"context"
	"time"
)

type Response struct {
	Text         string         `json:"text"`
	TokensUsed   TokenUsage     `json:"tokens_used"`
	Model        string         `json:"model"`
	Provider     string         `json:"provider"`
	Duration     time.Duration  `json:"duration"`
	Metadata     map[string]any `json:"metadata,omitempty"`
	FinishReason string         `json:"finish_reason,omitempty"`
}

type TokenUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type Token struct {
	Text         string         `json:"text"`
	IsComplete   bool           `json:"is_complete"`
	TokenIndex   int            `json:"token_index"`
	FinishReason string         `json:"finish_reason,omitempty"`
	Metadata     map[string]any `json:"metadata,omitempty"`
}

type Option func(*CallOptions)
type CallOptions struct {
	Temperature      *float64        `json:"temperature,omitempty"`
	MaxTokens        *int            `json:"max_tokens,omitempty"`
	TopP             *float64        `json:"top_p,omitempty"`
	FrequencyPenalty *float64        `json:"frequency_penalty,omitempty"`
	PresencePenalty  *float64        `json:"presence_penalty,omitempty"`
	Stop             []string        `json:"stop,omitempty"`
	Model            string          `json:"model,omitempty"`
	SystemPrompt     string          `json:"system_prompt,omitempty"`
	Metadata         map[string]any  `json:"metadata,omitempty"`
	ResponseFormat   *ResponseFormat `json:"response_format,omitempty"`
	JSONSchema       *JSONSchema     `json:"json_schema,omitempty"`
}

type ResponseFormat struct {
	Type       string      `json:"type"`
	JSONSchema *JSONSchema `json:"json_schema,omitempty"`
}
type JSONSchema struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description,omitempty"`
	Schema      map[string]interface{} `json:"schema"`
	Strict      bool                   `json:"strict,omitempty"`
}

type LLM interface {
	Generate(ctx context.Context, prompt string, opts ...Option) (Response, error)
	Stream(ctx context.Context, prompt string, opts ...Option) (<-chan Token, error)
	GetProvider() string
	GetModel() string
	Close() error
}

func WithTemperature(temp float64) Option {
	return func(opts *CallOptions) {
		opts.Temperature = &temp
	}
}

func WithMaxTokens(tokens int) Option {
	return func(opts *CallOptions) {
		opts.MaxTokens = &tokens
	}
}

func WithTopP(topP float64) Option {
	return func(opts *CallOptions) {
		opts.TopP = &topP
	}
}

func WithFrequencyPenalty(penalty float64) Option {
	return func(opts *CallOptions) {
		opts.FrequencyPenalty = &penalty
	}
}

func WithPresencePenalty(penalty float64) Option {
	return func(opts *CallOptions) {
		opts.PresencePenalty = &penalty
	}
}

func WithStop(stop []string) Option {
	return func(opts *CallOptions) {
		opts.Stop = stop
	}
}

func WithModel(model string) Option {
	return func(opts *CallOptions) {
		opts.Model = model
	}
}

func WithSystemPrompt(prompt string) Option {
	return func(opts *CallOptions) {
		opts.SystemPrompt = prompt
	}
}

func WithMetadata(metadata map[string]any) Option {
	return func(opts *CallOptions) {
		opts.Metadata = metadata
	}
}

func WithJSONOutput() Option {
	return func(opts *CallOptions) {
		opts.ResponseFormat = &ResponseFormat{
			Type: "json_object",
		}
	}
}

func WithJSONSchema(schema *JSONSchema) Option {
	return func(opts *CallOptions) {
		opts.ResponseFormat = &ResponseFormat{
			Type:       "json_schema",
			JSONSchema: schema,
		}
		opts.JSONSchema = schema
	}
}

func WithResponseFormat(format *ResponseFormat) Option {
	return func(opts *CallOptions) {
		opts.ResponseFormat = format
	}
}

func ApplyOptions(opts ...Option) *CallOptions {
	options := &CallOptions{}
	for _, opt := range opts {
		opt(options)
	}
	return options
}

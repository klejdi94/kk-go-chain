package embeddings

import (
	"context"
	"time"
)

type EmbeddingResult struct {
	Embeddings [][]float32    `json:"embeddings"`
	Model      string         `json:"model"`
	Provider   string         `json:"provider"`
	Duration   time.Duration  `json:"duration"`
	TokensUsed int            `json:"tokens_used"`
	Metadata   map[string]any `json:"metadata,omitempty"`
}

type EmbeddingOptions struct {
	Model    string         `json:"model,omitempty"`
	Metadata map[string]any `json:"metadata,omitempty"`
}

type EmbeddingOption func(*EmbeddingOptions)

type Embedder interface {
	// Embed creates embeddings for the given texts
	Embed(ctx context.Context, texts []string, opts ...EmbeddingOption) (EmbeddingResult, error)

	// EmbedSingle creates an embedding for a single text (convenience method)
	EmbedSingle(ctx context.Context, text string, opts ...EmbeddingOption) ([]float32, error)

	// GetProvider returns the provider name (e.g., "openai", "huggingface")
	GetProvider() string

	// GetModel returns the model name being used
	GetModel() string

	// GetDimensions returns the dimensionality of the embeddings
	GetDimensions() int

	// Close cleans up any resources
	Close() error
}

func WithEmbeddingModel(model string) EmbeddingOption {
	return func(opts *EmbeddingOptions) {
		opts.Model = model
	}
}

func WithEmbeddingMetadata(metadata map[string]any) EmbeddingOption {
	return func(opts *EmbeddingOptions) {
		opts.Metadata = metadata
	}
}

func ApplyEmbeddingOptions(opts ...EmbeddingOption) *EmbeddingOptions {
	options := &EmbeddingOptions{}
	for _, opt := range opts {
		opt(options)
	}
	return options
}

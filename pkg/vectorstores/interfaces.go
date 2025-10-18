package vectorstores

import (
	"context"
	"time"
)

type SearchResult struct {
	ID       string         `json:"id"`
	Score    float64        `json:"score"`
	Vector   []float32      `json:"vector,omitempty"`
	Metadata map[string]any `json:"metadata,omitempty"`
	Content  string         `json:"content,omitempty"`
}

type QueryResult struct {
	Results  []SearchResult `json:"results"`
	Duration time.Duration  `json:"duration"`
	Metadata map[string]any `json:"metadata,omitempty"`
}

type Document struct {
	ID       string         `json:"id"`
	Content  string         `json:"content"`
	Vector   []float32      `json:"vector"`
	Metadata map[string]any `json:"metadata,omitempty"`
}

type QueryOptions struct {
	TopK            int            `json:"top_k,omitempty"`
	MinScore        *float64       `json:"min_score,omitempty"`
	MaxScore        *float64       `json:"max_score,omitempty"`
	IncludeVectors  bool           `json:"include_vectors,omitempty"`
	IncludeMetadata bool           `json:"include_metadata,omitempty"`
	MetadataFilter  map[string]any `json:"metadata_filter,omitempty"`
	Namespace       string         `json:"namespace,omitempty"`
}

type UpsertOptions struct {
	Namespace string         `json:"namespace,omitempty"`
	Metadata  map[string]any `json:"metadata,omitempty"`
}

type QueryOption func(*QueryOptions)

type UpsertOption func(*UpsertOptions)

type VectorStore interface {
	// Upsert inserts or updates documents in the vector store
	Upsert(ctx context.Context, documents []Document, opts ...UpsertOption) error

	// Query searches for similar vectors
	Query(ctx context.Context, vector []float32, opts ...QueryOption) (QueryResult, error)

	// QueryByText searches using text (requires embedder integration)
	QueryByText(ctx context.Context, text string, opts ...QueryOption) (QueryResult, error)

	// Delete removes documents by IDs
	Delete(ctx context.Context, ids []string, opts ...UpsertOption) error

	// GetByID retrieves documents by their IDs
	GetByID(ctx context.Context, ids []string, opts ...QueryOption) ([]Document, error)

	// ListCollections returns available collections/indexes
	ListCollections(ctx context.Context) ([]string, error)

	// CreateCollection creates a new collection/index
	CreateCollection(ctx context.Context, name string, dimension int, metadata map[string]any) error

	// DeleteCollection deletes a collection/index
	DeleteCollection(ctx context.Context, name string) error

	// GetProvider returns the provider name (e.g., "weaviate", "pinecone")
	GetProvider() string

	// Close cleans up any resources
	Close() error
}

func WithTopK(topK int) QueryOption {
	return func(opts *QueryOptions) {
		opts.TopK = topK
	}
}

func WithMinScore(score float64) QueryOption {
	return func(opts *QueryOptions) {
		opts.MinScore = &score
	}
}

func WithMaxScore(score float64) QueryOption {
	return func(opts *QueryOptions) {
		opts.MaxScore = &score
	}
}

func WithIncludeVectors(include bool) QueryOption {
	return func(opts *QueryOptions) {
		opts.IncludeVectors = include
	}
}

func WithIncludeMetadata(include bool) QueryOption {
	return func(opts *QueryOptions) {
		opts.IncludeMetadata = include
	}
}

func WithMetadataFilter(filter map[string]any) QueryOption {
	return func(opts *QueryOptions) {
		opts.MetadataFilter = filter
	}
}

func WithQueryNamespace(namespace string) QueryOption {
	return func(opts *QueryOptions) {
		opts.Namespace = namespace
	}
}

func WithUpsertNamespace(namespace string) UpsertOption {
	return func(opts *UpsertOptions) {
		opts.Namespace = namespace
	}
}

func WithUpsertMetadata(metadata map[string]any) UpsertOption {
	return func(opts *UpsertOptions) {
		opts.Metadata = metadata
	}
}

func ApplyQueryOptions(opts ...QueryOption) *QueryOptions {
	options := &QueryOptions{
		TopK:            10, // Default top-k
		IncludeMetadata: true,
	}
	for _, opt := range opts {
		opt(options)
	}
	return options
}

func ApplyUpsertOptions(opts ...UpsertOption) *UpsertOptions {
	options := &UpsertOptions{}
	for _, opt := range opts {
		opt(options)
	}
	return options
}

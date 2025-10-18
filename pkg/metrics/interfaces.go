package metrics

import (
	"context"
	"time"
)

type LLMMetrics struct {
	Provider         string         `json:"provider"`
	Model            string         `json:"model"`
	Duration         time.Duration  `json:"duration"`
	PromptTokens     int            `json:"prompt_tokens"`
	CompletionTokens int            `json:"completion_tokens"`
	TotalTokens      int            `json:"total_tokens"`
	Success          bool           `json:"success"`
	Error            string         `json:"error,omitempty"`
	Timestamp        time.Time      `json:"timestamp"`
	Metadata         map[string]any `json:"metadata,omitempty"`
}

type EmbeddingMetrics struct {
	Provider   string         `json:"provider"`
	Model      string         `json:"model"`
	Duration   time.Duration  `json:"duration"`
	TextCount  int            `json:"text_count"`
	TokensUsed int            `json:"tokens_used"`
	Success    bool           `json:"success"`
	Error      string         `json:"error,omitempty"`
	Timestamp  time.Time      `json:"timestamp"`
	Metadata   map[string]any `json:"metadata,omitempty"`
}

type VectorStoreMetrics struct {
	Provider      string         `json:"provider"`
	Operation     string         `json:"operation"` // "query", "upsert", "delete"
	Duration      time.Duration  `json:"duration"`
	DocumentCount int            `json:"document_count"`
	ResultCount   int            `json:"result_count"`
	Success       bool           `json:"success"`
	Error         string         `json:"error,omitempty"`
	Timestamp     time.Time      `json:"timestamp"`
	Metadata      map[string]any `json:"metadata,omitempty"`
}

type ChainMetrics struct {
	ChainType string         `json:"chain_type"` // "sequential", "parallel"
	Duration  time.Duration  `json:"duration"`
	StepCount int            `json:"step_count"`
	Success   bool           `json:"success"`
	Error     string         `json:"error,omitempty"`
	Timestamp time.Time      `json:"timestamp"`
	Metadata  map[string]any `json:"metadata,omitempty"`
}

type AggregatedMetrics struct {
	TimeWindow     time.Duration `json:"time_window"`
	LLMCalls       int           `json:"llm_calls"`
	EmbeddingCalls int           `json:"embedding_calls"`
	VectorQueries  int           `json:"vector_queries"`
	ChainRuns      int           `json:"chain_runs"`
	TotalTokens    int           `json:"total_tokens"`
	AvgLatency     time.Duration `json:"avg_latency"`
	ErrorRate      float64       `json:"error_rate"`
	Timestamp      time.Time     `json:"timestamp"`
}

type KPICollector interface {
	// Record methods for different operation types
	RecordLLMCall(ctx context.Context, metrics LLMMetrics)
	RecordEmbedding(ctx context.Context, metrics EmbeddingMetrics)
	RecordVectorStore(ctx context.Context, metrics VectorStoreMetrics)
	RecordChain(ctx context.Context, metrics ChainMetrics)

	// Export methods
	ExportMetrics() map[string]any
	ExportPrometheus() ([]byte, error)
	ExportJSON() ([]byte, error)

	// Query methods
	GetAggregatedMetrics(ctx context.Context, window time.Duration) (AggregatedMetrics, error)
	GetLLMMetrics(ctx context.Context, provider string, since time.Time) ([]LLMMetrics, error)
	GetEmbeddingMetrics(ctx context.Context, provider string, since time.Time) ([]EmbeddingMetrics, error)
	GetVectorStoreMetrics(ctx context.Context, provider string, since time.Time) ([]VectorStoreMetrics, error)

	// Management methods
	Reset() error
	Close() error
}

type MetricsConfig struct {
	Enabled           bool          `json:"enabled" yaml:"enabled"`
	PrometheusEnabled bool          `json:"prometheus_enabled" yaml:"prometheus_enabled"`
	PrometheusPort    int           `json:"prometheus_port" yaml:"prometheus_port"`
	RetentionPeriod   time.Duration `json:"retention_period" yaml:"retention_period"`
	FlushInterval     time.Duration `json:"flush_interval" yaml:"flush_interval"`
	BufferSize        int           `json:"buffer_size" yaml:"buffer_size"`
}

func DefaultMetricsConfig() MetricsConfig {
	return MetricsConfig{
		Enabled:           true,
		PrometheusEnabled: false,
		PrometheusPort:    9090,
		RetentionPeriod:   24 * time.Hour,
		FlushInterval:     30 * time.Second,
		BufferSize:        1000,
	}
}

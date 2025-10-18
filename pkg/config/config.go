package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Providers    map[string]ProviderConfig    `json:"providers" yaml:"providers"`
	Embeddings   map[string]EmbeddingConfig   `json:"embeddings" yaml:"embeddings"`
	VectorStores map[string]VectorStoreConfig `json:"vectorstores" yaml:"vectorstores"`
	Metrics      MetricsConfig                `json:"metrics" yaml:"metrics"`
	Tracing      TracingConfig                `json:"tracing" yaml:"tracing"`
	Chains       ChainsConfig                 `json:"chains" yaml:"chains"`
	Memory       MemoryConfig                 `json:"memory" yaml:"memory"`
}

type ProviderConfig struct {
	APIKey      string         `json:"api_key" yaml:"api_key"`
	BaseURL     string         `json:"base_url,omitempty" yaml:"base_url,omitempty"`
	Model       string         `json:"model" yaml:"model"`
	Temperature *float64       `json:"temperature,omitempty" yaml:"temperature,omitempty"`
	MaxTokens   *int           `json:"max_tokens,omitempty" yaml:"max_tokens,omitempty"`
	Timeout     time.Duration  `json:"timeout,omitempty" yaml:"timeout,omitempty"`
	Retries     int            `json:"retries,omitempty" yaml:"retries,omitempty"`
	Metadata    map[string]any `json:"metadata,omitempty" yaml:"metadata,omitempty"`
}

type EmbeddingConfig struct {
	APIKey     string         `json:"api_key" yaml:"api_key"`
	BaseURL    string         `json:"base_url,omitempty" yaml:"base_url,omitempty"`
	Model      string         `json:"model" yaml:"model"`
	Dimensions int            `json:"dimensions,omitempty" yaml:"dimensions,omitempty"`
	Timeout    time.Duration  `json:"timeout,omitempty" yaml:"timeout,omitempty"`
	Retries    int            `json:"retries,omitempty" yaml:"retries,omitempty"`
	Metadata   map[string]any `json:"metadata,omitempty" yaml:"metadata,omitempty"`
}

type VectorStoreConfig struct {
	URL        string         `json:"url" yaml:"url"`
	APIKey     string         `json:"api_key,omitempty" yaml:"api_key,omitempty"`
	Index      string         `json:"index,omitempty" yaml:"index,omitempty"`
	Namespace  string         `json:"namespace,omitempty" yaml:"namespace,omitempty"`
	Dimensions int            `json:"dimensions,omitempty" yaml:"dimensions,omitempty"`
	Timeout    time.Duration  `json:"timeout,omitempty" yaml:"timeout,omitempty"`
	Retries    int            `json:"retries,omitempty" yaml:"retries,omitempty"`
	Metadata   map[string]any `json:"metadata,omitempty" yaml:"metadata,omitempty"`
}

type MetricsConfig struct {
	Enabled           bool          `json:"enabled" yaml:"enabled"`
	PrometheusEnabled bool          `json:"prometheus_enabled" yaml:"prometheus_enabled"`
	PrometheusPort    int           `json:"prometheus_port" yaml:"prometheus_port"`
	RetentionPeriod   time.Duration `json:"retention_period" yaml:"retention_period"`
	FlushInterval     time.Duration `json:"flush_interval" yaml:"flush_interval"`
	BufferSize        int           `json:"buffer_size" yaml:"buffer_size"`
}

type TracingConfig struct {
	Enabled     bool    `json:"enabled" yaml:"enabled"`
	ServiceName string  `json:"service_name" yaml:"service_name"`
	Endpoint    string  `json:"endpoint,omitempty" yaml:"endpoint,omitempty"`
	SampleRate  float64 `json:"sample_rate,omitempty" yaml:"sample_rate,omitempty"`
}

type ChainsConfig struct {
	DefaultTimeout time.Duration `json:"default_timeout" yaml:"default_timeout"`
	MaxConcurrency int           `json:"max_concurrency" yaml:"max_concurrency"`
	RetryAttempts  int           `json:"retry_attempts" yaml:"retry_attempts"`
	RetryDelay     time.Duration `json:"retry_delay" yaml:"retry_delay"`
}

type MemoryConfig struct {
	Type                string        `json:"type" yaml:"type"` // "in-memory", "vector", "hybrid"
	VectorStore         string        `json:"vector_store,omitempty" yaml:"vector_store,omitempty"`
	MaxSize             int           `json:"max_size,omitempty" yaml:"max_size,omitempty"`
	TTL                 time.Duration `json:"ttl,omitempty" yaml:"ttl,omitempty"`
	SimilarityThreshold float64       `json:"similarity_threshold,omitempty" yaml:"similarity_threshold,omitempty"`
}

func Load(configPath string) (*Config, error) {
	// Expand environment variables in the path
	configPath = os.ExpandEnv(configPath)

	// Read the file
	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file %s: %w", configPath, err)
	}

	// Parse based on file extension
	var config Config
	ext := strings.ToLower(filepath.Ext(configPath))

	switch ext {
	case ".yaml", ".yml":
		if err := yaml.Unmarshal(data, &config); err != nil {
			return nil, fmt.Errorf("failed to parse YAML config: %w", err)
		}
	case ".json":
		if err := json.Unmarshal(data, &config); err != nil {
			return nil, fmt.Errorf("failed to parse JSON config: %w", err)
		}
	default:
		return nil, fmt.Errorf("unsupported config file format: %s", ext)
	}

	// Expand environment variables in the config
	if err := expandEnvVars(&config); err != nil {
		return nil, fmt.Errorf("failed to expand environment variables: %w", err)
	}

	// Apply defaults
	applyDefaults(&config)

	// Validate the configuration
	if err := validate(&config); err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}

	return &config, nil
}

func LoadFromEnv() (*Config, error) {
	config := &Config{
		Providers:    make(map[string]ProviderConfig),
		Embeddings:   make(map[string]EmbeddingConfig),
		VectorStores: make(map[string]VectorStoreConfig),
	}

	// Load OpenAI provider if API key is present
	if apiKey := os.Getenv("OPENAI_API_KEY"); apiKey != "" {
		config.Providers["openai"] = ProviderConfig{
			APIKey: apiKey,
			Model:  getEnvOrDefault("OPENAI_MODEL", "gpt-3.5-turbo"),
		}

		config.Embeddings["openai"] = EmbeddingConfig{
			APIKey: apiKey,
			Model:  getEnvOrDefault("OPENAI_EMBEDDING_MODEL", "text-embedding-ada-002"),
		}
	}

	// Load Anthropic provider if API key is present
	if apiKey := os.Getenv("ANTHROPIC_API_KEY"); apiKey != "" {
		config.Providers["anthropic"] = ProviderConfig{
			APIKey: apiKey,
			Model:  getEnvOrDefault("ANTHROPIC_MODEL", "claude-3-sonnet-20240229"),
		}
	}

	// Load Weaviate if URL is present
	if url := os.Getenv("WEAVIATE_URL"); url != "" {
		config.VectorStores["weaviate"] = VectorStoreConfig{
			URL:    url,
			APIKey: os.Getenv("WEAVIATE_API_KEY"),
		}
	}

	// Load Pinecone if API key is present
	if apiKey := os.Getenv("PINECONE_API_KEY"); apiKey != "" {
		config.VectorStores["pinecone"] = VectorStoreConfig{
			URL:    os.Getenv("PINECONE_URL"),
			APIKey: apiKey,
			Index:  os.Getenv("PINECONE_INDEX"),
		}
	}

	applyDefaults(config)
	return config, nil
}

func expandEnvVars(config *Config) error {
	// Expand provider configs
	for name, provider := range config.Providers {
		provider.APIKey = os.ExpandEnv(provider.APIKey)
		provider.BaseURL = os.ExpandEnv(provider.BaseURL)
		config.Providers[name] = provider
	}

	// Expand embedding configs
	for name, embedding := range config.Embeddings {
		embedding.APIKey = os.ExpandEnv(embedding.APIKey)
		embedding.BaseURL = os.ExpandEnv(embedding.BaseURL)
		config.Embeddings[name] = embedding
	}

	// Expand vector store configs
	for name, store := range config.VectorStores {
		store.URL = os.ExpandEnv(store.URL)
		store.APIKey = os.ExpandEnv(store.APIKey)
		config.VectorStores[name] = store
	}

	return nil
}

func applyDefaults(config *Config) {
	// Default metrics config
	if config.Metrics.RetentionPeriod == 0 {
		config.Metrics.RetentionPeriod = 24 * time.Hour
	}
	if config.Metrics.FlushInterval == 0 {
		config.Metrics.FlushInterval = 30 * time.Second
	}
	if config.Metrics.BufferSize == 0 {
		config.Metrics.BufferSize = 1000
	}
	if config.Metrics.PrometheusPort == 0 {
		config.Metrics.PrometheusPort = 9090
	}

	// Default tracing config
	if config.Tracing.ServiceName == "" {
		config.Tracing.ServiceName = "go-ai-framework"
	}
	if config.Tracing.SampleRate == 0 {
		config.Tracing.SampleRate = 0.1
	}

	// Default chains config
	if config.Chains.DefaultTimeout == 0 {
		config.Chains.DefaultTimeout = 30 * time.Second
	}
	if config.Chains.MaxConcurrency == 0 {
		config.Chains.MaxConcurrency = 10
	}
	if config.Chains.RetryAttempts == 0 {
		config.Chains.RetryAttempts = 3
	}
	if config.Chains.RetryDelay == 0 {
		config.Chains.RetryDelay = time.Second
	}

	// Default memory config
	if config.Memory.Type == "" {
		config.Memory.Type = "in-memory"
	}
	if config.Memory.MaxSize == 0 {
		config.Memory.MaxSize = 1000
	}
	if config.Memory.TTL == 0 {
		config.Memory.TTL = time.Hour
	}
	if config.Memory.SimilarityThreshold == 0 {
		config.Memory.SimilarityThreshold = 0.8
	}

	// Apply provider defaults
	for name, provider := range config.Providers {
		if provider.Timeout == 0 {
			provider.Timeout = 30 * time.Second
		}
		if provider.Retries == 0 {
			provider.Retries = 3
		}
		config.Providers[name] = provider
	}

	// Apply embedding defaults
	for name, embedding := range config.Embeddings {
		if embedding.Timeout == 0 {
			embedding.Timeout = 30 * time.Second
		}
		if embedding.Retries == 0 {
			embedding.Retries = 3
		}
		config.Embeddings[name] = embedding
	}

	// Apply vector store defaults
	for name, store := range config.VectorStores {
		if store.Timeout == 0 {
			store.Timeout = 30 * time.Second
		}
		if store.Retries == 0 {
			store.Retries = 3
		}
		config.VectorStores[name] = store
	}
}

func validate(config *Config) error {
	// Validate that at least one provider is configured
	if len(config.Providers) == 0 && len(config.Embeddings) == 0 && len(config.VectorStores) == 0 {
		return fmt.Errorf("at least one provider, embedding, or vector store must be configured")
	}

	// Validate provider configurations
	for name, provider := range config.Providers {
		if provider.APIKey == "" {
			return fmt.Errorf("provider %s: api_key is required", name)
		}
		if provider.Model == "" {
			return fmt.Errorf("provider %s: model is required", name)
		}
	}

	// Validate embedding configurations
	for name, embedding := range config.Embeddings {
		if embedding.APIKey == "" {
			return fmt.Errorf("embedding %s: api_key is required", name)
		}
		if embedding.Model == "" {
			return fmt.Errorf("embedding %s: model is required", name)
		}
	}

	// Validate vector store configurations
	for name, store := range config.VectorStores {
		if store.URL == "" {
			return fmt.Errorf("vector store %s: url is required", name)
		}
	}

	return nil
}

func getEnvOrDefault(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

package config

import (
	"testing"
)

func TestNewConfig(t *testing.T) {
	config := &Config{
		Providers:    make(map[string]ProviderConfig),
		Embeddings:   make(map[string]EmbeddingConfig),
		VectorStores: make(map[string]VectorStoreConfig),
	}

	// Check that maps are initialized
	if config.Providers == nil {
		t.Error("Expected providers map to be initialized")
	}
	if config.Embeddings == nil {
		t.Error("Expected embeddings map to be initialized")
	}
	if config.VectorStores == nil {
		t.Error("Expected vector stores map to be initialized")
	}
}

func TestProviderConfig(t *testing.T) {
	config := ProviderConfig{
		APIKey:      "test-key",
		Model:       "test-model",
		Temperature: &[]float64{0.7}[0],
		MaxTokens:   &[]int{1000}[0],
	}

	if config.APIKey != "test-key" {
		t.Errorf("Expected API key 'test-key', got %s", config.APIKey)
	}
	if config.Model != "test-model" {
		t.Errorf("Expected model 'test-model', got %s", config.Model)
	}
	if config.Temperature == nil || *config.Temperature != 0.7 {
		t.Errorf("Expected temperature 0.7, got %v", config.Temperature)
	}
	if config.MaxTokens == nil || *config.MaxTokens != 1000 {
		t.Errorf("Expected max tokens 1000, got %v", config.MaxTokens)
	}
}

func TestEmbeddingConfig(t *testing.T) {
	config := EmbeddingConfig{
		APIKey:     "embed-key",
		Model:      "embed-model",
		Dimensions: 1536,
	}

	if config.APIKey != "embed-key" {
		t.Errorf("Expected API key 'embed-key', got %s", config.APIKey)
	}
	if config.Model != "embed-model" {
		t.Errorf("Expected model 'embed-model', got %s", config.Model)
	}
	if config.Dimensions != 1536 {
		t.Errorf("Expected dimensions 1536, got %d", config.Dimensions)
	}
}

func TestVectorStoreConfig(t *testing.T) {
	config := VectorStoreConfig{
		URL:    "http://localhost:8080",
		APIKey: "vector-key",
	}

	if config.URL != "http://localhost:8080" {
		t.Errorf("Expected URL 'http://localhost:8080', got %s", config.URL)
	}
	if config.APIKey != "vector-key" {
		t.Errorf("Expected API key 'vector-key', got %s", config.APIKey)
	}
}

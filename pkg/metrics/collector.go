package metrics

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"sync"
	"time"
)

type InMemoryCollector struct {
	mu               sync.RWMutex
	llmMetrics       []LLMMetrics
	embeddingMetrics []EmbeddingMetrics
	vectorMetrics    []VectorStoreMetrics
	chainMetrics     []ChainMetrics
	config           MetricsConfig
	startTime        time.Time
}

func NewInMemoryCollector(config MetricsConfig) *InMemoryCollector {
	return &InMemoryCollector{
		llmMetrics:       make([]LLMMetrics, 0),
		embeddingMetrics: make([]EmbeddingMetrics, 0),
		vectorMetrics:    make([]VectorStoreMetrics, 0),
		chainMetrics:     make([]ChainMetrics, 0),
		config:           config,
		startTime:        time.Now(),
	}
}

func (c *InMemoryCollector) RecordLLMCall(ctx context.Context, metrics LLMMetrics) {
	if !c.config.Enabled {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	metrics.Timestamp = time.Now()
	c.llmMetrics = append(c.llmMetrics, metrics)

	// Clean up old metrics if buffer is full
	if len(c.llmMetrics) > c.config.BufferSize {
		c.llmMetrics = c.llmMetrics[len(c.llmMetrics)-c.config.BufferSize:]
	}
}

func (c *InMemoryCollector) RecordEmbedding(ctx context.Context, metrics EmbeddingMetrics) {
	if !c.config.Enabled {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	metrics.Timestamp = time.Now()
	c.embeddingMetrics = append(c.embeddingMetrics, metrics)

	// Clean up old metrics if buffer is full
	if len(c.embeddingMetrics) > c.config.BufferSize {
		c.embeddingMetrics = c.embeddingMetrics[len(c.embeddingMetrics)-c.config.BufferSize:]
	}
}

func (c *InMemoryCollector) RecordVectorStore(ctx context.Context, metrics VectorStoreMetrics) {
	if !c.config.Enabled {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	metrics.Timestamp = time.Now()
	c.vectorMetrics = append(c.vectorMetrics, metrics)

	// Clean up old metrics if buffer is full
	if len(c.vectorMetrics) > c.config.BufferSize {
		c.vectorMetrics = c.vectorMetrics[len(c.vectorMetrics)-c.config.BufferSize:]
	}
}

func (c *InMemoryCollector) RecordChain(ctx context.Context, metrics ChainMetrics) {
	if !c.config.Enabled {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	metrics.Timestamp = time.Now()
	c.chainMetrics = append(c.chainMetrics, metrics)

	// Clean up old metrics if buffer is full
	if len(c.chainMetrics) > c.config.BufferSize {
		c.chainMetrics = c.chainMetrics[len(c.chainMetrics)-c.config.BufferSize:]
	}
}

func (c *InMemoryCollector) ExportMetrics() map[string]any {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return map[string]any{
		"llm_metrics":       c.llmMetrics,
		"embedding_metrics": c.embeddingMetrics,
		"vector_metrics":    c.vectorMetrics,
		"chain_metrics":     c.chainMetrics,
		"collection_time":   time.Now(),
		"uptime":            time.Since(c.startTime),
	}
}

func (c *InMemoryCollector) ExportPrometheus() ([]byte, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	var output []string

	// LLM metrics
	llmCalls := make(map[string]int)
	llmDurations := make(map[string][]time.Duration)
	llmTokens := make(map[string]int)
	llmErrors := make(map[string]int)

	for _, m := range c.llmMetrics {
		key := fmt.Sprintf("%s_%s", m.Provider, m.Model)
		llmCalls[key]++
		llmDurations[key] = append(llmDurations[key], m.Duration)
		llmTokens[key] += m.TotalTokens
		if !m.Success {
			llmErrors[key]++
		}
	}

	// Export LLM metrics
	output = append(output, "# HELP llm_calls_total Total number of LLM calls")
	output = append(output, "# TYPE llm_calls_total counter")
	for key, count := range llmCalls {
		output = append(output, fmt.Sprintf("llm_calls_total{provider_model=\"%s\"} %d", key, count))
	}

	output = append(output, "# HELP llm_tokens_total Total number of tokens used")
	output = append(output, "# TYPE llm_tokens_total counter")
	for key, tokens := range llmTokens {
		output = append(output, fmt.Sprintf("llm_tokens_total{provider_model=\"%s\"} %d", key, tokens))
	}

	output = append(output, "# HELP llm_errors_total Total number of LLM errors")
	output = append(output, "# TYPE llm_errors_total counter")
	for key, errors := range llmErrors {
		output = append(output, fmt.Sprintf("llm_errors_total{provider_model=\"%s\"} %d", key, errors))
	}

	// Vector store metrics
	vectorOps := make(map[string]int)
	vectorErrors := make(map[string]int)

	for _, m := range c.vectorMetrics {
		key := fmt.Sprintf("%s_%s", m.Provider, m.Operation)
		vectorOps[key]++
		if !m.Success {
			vectorErrors[key]++
		}
	}

	output = append(output, "# HELP vector_operations_total Total number of vector store operations")
	output = append(output, "# TYPE vector_operations_total counter")
	for key, count := range vectorOps {
		output = append(output, fmt.Sprintf("vector_operations_total{provider_operation=\"%s\"} %d", key, count))
	}

	output = append(output, "# HELP vector_errors_total Total number of vector store errors")
	output = append(output, "# TYPE vector_errors_total counter")
	for key, errors := range vectorErrors {
		output = append(output, fmt.Sprintf("vector_errors_total{provider_operation=\"%s\"} %d", key, errors))
	}

	result := ""
	for _, line := range output {
		result += line + "\n"
	}

	return []byte(result), nil
}

func (c *InMemoryCollector) ExportJSON() ([]byte, error) {
	metrics := c.ExportMetrics()
	return json.MarshalIndent(metrics, "", "  ")
}

func (c *InMemoryCollector) GetAggregatedMetrics(ctx context.Context, window time.Duration) (AggregatedMetrics, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	since := time.Now().Add(-window)

	var (
		llmCalls       int
		embeddingCalls int
		vectorQueries  int
		chainRuns      int
		totalTokens    int
		totalDuration  time.Duration
		totalOps       int
		errorCount     int
	)

	// Count LLM metrics
	for _, m := range c.llmMetrics {
		if m.Timestamp.After(since) {
			llmCalls++
			totalTokens += m.TotalTokens
			totalDuration += m.Duration
			totalOps++
			if !m.Success {
				errorCount++
			}
		}
	}

	// Count embedding metrics
	for _, m := range c.embeddingMetrics {
		if m.Timestamp.After(since) {
			embeddingCalls++
			totalDuration += m.Duration
			totalOps++
			if !m.Success {
				errorCount++
			}
		}
	}

	// Count vector metrics
	for _, m := range c.vectorMetrics {
		if m.Timestamp.After(since) {
			vectorQueries++
			totalDuration += m.Duration
			totalOps++
			if !m.Success {
				errorCount++
			}
		}
	}

	// Count chain metrics
	for _, m := range c.chainMetrics {
		if m.Timestamp.After(since) {
			chainRuns++
			totalDuration += m.Duration
			totalOps++
			if !m.Success {
				errorCount++
			}
		}
	}

	var avgLatency time.Duration
	var errorRate float64

	if totalOps > 0 {
		avgLatency = totalDuration / time.Duration(totalOps)
		errorRate = float64(errorCount) / float64(totalOps)
	}

	return AggregatedMetrics{
		TimeWindow:     window,
		LLMCalls:       llmCalls,
		EmbeddingCalls: embeddingCalls,
		VectorQueries:  vectorQueries,
		ChainRuns:      chainRuns,
		TotalTokens:    totalTokens,
		AvgLatency:     avgLatency,
		ErrorRate:      errorRate,
		Timestamp:      time.Now(),
	}, nil
}

func (c *InMemoryCollector) GetLLMMetrics(ctx context.Context, provider string, since time.Time) ([]LLMMetrics, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	var result []LLMMetrics
	for _, m := range c.llmMetrics {
		if (provider == "" || m.Provider == provider) && m.Timestamp.After(since) {
			result = append(result, m)
		}
	}

	// Sort by timestamp
	sort.Slice(result, func(i, j int) bool {
		return result[i].Timestamp.Before(result[j].Timestamp)
	})

	return result, nil
}

func (c *InMemoryCollector) GetEmbeddingMetrics(ctx context.Context, provider string, since time.Time) ([]EmbeddingMetrics, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	var result []EmbeddingMetrics
	for _, m := range c.embeddingMetrics {
		if (provider == "" || m.Provider == provider) && m.Timestamp.After(since) {
			result = append(result, m)
		}
	}

	// Sort by timestamp
	sort.Slice(result, func(i, j int) bool {
		return result[i].Timestamp.Before(result[j].Timestamp)
	})

	return result, nil
}

func (c *InMemoryCollector) GetVectorStoreMetrics(ctx context.Context, provider string, since time.Time) ([]VectorStoreMetrics, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	var result []VectorStoreMetrics
	for _, m := range c.vectorMetrics {
		if (provider == "" || m.Provider == provider) && m.Timestamp.After(since) {
			result = append(result, m)
		}
	}

	// Sort by timestamp
	sort.Slice(result, func(i, j int) bool {
		return result[i].Timestamp.Before(result[j].Timestamp)
	})

	return result, nil
}

func (c *InMemoryCollector) Reset() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.llmMetrics = c.llmMetrics[:0]
	c.embeddingMetrics = c.embeddingMetrics[:0]
	c.vectorMetrics = c.vectorMetrics[:0]
	c.chainMetrics = c.chainMetrics[:0]
	c.startTime = time.Now()

	return nil
}

func (c *InMemoryCollector) Close() error {
	// Nothing to clean up for in-memory collector
	return nil
}

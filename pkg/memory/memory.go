package memory

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/klejdi94/kk-go-chain/pkg/embeddings"
	"github.com/klejdi94/kk-go-chain/pkg/vectorstores"
)

type MemoryEntry struct {
	ID        string                 `json:"id"`
	Content   string                 `json:"content"`
	Timestamp time.Time              `json:"timestamp"`
	Metadata  map[string]interface{} `json:"metadata,omitempty"`
	Vector    []float32              `json:"vector,omitempty"`
	Score     float64                `json:"score,omitempty"`
}

type Memory interface {
	// Store stores a memory entry
	Store(ctx context.Context, content string, metadata map[string]interface{}) error

	// Retrieve retrieves relevant memories based on query
	Retrieve(ctx context.Context, query string, limit int) ([]MemoryEntry, error)

	// RetrieveByVector retrieves relevant memories based on vector similarity
	RetrieveByVector(ctx context.Context, vector []float32, limit int) ([]MemoryEntry, error)

	// GetAll returns all memory entries
	GetAll(ctx context.Context) ([]MemoryEntry, error)

	// Delete removes a memory entry by ID
	Delete(ctx context.Context, id string) error

	// Clear removes all memory entries
	Clear(ctx context.Context) error

	// GetType returns the memory type
	GetType() string

	// Close cleans up resources
	Close() error
}

type InMemoryConfig struct {
	MaxSize             int           `json:"max_size"`
	TTL                 time.Duration `json:"ttl"`
	SimilarityThreshold float64       `json:"similarity_threshold"`
}

type InMemoryStorage struct {
	mu        sync.RWMutex
	entries   map[string]MemoryEntry
	embedder  embeddings.Embedder
	config    InMemoryConfig
	idCounter int
}

func NewInMemoryStorage(embedder embeddings.Embedder, config InMemoryConfig) *InMemoryStorage {
	if config.MaxSize == 0 {
		config.MaxSize = 1000
	}
	if config.TTL == 0 {
		config.TTL = 24 * time.Hour
	}
	if config.SimilarityThreshold == 0 {
		config.SimilarityThreshold = 0.8
	}

	return &InMemoryStorage{
		entries:  make(map[string]MemoryEntry),
		embedder: embedder,
		config:   config,
	}
}

func (m *InMemoryStorage) Store(ctx context.Context, content string, metadata map[string]interface{}) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Generate embedding if embedder is available
	var vector []float32
	if m.embedder != nil {
		embedding, err := m.embedder.EmbedSingle(ctx, content)
		if err != nil {
			return fmt.Errorf("failed to generate embedding: %w", err)
		}
		vector = embedding
	}

	// Generate ID
	m.idCounter++
	id := fmt.Sprintf("mem_%d_%d", time.Now().Unix(), m.idCounter)

	entry := MemoryEntry{
		ID:        id,
		Content:   content,
		Timestamp: time.Now(),
		Metadata:  metadata,
		Vector:    vector,
	}

	m.entries[id] = entry

	// Clean up old entries if we exceed max size
	if len(m.entries) > m.config.MaxSize {
		m.cleanup()
	}

	return nil
}

func (m *InMemoryStorage) Retrieve(ctx context.Context, query string, limit int) ([]MemoryEntry, error) {
	if m.embedder == nil {
		return nil, fmt.Errorf("embedder required for text-based retrieval")
	}

	// Generate embedding for query
	queryVector, err := m.embedder.EmbedSingle(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to generate query embedding: %w", err)
	}

	return m.RetrieveByVector(ctx, queryVector, limit)
}

func (m *InMemoryStorage) RetrieveByVector(ctx context.Context, vector []float32, limit int) ([]MemoryEntry, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if len(vector) == 0 {
		return nil, fmt.Errorf("query vector is empty")
	}

	var candidates []MemoryEntry

	// Calculate similarity scores
	for _, entry := range m.entries {
		if len(entry.Vector) == 0 {
			continue
		}

		// Check if entry is still valid (TTL)
		if time.Since(entry.Timestamp) > m.config.TTL {
			continue
		}

		similarity := cosineSimilarity(vector, entry.Vector)
		if similarity >= m.config.SimilarityThreshold {
			entryCopy := entry
			entryCopy.Score = similarity
			candidates = append(candidates, entryCopy)
		}
	}

	// Sort by similarity score (descending)
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].Score > candidates[j].Score
	})

	// Limit results
	if limit > 0 && len(candidates) > limit {
		candidates = candidates[:limit]
	}

	return candidates, nil
}

func (m *InMemoryStorage) GetAll(ctx context.Context) ([]MemoryEntry, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	entries := make([]MemoryEntry, 0, len(m.entries))
	for _, entry := range m.entries {
		// Check if entry is still valid (TTL)
		if time.Since(entry.Timestamp) <= m.config.TTL {
			entries = append(entries, entry)
		}
	}

	// Sort by timestamp (newest first)
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Timestamp.After(entries[j].Timestamp)
	})

	return entries, nil
}

func (m *InMemoryStorage) Delete(ctx context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	delete(m.entries, id)
	return nil
}

func (m *InMemoryStorage) Clear(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.entries = make(map[string]MemoryEntry)
	m.idCounter = 0
	return nil
}

func (m *InMemoryStorage) GetType() string {
	return "in-memory"
}

func (m *InMemoryStorage) Close() error {
	return nil
}

func (m *InMemoryStorage) cleanup() {
	// Convert to slice for sorting
	entries := make([]MemoryEntry, 0, len(m.entries))
	for _, entry := range m.entries {
		entries = append(entries, entry)
	}

	// Sort by timestamp (oldest first)
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Timestamp.Before(entries[j].Timestamp)
	})

	// Remove oldest entries
	removeCount := len(entries) - m.config.MaxSize + 1
	for i := 0; i < removeCount && i < len(entries); i++ {
		delete(m.entries, entries[i].ID)
	}
}

type VectorMemoryConfig struct {
	VectorStore         vectorstores.VectorStore `json:"-"`
	Embedder            embeddings.Embedder      `json:"-"`
	Namespace           string                   `json:"namespace"`
	SimilarityThreshold float64                  `json:"similarity_threshold"`
}

type VectorMemory struct {
	vectorStore vectorstores.VectorStore
	embedder    embeddings.Embedder
	config      VectorMemoryConfig
	idCounter   int
	mu          sync.Mutex
}

func NewVectorMemory(config VectorMemoryConfig) *VectorMemory {
	if config.SimilarityThreshold == 0 {
		config.SimilarityThreshold = 0.8
	}
	if config.Namespace == "" {
		config.Namespace = "memory"
	}

	return &VectorMemory{
		vectorStore: config.VectorStore,
		embedder:    config.Embedder,
		config:      config,
	}
}

func (m *VectorMemory) Store(ctx context.Context, content string, metadata map[string]interface{}) error {
	if m.embedder == nil {
		return fmt.Errorf("embedder required for vector memory")
	}

	// Generate embedding
	vector, err := m.embedder.EmbedSingle(ctx, content)
	if err != nil {
		return fmt.Errorf("failed to generate embedding: %w", err)
	}

	// Generate ID
	m.mu.Lock()
	m.idCounter++
	id := fmt.Sprintf("vmem_%d_%d", time.Now().Unix(), m.idCounter)
	m.mu.Unlock()

	// Add timestamp to metadata
	if metadata == nil {
		metadata = make(map[string]interface{})
	}
	metadata["timestamp"] = time.Now().Unix()

	// Create document
	doc := vectorstores.Document{
		ID:       id,
		Content:  content,
		Vector:   vector,
		Metadata: metadata,
	}

	// Store in vector store
	err = m.vectorStore.Upsert(ctx, []vectorstores.Document{doc},
		vectorstores.WithUpsertNamespace(m.config.Namespace))
	if err != nil {
		return fmt.Errorf("failed to store in vector store: %w", err)
	}

	return nil
}

func (m *VectorMemory) Retrieve(ctx context.Context, query string, limit int) ([]MemoryEntry, error) {
	if m.embedder == nil {
		return nil, fmt.Errorf("embedder required for text-based retrieval")
	}

	// Generate embedding for query
	queryVector, err := m.embedder.EmbedSingle(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to generate query embedding: %w", err)
	}

	return m.RetrieveByVector(ctx, queryVector, limit)
}

func (m *VectorMemory) RetrieveByVector(ctx context.Context, vector []float32, limit int) ([]MemoryEntry, error) {
	// Query vector store
	result, err := m.vectorStore.Query(ctx, vector,
		vectorstores.WithTopK(limit),
		vectorstores.WithQueryNamespace(m.config.Namespace),
		vectorstores.WithMinScore(m.config.SimilarityThreshold))
	if err != nil {
		return nil, fmt.Errorf("failed to query vector store: %w", err)
	}

	// Convert to memory entries
	entries := make([]MemoryEntry, len(result.Results))
	for i, res := range result.Results {
		timestamp := time.Now()
		if ts, exists := res.Metadata["timestamp"]; exists {
			if tsInt, ok := ts.(float64); ok {
				timestamp = time.Unix(int64(tsInt), 0)
			}
		}

		entries[i] = MemoryEntry{
			ID:        res.ID,
			Content:   res.Content,
			Timestamp: timestamp,
			Metadata:  res.Metadata,
			Vector:    res.Vector,
			Score:     res.Score,
		}
	}

	return entries, nil
}

func (m *VectorMemory) GetAll(ctx context.Context) ([]MemoryEntry, error) {
	// This would require querying all documents in the namespace
	// For now, return an error as this is not efficiently supported by most vector stores
	return nil, fmt.Errorf("GetAll not efficiently supported by vector memory")
}

func (m *VectorMemory) Delete(ctx context.Context, id string) error {
	return m.vectorStore.Delete(ctx, []string{id},
		vectorstores.WithUpsertNamespace(m.config.Namespace))
}

func (m *VectorMemory) Clear(ctx context.Context) error {
	// This would require deleting all documents in the namespace
	// For now, return an error as this is not efficiently supported by most vector stores
	return fmt.Errorf("Clear not efficiently supported by vector memory")
}

func (m *VectorMemory) GetType() string {
	return "vector"
}

func (m *VectorMemory) Close() error {
	return nil
}

func cosineSimilarity(a, b []float32) float64 {
	if len(a) != len(b) {
		return 0.0
	}

	var dotProduct, normA, normB float64

	for i := 0; i < len(a); i++ {
		dotProduct += float64(a[i]) * float64(b[i])
		normA += float64(a[i]) * float64(a[i])
		normB += float64(b[i]) * float64(b[i])
	}

	if normA == 0.0 || normB == 0.0 {
		return 0.0
	}

	return dotProduct / (sqrt(normA) * sqrt(normB))
}

func sqrt(x float64) float64 {
	if x == 0 {
		return 0
	}

	// Newton's method for square root
	z := x
	for i := 0; i < 10; i++ {
		z = (z + x/z) / 2
	}
	return z
}

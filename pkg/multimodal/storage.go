package multimodal

import (
	"context"
	"fmt"
	"math/rand"
	"sync"
	"time"
)

type InMemoryStorage struct {
	mu       sync.RWMutex
	contents map[string]*MediaContent
	maxSize  int64
	usedSize int64
}

func NewInMemoryStorage(maxSize int64) *InMemoryStorage {
	if maxSize <= 0 {
		maxSize = 1024 * 1024 * 1024 // 1GB default
	}

	return &InMemoryStorage{
		contents: make(map[string]*MediaContent),
		maxSize:  maxSize,
	}
}

func (s *InMemoryStorage) Store(ctx context.Context, content *MediaContent) (string, error) {
	if content == nil {
		return "", fmt.Errorf("content is nil")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	// Check if we have enough space
	if s.usedSize+content.Size > s.maxSize {
		return "", fmt.Errorf("insufficient storage space: need %d bytes, have %d bytes available",
			content.Size, s.maxSize-s.usedSize)
	}

	// Generate reference ID if not provided
	reference := content.ID
	if reference == "" {
		reference = generateStorageID()
	}

	// Check if reference already exists
	if _, exists := s.contents[reference]; exists {
		return "", fmt.Errorf("content with reference %s already exists", reference)
	}

	// Create a copy of the content to avoid external modifications
	contentCopy := &MediaContent{
		ID:          reference,
		Type:        content.Type,
		Format:      content.Format,
		Size:        content.Size,
		MimeType:    content.MimeType,
		Filename:    content.Filename,
		Description: content.Description,
		CreatedAt:   time.Now(),
		Metadata:    make(map[string]interface{}),
	}

	// Copy data
	if len(content.Data) > 0 {
		contentCopy.Data = make([]byte, len(content.Data))
		copy(contentCopy.Data, content.Data)
	}

	// Copy URL
	if content.URL != "" {
		contentCopy.URL = content.URL
	}

	// Copy metadata
	if content.Metadata != nil {
		for k, v := range content.Metadata {
			contentCopy.Metadata[k] = v
		}
	}

	// Store content
	s.contents[reference] = contentCopy
	s.usedSize += content.Size

	return reference, nil
}

func (s *InMemoryStorage) Retrieve(ctx context.Context, reference string) (*MediaContent, error) {
	if reference == "" {
		return nil, fmt.Errorf("reference is empty")
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	content, exists := s.contents[reference]
	if !exists {
		return nil, fmt.Errorf("content with reference %s not found", reference)
	}

	// Return a copy to avoid external modifications
	contentCopy := &MediaContent{
		ID:          content.ID,
		Type:        content.Type,
		Format:      content.Format,
		Size:        content.Size,
		MimeType:    content.MimeType,
		Filename:    content.Filename,
		Description: content.Description,
		CreatedAt:   content.CreatedAt,
		Metadata:    make(map[string]interface{}),
	}

	// Copy data
	if len(content.Data) > 0 {
		contentCopy.Data = make([]byte, len(content.Data))
		copy(contentCopy.Data, content.Data)
	}

	// Copy URL
	contentCopy.URL = content.URL

	// Copy metadata
	if content.Metadata != nil {
		for k, v := range content.Metadata {
			contentCopy.Metadata[k] = v
		}
	}

	return contentCopy, nil
}

func (s *InMemoryStorage) Delete(ctx context.Context, reference string) error {
	if reference == "" {
		return fmt.Errorf("reference is empty")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	content, exists := s.contents[reference]
	if !exists {
		return fmt.Errorf("content with reference %s not found", reference)
	}

	// Remove from storage
	delete(s.contents, reference)
	s.usedSize -= content.Size

	return nil
}

func (s *InMemoryStorage) List(ctx context.Context, mediaType MediaType, offset, limit int) ([]*MediaContent, error) {
	if offset < 0 {
		return nil, fmt.Errorf("offset must be non-negative")
	}
	if limit <= 0 {
		limit = 100 // Default limit
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	// Filter by media type if specified
	var filtered []*MediaContent
	for _, content := range s.contents {
		if mediaType == "" || content.Type == mediaType {
			// Create a copy for the list
			contentCopy := &MediaContent{
				ID:          content.ID,
				Type:        content.Type,
				Format:      content.Format,
				Size:        content.Size,
				MimeType:    content.MimeType,
				Filename:    content.Filename,
				Description: content.Description,
				CreatedAt:   content.CreatedAt,
			}
			// Don't include data in list for performance
			filtered = append(filtered, contentCopy)
		}
	}

	// Apply pagination
	if offset >= len(filtered) {
		return []*MediaContent{}, nil
	}

	end := offset + limit
	if end > len(filtered) {
		end = len(filtered)
	}

	return filtered[offset:end], nil
}

func (s *InMemoryStorage) GetStorageInfo() StorageInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return StorageInfo{
		Type:           "in-memory",
		TotalSpace:     s.maxSize,
		UsedSpace:      s.usedSize,
		AvailableSpace: s.maxSize - s.usedSize,
		MaxFileSize:    s.maxSize / 10, // Limit single file to 10% of total space
	}
}

func (s *InMemoryStorage) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.contents = make(map[string]*MediaContent)
	s.usedSize = 0
}

func (s *InMemoryStorage) GetContentCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return len(s.contents)
}

func (s *InMemoryStorage) GetContentsByType(mediaType MediaType) []*MediaContent {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var result []*MediaContent
	for _, content := range s.contents {
		if content.Type == mediaType {
			// Create a copy without data for performance
			contentCopy := &MediaContent{
				ID:          content.ID,
				Type:        content.Type,
				Format:      content.Format,
				Size:        content.Size,
				MimeType:    content.MimeType,
				Filename:    content.Filename,
				Description: content.Description,
				CreatedAt:   content.CreatedAt,
			}
			result = append(result, contentCopy)
		}
	}

	return result
}

func generateStorageID() string {
	return fmt.Sprintf("content_%d_%d", time.Now().UnixNano(), rand.Int63())
}

type FileSystemStorage struct {
	basePath string
	maxSize  int64
	mu       sync.RWMutex
	index    map[string]*MediaContent // In-memory index for metadata
}

func NewFileSystemStorage(basePath string, maxSize int64) *FileSystemStorage {
	if maxSize <= 0 {
		maxSize = 10 * 1024 * 1024 * 1024 // 10GB default
	}

	return &FileSystemStorage{
		basePath: basePath,
		maxSize:  maxSize,
		index:    make(map[string]*MediaContent),
	}
}

func (s *FileSystemStorage) Store(ctx context.Context, content *MediaContent) (string, error) {
	// This is a placeholder implementation
	// In a real implementation, you would:
	// 1. Create the base directory if it doesn't exist
	// 2. Generate a unique filename
	// 3. Write the content data to the file
	// 4. Store metadata in the index
	// 5. Optionally persist the index to disk

	return "", fmt.Errorf("file system storage not implemented")
}

func (s *FileSystemStorage) Retrieve(ctx context.Context, reference string) (*MediaContent, error) {
	// This is a placeholder implementation
	// In a real implementation, you would:
	// 1. Look up the file path from the index
	// 2. Read the file content
	// 3. Return the MediaContent with data

	return nil, fmt.Errorf("file system storage not implemented")
}

func (s *FileSystemStorage) Delete(ctx context.Context, reference string) error {
	// This is a placeholder implementation
	// In a real implementation, you would:
	// 1. Look up the file path from the index
	// 2. Delete the file
	// 3. Remove from index
	// 4. Update persisted index

	return fmt.Errorf("file system storage not implemented")
}

func (s *FileSystemStorage) List(ctx context.Context, mediaType MediaType, offset, limit int) ([]*MediaContent, error) {
	// This is a placeholder implementation
	// In a real implementation, you would:
	// 1. Filter the index by media type
	// 2. Apply pagination
	// 3. Return metadata (without file data)

	return nil, fmt.Errorf("file system storage not implemented")
}

func (s *FileSystemStorage) GetStorageInfo() StorageInfo {
	// This is a placeholder implementation
	// In a real implementation, you would:
	// 1. Get file system statistics
	// 2. Calculate used space from stored files
	// 3. Return accurate storage information

	return StorageInfo{
		Type:           "filesystem",
		TotalSpace:     s.maxSize,
		UsedSpace:      0,
		AvailableSpace: s.maxSize,
		MaxFileSize:    s.maxSize / 10,
	}
}

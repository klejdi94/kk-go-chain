package multimodal

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestInMemoryStorage(t *testing.T) {
	storage := NewInMemoryStorage(1024 * 1024) // 1MB

	if storage == nil {
		t.Fatal("Expected storage to be non-nil")
	}
	if storage.maxSize != 1024*1024 {
		t.Errorf("Expected max size %d, got %d", 1024*1024, storage.maxSize)
	}
}

func TestInMemoryStorage_Store(t *testing.T) {
	storage := NewInMemoryStorage(1024)
	ctx := context.Background()

	t.Run("successful store", func(t *testing.T) {
		content := &MediaContent{
			ID:       "test-1",
			Type:     MediaTypeImage,
			Format:   FormatJPEG,
			Data:     []byte("fake image data"),
			Size:     15,
			MimeType: "image/jpeg",
			Filename: "test.jpg",
		}

		reference, err := storage.Store(ctx, content)
		if err != nil {
			t.Errorf("Expected no error, got %v", err)
		}
		if reference != "test-1" {
			t.Errorf("Expected reference 'test-1', got %s", reference)
		}

		// Check storage info
		info := storage.GetStorageInfo()
		if info.UsedSpace != 15 {
			t.Errorf("Expected used space 15, got %d", info.UsedSpace)
		}
	})

	t.Run("store nil content", func(t *testing.T) {
		_, err := storage.Store(ctx, nil)
		if err == nil {
			t.Error("Expected error for nil content")
		}
	})

	t.Run("store content without ID", func(t *testing.T) {
		content := &MediaContent{
			Type:   MediaTypeText,
			Format: FormatTXT,
			Data:   []byte("hello"),
			Size:   5,
		}

		reference, err := storage.Store(ctx, content)
		if err != nil {
			t.Errorf("Expected no error, got %v", err)
		}
		if reference == "" {
			t.Error("Expected non-empty reference")
		}
	})

	t.Run("store duplicate ID", func(t *testing.T) {
		content := &MediaContent{
			ID:   "test-1", // Same as first test
			Type: MediaTypeText,
			Data: []byte("duplicate"),
			Size: 9,
		}

		_, err := storage.Store(ctx, content)
		if err == nil {
			t.Error("Expected error for duplicate ID")
		}
	})

	t.Run("exceed storage capacity", func(t *testing.T) {
		// Storage has 1024 bytes, we've used 15, so 1009 available
		content := &MediaContent{
			ID:   "large-content",
			Type: MediaTypeText,
			Data: make([]byte, 1010), // Exceeds available space
			Size: 1010,
		}

		_, err := storage.Store(ctx, content)
		if err == nil {
			t.Error("Expected error for exceeding storage capacity")
		}
	})
}

func TestInMemoryStorage_Retrieve(t *testing.T) {
	storage := NewInMemoryStorage(1024)
	ctx := context.Background()

	// Store test content
	originalContent := &MediaContent{
		ID:          "retrieve-test",
		Type:        MediaTypeImage,
		Format:      FormatPNG,
		Data:        []byte("png image data"),
		Size:        14,
		MimeType:    "image/png",
		Filename:    "test.png",
		Description: "Test image",
		Metadata:    map[string]interface{}{"width": 100, "height": 100},
	}

	reference, err := storage.Store(ctx, originalContent)
	if err != nil {
		t.Fatalf("Failed to store content: %v", err)
	}

	t.Run("successful retrieve", func(t *testing.T) {
		retrieved, err := storage.Retrieve(ctx, reference)
		if err != nil {
			t.Errorf("Expected no error, got %v", err)
		}

		if retrieved.ID != originalContent.ID {
			t.Errorf("Expected ID %s, got %s", originalContent.ID, retrieved.ID)
		}
		if retrieved.Type != originalContent.Type {
			t.Errorf("Expected type %s, got %s", originalContent.Type, retrieved.Type)
		}
		if string(retrieved.Data) != string(originalContent.Data) {
			t.Errorf("Expected data %s, got %s", string(originalContent.Data), string(retrieved.Data))
		}
		if retrieved.Metadata["width"] != 100 {
			t.Errorf("Expected metadata width 100, got %v", retrieved.Metadata["width"])
		}
	})

	t.Run("retrieve with empty reference", func(t *testing.T) {
		_, err := storage.Retrieve(ctx, "")
		if err == nil {
			t.Error("Expected error for empty reference")
		}
	})

	t.Run("retrieve non-existent content", func(t *testing.T) {
		_, err := storage.Retrieve(ctx, "non-existent")
		if err == nil {
			t.Error("Expected error for non-existent content")
		}
	})
}

func TestInMemoryStorage_Delete(t *testing.T) {
	storage := NewInMemoryStorage(1024)
	ctx := context.Background()

	// Store test content
	content := &MediaContent{
		ID:   "delete-test",
		Type: MediaTypeText,
		Data: []byte("text to delete"),
		Size: 14,
	}

	reference, err := storage.Store(ctx, content)
	if err != nil {
		t.Fatalf("Failed to store content: %v", err)
	}

	t.Run("successful delete", func(t *testing.T) {
		// Verify content exists
		_, err := storage.Retrieve(ctx, reference)
		if err != nil {
			t.Errorf("Content should exist before deletion: %v", err)
		}

		// Delete content
		err = storage.Delete(ctx, reference)
		if err != nil {
			t.Errorf("Expected no error, got %v", err)
		}

		// Verify content no longer exists
		_, err = storage.Retrieve(ctx, reference)
		if err == nil {
			t.Error("Content should not exist after deletion")
		}

		// Check storage info
		info := storage.GetStorageInfo()
		if info.UsedSpace != 0 {
			t.Errorf("Expected used space 0 after deletion, got %d", info.UsedSpace)
		}
	})

	t.Run("delete with empty reference", func(t *testing.T) {
		err := storage.Delete(ctx, "")
		if err == nil {
			t.Error("Expected error for empty reference")
		}
	})

	t.Run("delete non-existent content", func(t *testing.T) {
		err := storage.Delete(ctx, "non-existent")
		if err == nil {
			t.Error("Expected error for non-existent content")
		}
	})
}

func TestInMemoryStorage_List(t *testing.T) {
	storage := NewInMemoryStorage(1024)
	ctx := context.Background()

	// Store multiple contents
	contents := []*MediaContent{
		{
			ID:   "image-1",
			Type: MediaTypeImage,
			Data: []byte("image1"),
			Size: 6,
		},
		{
			ID:   "image-2",
			Type: MediaTypeImage,
			Data: []byte("image2"),
			Size: 6,
		},
		{
			ID:   "text-1",
			Type: MediaTypeText,
			Data: []byte("text1"),
			Size: 5,
		},
	}

	for _, content := range contents {
		_, err := storage.Store(ctx, content)
		if err != nil {
			t.Fatalf("Failed to store content %s: %v", content.ID, err)
		}
	}

	t.Run("list all contents", func(t *testing.T) {
		listed, err := storage.List(ctx, "", 0, 10)
		if err != nil {
			t.Errorf("Expected no error, got %v", err)
		}

		if len(listed) != 3 {
			t.Errorf("Expected 3 contents, got %d", len(listed))
		}

		// Verify data is not included in list (for performance)
		for _, content := range listed {
			if len(content.Data) > 0 {
				t.Error("List should not include content data")
			}
		}
	})

	t.Run("list by media type", func(t *testing.T) {
		listed, err := storage.List(ctx, MediaTypeImage, 0, 10)
		if err != nil {
			t.Errorf("Expected no error, got %v", err)
		}

		if len(listed) != 2 {
			t.Errorf("Expected 2 image contents, got %d", len(listed))
		}

		for _, content := range listed {
			if content.Type != MediaTypeImage {
				t.Errorf("Expected image type, got %s", content.Type)
			}
		}
	})

	t.Run("list with pagination", func(t *testing.T) {
		// Get first page
		page1, err := storage.List(ctx, "", 0, 2)
		if err != nil {
			t.Errorf("Expected no error, got %v", err)
		}
		if len(page1) != 2 {
			t.Errorf("Expected 2 contents in first page, got %d", len(page1))
		}

		// Get second page
		page2, err := storage.List(ctx, "", 2, 2)
		if err != nil {
			t.Errorf("Expected no error, got %v", err)
		}
		if len(page2) != 1 {
			t.Errorf("Expected 1 content in second page, got %d", len(page2))
		}
	})

	t.Run("list with invalid offset", func(t *testing.T) {
		_, err := storage.List(ctx, "", -1, 10)
		if err == nil {
			t.Error("Expected error for negative offset")
		}
	})

	t.Run("list beyond available contents", func(t *testing.T) {
		listed, err := storage.List(ctx, "", 10, 10)
		if err != nil {
			t.Errorf("Expected no error, got %v", err)
		}
		if len(listed) != 0 {
			t.Errorf("Expected 0 contents, got %d", len(listed))
		}
	})
}

func TestInMemoryStorage_GetStorageInfo(t *testing.T) {
	storage := NewInMemoryStorage(2048)
	ctx := context.Background()

	// Initially empty
	info := storage.GetStorageInfo()
	if info.Type != "in-memory" {
		t.Errorf("Expected type 'in-memory', got %s", info.Type)
	}
	if info.TotalSpace != 2048 {
		t.Errorf("Expected total space 2048, got %d", info.TotalSpace)
	}
	if info.UsedSpace != 0 {
		t.Errorf("Expected used space 0, got %d", info.UsedSpace)
	}
	if info.AvailableSpace != 2048 {
		t.Errorf("Expected available space 2048, got %d", info.AvailableSpace)
	}

	// Store some content
	content := &MediaContent{
		ID:   "storage-info-test",
		Type: MediaTypeText,
		Data: []byte("test data"),
		Size: 9,
	}

	_, err := storage.Store(ctx, content)
	if err != nil {
		t.Fatalf("Failed to store content: %v", err)
	}

	// Check updated info
	info = storage.GetStorageInfo()
	if info.UsedSpace != 9 {
		t.Errorf("Expected used space 9, got %d", info.UsedSpace)
	}
	if info.AvailableSpace != 2039 {
		t.Errorf("Expected available space 2039, got %d", info.AvailableSpace)
	}
}

func TestInMemoryStorage_Clear(t *testing.T) {
	storage := NewInMemoryStorage(1024)
	ctx := context.Background()

	// Store some content
	content := &MediaContent{
		ID:   "clear-test",
		Type: MediaTypeText,
		Data: []byte("test"),
		Size: 4,
	}

	_, err := storage.Store(ctx, content)
	if err != nil {
		t.Fatalf("Failed to store content: %v", err)
	}

	// Verify content exists
	if storage.GetContentCount() != 1 {
		t.Error("Expected 1 content before clear")
	}

	// Clear storage
	storage.Clear()

	// Verify storage is empty
	if storage.GetContentCount() != 0 {
		t.Error("Expected 0 contents after clear")
	}

	info := storage.GetStorageInfo()
	if info.UsedSpace != 0 {
		t.Errorf("Expected used space 0 after clear, got %d", info.UsedSpace)
	}
}

func TestInMemoryStorage_GetContentsByType(t *testing.T) {
	storage := NewInMemoryStorage(1024)
	ctx := context.Background()

	// Store contents of different types
	contents := []*MediaContent{
		{ID: "img1", Type: MediaTypeImage, Data: []byte("img1"), Size: 4},
		{ID: "img2", Type: MediaTypeImage, Data: []byte("img2"), Size: 4},
		{ID: "txt1", Type: MediaTypeText, Data: []byte("txt1"), Size: 4},
		{ID: "aud1", Type: MediaTypeAudio, Data: []byte("aud1"), Size: 4},
	}

	for _, content := range contents {
		_, err := storage.Store(ctx, content)
		if err != nil {
			t.Fatalf("Failed to store content %s: %v", content.ID, err)
		}
	}

	// Get images
	images := storage.GetContentsByType(MediaTypeImage)
	if len(images) != 2 {
		t.Errorf("Expected 2 images, got %d", len(images))
	}

	// Get text
	texts := storage.GetContentsByType(MediaTypeText)
	if len(texts) != 1 {
		t.Errorf("Expected 1 text, got %d", len(texts))
	}

	// Get audio
	audios := storage.GetContentsByType(MediaTypeAudio)
	if len(audios) != 1 {
		t.Errorf("Expected 1 audio, got %d", len(audios))
	}

	// Get non-existent type
	videos := storage.GetContentsByType(MediaTypeVideo)
	if len(videos) != 0 {
		t.Errorf("Expected 0 videos, got %d", len(videos))
	}
}

func TestInMemoryStorage_ConcurrentAccess(t *testing.T) {
	storage := NewInMemoryStorage(10240)
	ctx := context.Background()

	// Test concurrent store operations
	done := make(chan bool, 10)

	for i := 0; i < 5; i++ {
		go func(id int) {
			content := &MediaContent{
				ID:   fmt.Sprintf("concurrent-%d", id),
				Type: MediaTypeText,
				Data: []byte(fmt.Sprintf("data-%d", id)),
				Size: int64(len(fmt.Sprintf("data-%d", id))),
			}
			_, err := storage.Store(ctx, content)
			if err != nil {
				t.Errorf("Concurrent store failed: %v", err)
			}
			done <- true
		}(i)
	}

	// Test concurrent retrieve operations
	for i := 0; i < 5; i++ {
		go func(id int) {
			// Try to retrieve (may fail if not stored yet, which is OK)
			storage.Retrieve(ctx, fmt.Sprintf("concurrent-%d", id))
			done <- true
		}(i)
	}

	// Wait for all goroutines
	for i := 0; i < 10; i++ {
		<-done
	}

	// Verify final state
	if storage.GetContentCount() != 5 {
		t.Errorf("Expected 5 contents after concurrent operations, got %d", storage.GetContentCount())
	}
}

func TestGenerateStorageID(t *testing.T) {
	id1 := generateStorageID()
	id2 := generateStorageID()

	if id1 == id2 {
		t.Error("Generated IDs should be unique")
	}

	if !strings.HasPrefix(id1, "content_") {
		t.Errorf("Expected ID to start with 'content_', got %s", id1)
	}
}

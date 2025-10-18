package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/klejdi94/kk-go-chain/pkg/multimodal"
)

func main() {
	fmt.Println("🎨 KKGoChain Multi-Modal Example")
	fmt.Println("================================")

	// Initialize components
	detector := multimodal.NewDefaultContentDetector()
	storage := multimodal.NewInMemoryStorage(100 * 1024 * 1024) // 100MB
	processor := multimodal.NewDefaultProcessor(multimodal.ProcessorConfig{
		MaxFileSize:         10 * 1024 * 1024, // 10MB
		EnableOCR:           false,            // Would require external OCR service
		EnableTranscription: false,            // Would require external transcription service
	})

	ctx := context.Background()

	// Example 1: Content Detection
	fmt.Println("\n1. Content Detection")
	fmt.Println("-------------------")

	testContents := []struct {
		name string
		data []byte
	}{
		{"JPEG Image", []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 0x4A, 0x46, 0x49, 0x46}},
		{"PNG Image", []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}},
		{"PDF Document", []byte("%PDF-1.4\nSample PDF content")},
		{"JSON Data", []byte(`{"name": "John", "age": 30, "skills": ["Go", "AI"]}`)},
		{"Markdown Text", []byte("# Hello World\n\n* This is a **markdown** document\n* With multiple items")},
		{"CSV Data", []byte("name,age,city\nJohn,30,NYC\nJane,25,LA\nBob,35,SF")},
	}

	for _, tc := range testContents {
		mediaType, err := detector.DetectType(ctx, tc.data)
		if err != nil {
			log.Printf("❌ Failed to detect type for %s: %v", tc.name, err)
			continue
		}

		format, err := detector.DetectFormat(ctx, tc.data, mediaType)
		if err != nil {
			log.Printf("❌ Failed to detect format for %s: %v", tc.name, err)
			continue
		}

		mimeType, _ := detector.DetectMimeType(ctx, tc.data)

		fmt.Printf("✅ %s: Type=%s, Format=%s, MIME=%s\n",
			tc.name, mediaType, format, mimeType)
	}

	// Example 2: Content Storage and Retrieval
	fmt.Println("\n2. Content Storage")
	fmt.Println("-----------------")

	imageContent := &multimodal.MediaContent{
		ID:          "sample-image",
		Type:        multimodal.MediaTypeImage,
		Format:      multimodal.FormatJPEG,
		Data:        []byte("fake JPEG image data for demonstration"),
		Size:        int64(len("fake JPEG image data for demonstration")),
		MimeType:    "image/jpeg",
		Filename:    "sample.jpg",
		Description: "A sample image for demonstration",
		Metadata: map[string]interface{}{
			"width":  800,
			"height": 600,
			"camera": "Canon EOS R5",
		},
		CreatedAt: time.Now(),
	}

	// Store content
	reference, err := storage.Store(ctx, imageContent)
	if err != nil {
		log.Fatalf("❌ Failed to store content: %v", err)
	}
	fmt.Printf("✅ Stored image with reference: %s\n", reference)

	// Retrieve content
	retrieved, err := storage.Retrieve(ctx, reference)
	if err != nil {
		log.Fatalf("❌ Failed to retrieve content: %v", err)
	}
	fmt.Printf("✅ Retrieved: %s (%s, %d bytes)\n",
		retrieved.Filename, retrieved.Format, retrieved.Size)

	// Example 3: Content Processing
	fmt.Println("\n3. Content Processing")
	fmt.Println("--------------------")

	// Process text content
	textContent := &multimodal.MediaContent{
		ID:       "sample-text",
		Type:     multimodal.MediaTypeText,
		Format:   multimodal.FormatMD,
		Data:     []byte("# Project Report\n\n## Summary\n\nThis is a **sample** markdown document with:\n\n* Multiple sections\n* **Bold** and *italic* text\n* Lists and headers\n\n## Conclusion\n\nMarkdown processing works!"),
		Size:     150,
		MimeType: "text/markdown",
		Filename: "report.md",
	}

	processingOpts := &multimodal.ProcessingOptions{
		MaxSize: 1024 * 1024, // 1MB
		Extract: &multimodal.ExtractionOptions{
			ExtractText: true,
		},
	}

	result, err := processor.Process(ctx, textContent, processingOpts)
	if err != nil {
		log.Fatalf("❌ Failed to process content: %v", err)
	}

	fmt.Printf("✅ Processed %s:\n", textContent.Filename)
	fmt.Printf("   - Format: %s\n", result.Content.Format)
	fmt.Printf("   - Size: %d bytes\n", result.Content.Size)
	fmt.Printf("   - Processing time: %v\n", result.Duration)
	if result.ExtractedText != "" {
		fmt.Printf("   - Extracted text: %s...\n",
			truncateString(result.ExtractedText, 100))
	}

	// Example 4: Multi-Modal Messages
	fmt.Println("\n4. Multi-Modal Messages")
	fmt.Println("----------------------")

	// Create a multi-modal message with text and image
	message := &multimodal.MultiModalMessage{
		ID:   "msg-001",
		Role: "user",
		Text: "Can you analyze this image and tell me what you see?",
		Contents: []*multimodal.MediaContent{
			{
				ID:          "analysis-image",
				Type:        multimodal.MediaTypeImage,
				Format:      multimodal.FormatPNG,
				Data:        []byte("fake PNG image data representing a chart"),
				Size:        42,
				MimeType:    "image/png",
				Description: "Sales chart showing quarterly growth",
				Metadata: map[string]interface{}{
					"chart_type": "bar",
					"quarters":   []string{"Q1", "Q2", "Q3", "Q4"},
					"values":     []int{100, 150, 200, 180},
				},
			},
		},
		Timestamp: time.Now(),
		Metadata: map[string]interface{}{
			"session_id": "session-123",
			"user_id":    "user-456",
		},
	}

	fmt.Printf("✅ Created multi-modal message:\n")
	fmt.Printf("   - ID: %s\n", message.ID)
	fmt.Printf("   - Role: %s\n", message.Role)
	fmt.Printf("   - Text: %s\n", message.Text)
	fmt.Printf("   - Contents: %d items\n", len(message.Contents))
	for i, content := range message.Contents {
		fmt.Printf("     [%d] %s (%s, %d bytes)\n",
			i+1, content.Type, content.Format, content.Size)
	}

	// Example 5: OpenAI Multi-Modal Client (Demo - requires API key)
	fmt.Println("\n5. OpenAI Multi-Modal Integration")
	fmt.Println("--------------------------------")

	// Note: This would require a real API key to work
	fmt.Println("📝 OpenAI Multi-Modal Client Configuration:")

	config := multimodal.OpenAIMultiModalConfig{
		APIKey:  "your-openai-api-key-here",
		Model:   "gpt-4-vision-preview",
		BaseURL: "https://api.openai.com/v1",
		Timeout: 30 * time.Second,
	}

	fmt.Printf("   - Model: %s\n", config.Model)
	fmt.Printf("   - Base URL: %s\n", config.BaseURL)
	fmt.Printf("   - Timeout: %v\n", config.Timeout)

	// Show capabilities
	fmt.Println("\n📋 Multi-Modal Capabilities:")
	capabilities := multimodal.MultiModalCapabilities{
		SupportedInputTypes:  []multimodal.MediaType{multimodal.MediaTypeImage, multimodal.MediaTypeText},
		SupportedOutputTypes: []multimodal.MediaType{multimodal.MediaTypeText},
		MaxInputSize:         20 * 1024 * 1024, // 20MB
		MaxOutputSize:        4096,             // 4K tokens
		SupportedFormats: map[multimodal.MediaType][]multimodal.ContentFormat{
			multimodal.MediaTypeImage: {
				multimodal.FormatJPEG, multimodal.FormatPNG,
				multimodal.FormatGIF, multimodal.FormatWEBP,
			},
			multimodal.MediaTypeText: {multimodal.FormatTXT, multimodal.FormatMD},
		},
		Features: []string{
			"image_understanding", "text_generation",
			"visual_question_answering", "image_description",
		},
	}

	fmt.Printf("   - Input types: %v\n", capabilities.SupportedInputTypes)
	fmt.Printf("   - Output types: %v\n", capabilities.SupportedOutputTypes)
	fmt.Printf("   - Max input size: %d MB\n", capabilities.MaxInputSize/(1024*1024))
	fmt.Printf("   - Features: %v\n", capabilities.Features)

	// Example 6: Storage Information
	fmt.Println("\n6. Storage Information")
	fmt.Println("---------------------")

	storageInfo := storage.GetStorageInfo()
	fmt.Printf("✅ Storage Status:\n")
	fmt.Printf("   - Type: %s\n", storageInfo.Type)
	fmt.Printf("   - Total space: %d bytes\n", storageInfo.TotalSpace)
	fmt.Printf("   - Used space: %d bytes\n", storageInfo.UsedSpace)
	fmt.Printf("   - Available space: %d bytes\n", storageInfo.AvailableSpace)
	fmt.Printf("   - Max file size: %d bytes\n", storageInfo.MaxFileSize)

	// List stored contents
	contents, err := storage.List(ctx, "", 0, 10)
	if err != nil {
		log.Printf("❌ Failed to list contents: %v", err)
	} else {
		fmt.Printf("   - Stored contents: %d items\n", len(contents))
		for i, content := range contents {
			fmt.Printf("     [%d] %s (%s)\n", i+1, content.ID, content.Type)
		}
	}

	fmt.Println("\n🎉 Multi-Modal Example Complete!")
	fmt.Println("\n💡 Next Steps:")
	fmt.Println("   - Add your OpenAI API key to test real multi-modal LLM calls")
	fmt.Println("   - Implement OCR service integration for image text extraction")
	fmt.Println("   - Add transcription service for audio/video processing")
	fmt.Println("   - Explore file system storage for persistent content")
	fmt.Println("   - Build custom processors for specific media types")
}

// Helper function to truncate strings
func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}

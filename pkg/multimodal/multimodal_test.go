package multimodal

import (
	"strings"
	"testing"
	"time"
)

func TestMediaContent(t *testing.T) {
	content := &MediaContent{
		ID:          "test-content-1",
		Type:        MediaTypeImage,
		Format:      FormatJPEG,
		Data:        []byte("fake image data"),
		Size:        15,
		MimeType:    "image/jpeg",
		Filename:    "test.jpg",
		Description: "Test image",
		Metadata:    map[string]interface{}{"width": 800, "height": 600},
		CreatedAt:   time.Now(),
	}

	if content.ID != "test-content-1" {
		t.Errorf("Expected ID 'test-content-1', got %s", content.ID)
	}
	if content.Type != MediaTypeImage {
		t.Errorf("Expected type %s, got %s", MediaTypeImage, content.Type)
	}
	if content.Format != FormatJPEG {
		t.Errorf("Expected format %s, got %s", FormatJPEG, content.Format)
	}
	if content.Size != 15 {
		t.Errorf("Expected size 15, got %d", content.Size)
	}
}

func TestMultiModalMessage(t *testing.T) {
	content := &MediaContent{
		ID:     "img-1",
		Type:   MediaTypeImage,
		Format: FormatPNG,
		Data:   []byte("fake png data"),
		Size:   13,
	}

	message := &MultiModalMessage{
		ID:       "msg-1",
		Role:     "user",
		Text:     "What do you see in this image?",
		Contents: []*MediaContent{content},
		Timestamp: time.Now(),
		Metadata: map[string]interface{}{"source": "test"},
	}

	if message.Role != "user" {
		t.Errorf("Expected role 'user', got %s", message.Role)
	}
	if len(message.Contents) != 1 {
		t.Errorf("Expected 1 content item, got %d", len(message.Contents))
	}
	if message.Contents[0].Type != MediaTypeImage {
		t.Errorf("Expected content type %s, got %s", MediaTypeImage, message.Contents[0].Type)
	}
}

func TestProcessingOptions(t *testing.T) {
	opts := &ProcessingOptions{
		MaxSize:        1024 * 1024,
		AllowedFormats: []ContentFormat{FormatJPEG, FormatPNG},
		Quality:        80,
		Resize: &ResizeOptions{
			Width:     800,
			Height:    600,
			KeepRatio: true,
		},
		OCR: &OCROptions{
			Language:   "en",
			Engine:     "tesseract",
			Confidence: 0.8,
		},
	}

	if opts.MaxSize != 1024*1024 {
		t.Errorf("Expected max size %d, got %d", 1024*1024, opts.MaxSize)
	}
	if len(opts.AllowedFormats) != 2 {
		t.Errorf("Expected 2 allowed formats, got %d", len(opts.AllowedFormats))
	}
	if opts.Resize.Width != 800 {
		t.Errorf("Expected resize width 800, got %d", opts.Resize.Width)
	}
	if opts.OCR.Language != "en" {
		t.Errorf("Expected OCR language 'en', got %s", opts.OCR.Language)
	}
}

func TestMultiModalOptions(t *testing.T) {
	opts := ApplyMultiModalOptions(
		WithMultiModalTemperature(0.7),
		WithMultiModalMaxTokens(1000),
		WithMultiModalModel("gpt-4-vision-preview"),
		WithMultiModalMetadata(map[string]interface{}{"test": "value"}),
	)

	if opts.Temperature == nil || *opts.Temperature != 0.7 {
		t.Error("Temperature option not applied correctly")
	}
	if opts.MaxTokens == nil || *opts.MaxTokens != 1000 {
		t.Error("MaxTokens option not applied correctly")
	}
	if opts.Model != "gpt-4-vision-preview" {
		t.Errorf("Expected model 'gpt-4-vision-preview', got %s", opts.Model)
	}
	if opts.Metadata["test"] != "value" {
		t.Error("Metadata option not applied correctly")
	}
}

func TestMultiModalResponse(t *testing.T) {
	response := &MultiModalResponse{
		Text: "I can see a beautiful landscape with mountains and a lake.",
		TokensUsed: TokenUsage{
			PromptTokens:     50,
			CompletionTokens: 25,
			TotalTokens:      75,
			ImageTokens:      100,
		},
		Model:        "gpt-4-vision-preview",
		Provider:     "openai",
		Duration:     2 * time.Second,
		FinishReason: "stop",
		Metadata:     map[string]interface{}{"id": "resp-123"},
	}

	if !strings.Contains(response.Text, "landscape") {
		t.Error("Response text should contain 'landscape'")
	}
	if response.TokensUsed.TotalTokens != 75 {
		t.Errorf("Expected total tokens 75, got %d", response.TokensUsed.TotalTokens)
	}
	if response.TokensUsed.ImageTokens != 100 {
		t.Errorf("Expected image tokens 100, got %d", response.TokensUsed.ImageTokens)
	}
	if response.Provider != "openai" {
		t.Errorf("Expected provider 'openai', got %s", response.Provider)
	}
}

func TestMultiModalToken(t *testing.T) {
	token := &MultiModalToken{
		Text:         "Beautiful",
		IsComplete:   false,
		TokenIndex:   5,
		FinishReason: "",
		Metadata:     map[string]interface{}{"confidence": 0.95},
	}

	if token.Text != "Beautiful" {
		t.Errorf("Expected text 'Beautiful', got %s", token.Text)
	}
	if token.IsComplete {
		t.Error("Token should not be complete")
	}
	if token.TokenIndex != 5 {
		t.Errorf("Expected token index 5, got %d", token.TokenIndex)
	}
}

func TestMultiModalCapabilities(t *testing.T) {
	caps := MultiModalCapabilities{
		SupportedInputTypes:  []MediaType{MediaTypeImage, MediaTypeText},
		SupportedOutputTypes: []MediaType{MediaTypeText},
		MaxInputSize:         20 * 1024 * 1024,
		MaxOutputSize:        4096,
		SupportedFormats: map[MediaType][]ContentFormat{
			MediaTypeImage: {FormatJPEG, FormatPNG, FormatGIF},
			MediaTypeText:  {FormatTXT, FormatMD},
		},
		Features: []string{"image_understanding", "text_generation"},
	}

	if len(caps.SupportedInputTypes) != 2 {
		t.Errorf("Expected 2 supported input types, got %d", len(caps.SupportedInputTypes))
	}
	if caps.MaxInputSize != 20*1024*1024 {
		t.Errorf("Expected max input size %d, got %d", 20*1024*1024, caps.MaxInputSize)
	}
	if len(caps.SupportedFormats[MediaTypeImage]) != 3 {
		t.Errorf("Expected 3 image formats, got %d", len(caps.SupportedFormats[MediaTypeImage]))
	}
	if len(caps.Features) != 2 {
		t.Errorf("Expected 2 features, got %d", len(caps.Features))
	}
}

func TestProcessingResult(t *testing.T) {
	content := &MediaContent{
		ID:     "test-content",
		Type:   MediaTypeImage,
		Format: FormatJPEG,
	}

	result := &ProcessingResult{
		Content:       content,
		ExtractedText: "Some extracted text",
		OCRText:       "OCR result text",
		Metadata: map[string]interface{}{
			"width":  800,
			"height": 600,
		},
		Warnings:    []string{"Low image quality"},
		ProcessedAt: time.Now(),
		Duration:    500 * time.Millisecond,
	}

	if result.Content.ID != "test-content" {
		t.Errorf("Expected content ID 'test-content', got %s", result.Content.ID)
	}
	if result.ExtractedText != "Some extracted text" {
		t.Errorf("Expected extracted text 'Some extracted text', got %s", result.ExtractedText)
	}
	if result.OCRText != "OCR result text" {
		t.Errorf("Expected OCR text 'OCR result text', got %s", result.OCRText)
	}
	if len(result.Warnings) != 1 {
		t.Errorf("Expected 1 warning, got %d", len(result.Warnings))
	}
	if result.Duration != 500*time.Millisecond {
		t.Errorf("Expected duration 500ms, got %v", result.Duration)
	}
}

func TestOutputFormatOptions(t *testing.T) {
	opts := &OutputFormatOptions{
		IncludeText:   true,
		IncludeImages: true,
		IncludeAudio:  false,
		ImageFormat:   FormatPNG,
		AudioFormat:   FormatMP3,
		Quality:       85,
	}

	if !opts.IncludeText {
		t.Error("Expected IncludeText to be true")
	}
	if !opts.IncludeImages {
		t.Error("Expected IncludeImages to be true")
	}
	if opts.IncludeAudio {
		t.Error("Expected IncludeAudio to be false")
	}
	if opts.ImageFormat != FormatPNG {
		t.Errorf("Expected image format %s, got %s", FormatPNG, opts.ImageFormat)
	}
	if opts.Quality != 85 {
		t.Errorf("Expected quality 85, got %d", opts.Quality)
	}
}

func TestProcessorInfo(t *testing.T) {
	info := ProcessorInfo{
		Name:            "TestProcessor",
		Version:         "1.0.0",
		SupportedTypes:  []MediaType{MediaTypeImage, MediaTypeText},
		MaxFileSize:     100 * 1024 * 1024,
		Features:        []string{"resize", "ocr", "format_conversion"},
	}

	if info.Name != "TestProcessor" {
		t.Errorf("Expected name 'TestProcessor', got %s", info.Name)
	}
	if info.Version != "1.0.0" {
		t.Errorf("Expected version '1.0.0', got %s", info.Version)
	}
	if len(info.SupportedTypes) != 2 {
		t.Errorf("Expected 2 supported types, got %d", len(info.SupportedTypes))
	}
	if info.MaxFileSize != 100*1024*1024 {
		t.Errorf("Expected max file size %d, got %d", 100*1024*1024, info.MaxFileSize)
	}
	if len(info.Features) != 3 {
		t.Errorf("Expected 3 features, got %d", len(info.Features))
	}
}

func TestStorageInfo(t *testing.T) {
	info := StorageInfo{
		Type:           "in-memory",
		TotalSpace:     1024 * 1024 * 1024,
		UsedSpace:      512 * 1024 * 1024,
		AvailableSpace: 512 * 1024 * 1024,
		MaxFileSize:    100 * 1024 * 1024,
	}

	if info.Type != "in-memory" {
		t.Errorf("Expected type 'in-memory', got %s", info.Type)
	}
	if info.TotalSpace != 1024*1024*1024 {
		t.Errorf("Expected total space %d, got %d", 1024*1024*1024, info.TotalSpace)
	}
	if info.UsedSpace != 512*1024*1024 {
		t.Errorf("Expected used space %d, got %d", 512*1024*1024, info.UsedSpace)
	}
	if info.AvailableSpace != 512*1024*1024 {
		t.Errorf("Expected available space %d, got %d", 512*1024*1024, info.AvailableSpace)
	}
}

package multimodal

import (
	"context"
	"fmt"
	"image"
	"strings"
	"time"

	_ "image/gif"  // Register GIF format
	_ "image/jpeg" // Register JPEG format
	_ "image/png"  // Register PNG format
)

type DefaultProcessor struct {
	detector  ContentDetector
	converter Converter
	storage   Storage
	config    ProcessorConfig
}

type ProcessorConfig struct {
	MaxFileSize     int64                              `json:"max_file_size"`
	SupportedTypes  []MediaType                        `json:"supported_types"`
	SupportedFormats map[MediaType][]ContentFormat     `json:"supported_formats"`
	DefaultOptions  *ProcessingOptions                 `json:"default_options"`
	TempDir         string                             `json:"temp_dir"`
	EnableOCR       bool                               `json:"enable_ocr"`
	EnableTranscription bool                           `json:"enable_transcription"`
}

func NewDefaultProcessor(config ProcessorConfig) *DefaultProcessor {
	if config.MaxFileSize == 0 {
		config.MaxFileSize = 100 * 1024 * 1024 // 100MB default
	}

	if config.SupportedTypes == nil {
		config.SupportedTypes = []MediaType{
			MediaTypeImage, MediaTypeAudio, MediaTypeVideo, MediaTypeDocument, MediaTypeText,
		}
	}

	if config.SupportedFormats == nil {
		config.SupportedFormats = map[MediaType][]ContentFormat{
			MediaTypeImage: {
				FormatJPEG, FormatPNG, FormatGIF, FormatWEBP, FormatBMP,
			},
			MediaTypeAudio: {
				FormatMP3, FormatWAV, FormatFLAC, FormatOGG,
			},
			MediaTypeVideo: {
				FormatMP4, FormatAVI, FormatMOV, FormatWEBM,
			},
			MediaTypeDocument: {
				FormatPDF, FormatDOCX, FormatTXT, FormatMD, FormatHTML, FormatXML, FormatJSON, FormatCSV,
			},
			MediaTypeText: {
				FormatTXT, FormatMD, FormatHTML, FormatXML, FormatJSON, FormatCSV,
			},
		}
	}

	return &DefaultProcessor{
		detector: NewDefaultContentDetector(),
		config:   config,
	}
}

func (p *DefaultProcessor) Process(ctx context.Context, content *MediaContent, opts *ProcessingOptions) (*ProcessingResult, error) {
	startTime := time.Now()

	// Validate input
	if content == nil {
		return nil, fmt.Errorf("content is nil")
	}

	// Apply default options if none provided
	if opts == nil {
		opts = p.config.DefaultOptions
		if opts == nil {
			opts = &ProcessingOptions{}
		}
	}

	// Validate content
	if err := p.validateContent(content, opts); err != nil {
		return nil, fmt.Errorf("content validation failed: %w", err)
	}

	result := &ProcessingResult{
		Content:     content,
		Metadata:    make(map[string]interface{}),
		ProcessedAt: time.Now(),
	}

	// Detect content type and format if not provided
	if content.Type == "" || content.Format == "" {
		if err := p.detectContentInfo(ctx, content); err != nil {
			result.Warnings = append(result.Warnings, fmt.Sprintf("Content detection failed: %v", err))
		}
	}

	// Process based on media type
	switch content.Type {
	case MediaTypeImage:
		if err := p.processImage(ctx, content, opts, result); err != nil {
			return nil, fmt.Errorf("image processing failed: %w", err)
		}
	case MediaTypeAudio:
		if err := p.processAudio(ctx, content, opts, result); err != nil {
			return nil, fmt.Errorf("audio processing failed: %w", err)
		}
	case MediaTypeVideo:
		if err := p.processVideo(ctx, content, opts, result); err != nil {
			return nil, fmt.Errorf("video processing failed: %w", err)
		}
	case MediaTypeDocument:
		if err := p.processDocument(ctx, content, opts, result); err != nil {
			return nil, fmt.Errorf("document processing failed: %w", err)
		}
	case MediaTypeText:
		if err := p.processText(ctx, content, opts, result); err != nil {
			return nil, fmt.Errorf("text processing failed: %w", err)
		}
	default:
		return nil, fmt.Errorf("unsupported media type: %s", content.Type)
	}

	result.Duration = time.Since(startTime)
	return result, nil
}

func (p *DefaultProcessor) ProcessBatch(ctx context.Context, contents []*MediaContent, opts *ProcessingOptions) ([]*ProcessingResult, error) {
	if len(contents) == 0 {
		return nil, fmt.Errorf("no contents provided")
	}

	results := make([]*ProcessingResult, len(contents))
	
	// Process each content
	for i, content := range contents {
		result, err := p.Process(ctx, content, opts)
		if err != nil {
			// Continue processing other contents, but record the error
			results[i] = &ProcessingResult{
				Content:     content,
				Metadata:    map[string]interface{}{"error": err.Error()},
				ProcessedAt: time.Now(),
			}
		} else {
			results[i] = result
		}
	}

	return results, nil
}

func (p *DefaultProcessor) ValidateContent(ctx context.Context, content *MediaContent, opts *ValidationOptions) error {
	validationOpts := &ProcessingOptions{
		Validation: opts,
	}
	if opts != nil && opts.MaxDimensions != nil {
		// Convert max dimensions to max size (width * height * 4 bytes per pixel)
		validationOpts.MaxSize = int64(opts.MaxDimensions.Width * opts.MaxDimensions.Height * 4)
	}
	return p.validateContent(content, validationOpts)
}

func (p *DefaultProcessor) GetSupportedFormats(mediaType MediaType) []ContentFormat {
	formats, exists := p.config.SupportedFormats[mediaType]
	if !exists {
		return nil
	}
	
	// Return a copy to prevent modification
	result := make([]ContentFormat, len(formats))
	copy(result, formats)
	return result
}

func (p *DefaultProcessor) GetProcessorInfo() ProcessorInfo {
	features := []string{"content_detection", "format_validation"}
	
	if p.config.EnableOCR {
		features = append(features, "ocr")
	}
	
	if p.config.EnableTranscription {
		features = append(features, "transcription")
	}

	return ProcessorInfo{
		Name:             "DefaultProcessor",
		Version:          "1.0.0",
		SupportedTypes:   p.config.SupportedTypes,
		SupportedFormats: p.config.SupportedFormats,
		MaxFileSize:      p.config.MaxFileSize,
		Features:         features,
	}
}

func (p *DefaultProcessor) validateContent(content *MediaContent, opts *ProcessingOptions) error {
	// Check file size
	maxSize := p.config.MaxFileSize
	if opts != nil && opts.MaxSize > 0 {
		maxSize = opts.MaxSize
	}
	
	if content.Size > maxSize {
		return fmt.Errorf("content size %d exceeds maximum allowed size %d", content.Size, maxSize)
	}

	// Validate using detector
	if err := p.detector.ValidateContent(context.Background(), content); err != nil {
		return err
	}

	// Check allowed formats
	if opts != nil && len(opts.AllowedFormats) > 0 {
		allowed := false
		for _, format := range opts.AllowedFormats {
			if format == content.Format {
				allowed = true
				break
			}
		}
		if !allowed {
			return fmt.Errorf("format %s is not allowed", content.Format)
		}
	}

	return nil
}

func (p *DefaultProcessor) detectContentInfo(ctx context.Context, content *MediaContent) error {
	if len(content.Data) == 0 {
		return fmt.Errorf("no data available for detection")
	}

	// Detect type if not provided
	if content.Type == "" {
		mediaType, err := p.detector.DetectType(ctx, content.Data)
		if err != nil {
			return fmt.Errorf("failed to detect media type: %w", err)
		}
		content.Type = mediaType
	}

	// Detect format if not provided
	if content.Format == "" {
		format, err := p.detector.DetectFormat(ctx, content.Data, content.Type)
		if err != nil {
			return fmt.Errorf("failed to detect format: %w", err)
		}
		content.Format = format
	}

	// Detect MIME type if not provided
	if content.MimeType == "" {
		mimeType, err := p.detector.DetectMimeType(ctx, content.Data)
		if err != nil {
			return fmt.Errorf("failed to detect MIME type: %w", err)
		}
		content.MimeType = mimeType
	}

	return nil
}

func (p *DefaultProcessor) processImage(ctx context.Context, content *MediaContent, opts *ProcessingOptions, result *ProcessingResult) error {
	// Decode image to get metadata
	img, format, err := image.Decode(strings.NewReader(string(content.Data)))
	if err != nil {
		return fmt.Errorf("failed to decode image: %w", err)
	}

	bounds := img.Bounds()
	result.Metadata["width"] = bounds.Dx()
	result.Metadata["height"] = bounds.Dy()
	result.Metadata["format"] = format

	// Resize if requested
	if opts != nil && opts.Resize != nil {
		resizedImg, err := p.resizeImage(img, opts.Resize)
		if err != nil {
			result.Warnings = append(result.Warnings, fmt.Sprintf("Image resize failed: %v", err))
		} else {
			// Update content with resized image
			if err := p.encodeImage(resizedImg, content); err != nil {
				result.Warnings = append(result.Warnings, fmt.Sprintf("Image encoding failed: %v", err))
			}
		}
	}

	// OCR if requested and enabled
	if opts != nil && opts.OCR != nil && p.config.EnableOCR {
		ocrText, err := p.performOCR(ctx, content, opts.OCR)
		if err != nil {
			result.Warnings = append(result.Warnings, fmt.Sprintf("OCR failed: %v", err))
		} else {
			result.OCRText = ocrText
		}
	}

	return nil
}

func (p *DefaultProcessor) processAudio(ctx context.Context, content *MediaContent, opts *ProcessingOptions, result *ProcessingResult) error {
	// Basic audio metadata extraction would go here
	result.Metadata["format"] = string(content.Format)
	result.Metadata["size"] = content.Size

	// Transcription if requested and enabled
	if opts != nil && opts.Transcription != nil && p.config.EnableTranscription {
		transcription, err := p.performTranscription(ctx, content, opts.Transcription)
		if err != nil {
			result.Warnings = append(result.Warnings, fmt.Sprintf("Transcription failed: %v", err))
		} else {
			result.Transcription = transcription
		}
	}

	return nil
}

func (p *DefaultProcessor) processVideo(ctx context.Context, content *MediaContent, opts *ProcessingOptions, result *ProcessingResult) error {
	// Basic video metadata extraction would go here
	result.Metadata["format"] = string(content.Format)
	result.Metadata["size"] = content.Size

	// Extract audio for transcription if requested
	if opts != nil && opts.Transcription != nil && p.config.EnableTranscription {
		transcription, err := p.performTranscription(ctx, content, opts.Transcription)
		if err != nil {
			result.Warnings = append(result.Warnings, fmt.Sprintf("Video transcription failed: %v", err))
		} else {
			result.Transcription = transcription
		}
	}

	return nil
}

func (p *DefaultProcessor) processDocument(ctx context.Context, content *MediaContent, opts *ProcessingOptions, result *ProcessingResult) error {
	result.Metadata["format"] = string(content.Format)
	result.Metadata["size"] = content.Size

	// Extract text if requested
	if opts != nil && opts.Extract != nil && opts.Extract.ExtractText {
		extractedText, err := p.extractTextFromDocument(ctx, content)
		if err != nil {
			result.Warnings = append(result.Warnings, fmt.Sprintf("Text extraction failed: %v", err))
		} else {
			result.ExtractedText = extractedText
		}
	}

	return nil
}

func (p *DefaultProcessor) processText(ctx context.Context, content *MediaContent, opts *ProcessingOptions, result *ProcessingResult) error {
	result.Metadata["format"] = string(content.Format)
	result.Metadata["size"] = content.Size
	result.Metadata["character_count"] = len(content.Data)
	result.Metadata["line_count"] = strings.Count(string(content.Data), "\n") + 1

	// Text is already extracted
	result.ExtractedText = string(content.Data)

	return nil
}

func (p *DefaultProcessor) resizeImage(img image.Image, opts *ResizeOptions) (image.Image, error) {
	// This is a placeholder - in a real implementation, you'd use a library like
	// github.com/nfnt/resize or github.com/disintegration/imaging
	return img, fmt.Errorf("image resizing not implemented")
}

func (p *DefaultProcessor) encodeImage(img image.Image, content *MediaContent) error {
	// This is a placeholder - encode based on the desired format
	switch content.Format {
	case FormatJPEG:
		// Use jpeg.Encode
		return fmt.Errorf("JPEG encoding not implemented")
	case FormatPNG:
		// Use png.Encode
		return fmt.Errorf("PNG encoding not implemented")
	default:
		return fmt.Errorf("unsupported image format for encoding: %s", content.Format)
	}
}

func (p *DefaultProcessor) performOCR(ctx context.Context, content *MediaContent, opts *OCROptions) (string, error) {
	// This is a placeholder - in a real implementation, you'd integrate with
	// Tesseract, Google Cloud Vision API, or similar OCR service
	return "", fmt.Errorf("OCR not implemented")
}

func (p *DefaultProcessor) performTranscription(ctx context.Context, content *MediaContent, opts *TranscriptionOptions) (string, error) {
	// This is a placeholder - in a real implementation, you'd integrate with
	// OpenAI Whisper, Google Speech-to-Text, or similar transcription service
	return "", fmt.Errorf("transcription not implemented")
}

func (p *DefaultProcessor) extractTextFromDocument(ctx context.Context, content *MediaContent) (string, error) {
	switch content.Format {
	case FormatTXT, FormatMD, FormatCSV:
		return string(content.Data), nil
	case FormatJSON:
		// For JSON, return formatted version
		return string(content.Data), nil
	case FormatHTML:
		// Strip HTML tags and return text
		return p.stripHTMLTags(string(content.Data)), nil
	case FormatPDF:
		// This is a placeholder - in a real implementation, you'd use a PDF library
		return "", fmt.Errorf("PDF text extraction not implemented")
	case FormatDOCX:
		// This is a placeholder - in a real implementation, you'd use a DOCX library
		return "", fmt.Errorf("DOCX text extraction not implemented")
	default:
		return "", fmt.Errorf("text extraction not supported for format: %s", content.Format)
	}
}

func (p *DefaultProcessor) stripHTMLTags(html string) string {
	// This is a very basic implementation - in production, use a proper HTML parser
	result := html
	
	// Remove script and style content
	result = removeTagContent(result, "script")
	result = removeTagContent(result, "style")
	
	// Remove all HTML tags
	inTag := false
	var cleaned strings.Builder
	
	for _, char := range result {
		if char == '<' {
			inTag = true
		} else if char == '>' {
			inTag = false
		} else if !inTag {
			cleaned.WriteRune(char)
		}
	}
	
	return strings.TrimSpace(cleaned.String())
}

func removeTagContent(html, tag string) string {
	startTag := "<" + tag
	endTag := "</" + tag + ">"
	
	for {
		start := strings.Index(strings.ToLower(html), startTag)
		if start == -1 {
			break
		}
		
		end := strings.Index(strings.ToLower(html[start:]), endTag)
		if end == -1 {
			break
		}
		
		end += start + len(endTag)
		html = html[:start] + html[end:]
	}
	
	return html
}

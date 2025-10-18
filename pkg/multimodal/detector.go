package multimodal

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"strings"
)

type DefaultContentDetector struct {
	// Configuration options
	maxSampleSize int
}

func NewDefaultContentDetector() *DefaultContentDetector {
	return &DefaultContentDetector{
		maxSampleSize: 512, // Read first 512 bytes for detection
	}
}

func (d *DefaultContentDetector) DetectType(ctx context.Context, data []byte) (MediaType, error) {
	if len(data) == 0 {
		return "", fmt.Errorf("empty content")
	}

	// Get sample for detection
	sample := data
	if len(data) > d.maxSampleSize {
		sample = data[:d.maxSampleSize]
	}

	// Detect MIME type first
	mimeType := http.DetectContentType(sample)
	
	// Map MIME type to MediaType
	switch {
	case strings.HasPrefix(mimeType, "image/"):
		return MediaTypeImage, nil
	case strings.HasPrefix(mimeType, "audio/"):
		return MediaTypeAudio, nil
	case strings.HasPrefix(mimeType, "video/"):
		return MediaTypeVideo, nil
	case strings.HasPrefix(mimeType, "text/"):
		return MediaTypeText, nil
	case mimeType == "application/pdf":
		return MediaTypeDocument, nil
	case strings.Contains(mimeType, "json"):
		return MediaTypeDocument, nil
	case strings.Contains(mimeType, "xml"):
		return MediaTypeDocument, nil
	default:
		// Try to detect based on content patterns
		return d.detectByContent(sample)
	}
}

func (d *DefaultContentDetector) DetectFormat(ctx context.Context, data []byte, mediaType MediaType) (ContentFormat, error) {
	if len(data) == 0 {
		return "", fmt.Errorf("empty content")
	}

	sample := data
	if len(data) > d.maxSampleSize {
		sample = data[:d.maxSampleSize]
	}

	switch mediaType {
	case MediaTypeImage:
		return d.detectImageFormat(sample)
	case MediaTypeAudio:
		return d.detectAudioFormat(sample)
	case MediaTypeVideo:
		return d.detectVideoFormat(sample)
	case MediaTypeDocument:
		return d.detectDocumentFormat(sample)
	case MediaTypeText:
		return d.detectTextFormat(sample)
	default:
		return "", fmt.Errorf("unsupported media type: %s", mediaType)
	}
}

func (d *DefaultContentDetector) DetectMimeType(ctx context.Context, data []byte) (string, error) {
	if len(data) == 0 {
		return "", fmt.Errorf("empty content")
	}

	sample := data
	if len(data) > d.maxSampleSize {
		sample = data[:d.maxSampleSize]
	}

	return http.DetectContentType(sample), nil
}

func (d *DefaultContentDetector) ValidateContent(ctx context.Context, content *MediaContent) error {
	if content == nil {
		return fmt.Errorf("content is nil")
	}

	if len(content.Data) == 0 && content.URL == "" && content.Reader == nil {
		return fmt.Errorf("no content data provided")
	}

	// Validate media type and format consistency
	if content.Type != "" && content.Format != "" {
		if !d.isValidFormatForType(content.Format, content.Type) {
			return fmt.Errorf("format %s is not valid for media type %s", content.Format, content.Type)
		}
	}

	// Validate MIME type consistency
	if content.MimeType != "" && content.Type != "" {
		expectedType := d.getMediaTypeFromMime(content.MimeType)
		if expectedType != content.Type {
			return fmt.Errorf("MIME type %s does not match media type %s", content.MimeType, content.Type)
		}
	}

	return nil
}

func (d *DefaultContentDetector) detectByContent(data []byte) (MediaType, error) {
	// Check for common file signatures
	if len(data) < 4 {
		return MediaTypeText, nil // Default to text for small content
	}

	// PDF signature
	if bytes.HasPrefix(data, []byte("%PDF")) {
		return MediaTypeDocument, nil
	}

	// ZIP-based formats (DOCX, etc.)
	if bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		return MediaTypeDocument, nil
	}

	// Check for text patterns
	if d.isTextContent(data) {
		return MediaTypeText, nil
	}

	// Default to document for unknown binary content
	return MediaTypeDocument, nil
}

func (d *DefaultContentDetector) detectImageFormat(data []byte) (ContentFormat, error) {
	if len(data) < 8 {
		return "", fmt.Errorf("insufficient data for image format detection")
	}

	// JPEG
	if bytes.HasPrefix(data, []byte{0xFF, 0xD8, 0xFF}) {
		return FormatJPEG, nil
	}

	// PNG
	if bytes.HasPrefix(data, []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}) {
		return FormatPNG, nil
	}

	// GIF
	if bytes.HasPrefix(data, []byte("GIF87a")) || bytes.HasPrefix(data, []byte("GIF89a")) {
		return FormatGIF, nil
	}

	// WebP
	if len(data) >= 12 && bytes.HasPrefix(data, []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")) {
		return FormatWEBP, nil
	}

	// BMP
	if bytes.HasPrefix(data, []byte("BM")) {
		return FormatBMP, nil
	}

	// SVG (XML-based)
	if bytes.Contains(data[:min(len(data), 1024)], []byte("<svg")) {
		return FormatSVG, nil
	}

	return "", fmt.Errorf("unknown image format")
}

func (d *DefaultContentDetector) detectAudioFormat(data []byte) (ContentFormat, error) {
	if len(data) < 12 {
		return "", fmt.Errorf("insufficient data for audio format detection")
	}

	// MP3
	if bytes.HasPrefix(data, []byte("ID3")) || (data[0] == 0xFF && (data[1]&0xE0) == 0xE0) {
		return FormatMP3, nil
	}

	// WAV
	if bytes.HasPrefix(data, []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WAVE")) {
		return FormatWAV, nil
	}

	// FLAC
	if bytes.HasPrefix(data, []byte("fLaC")) {
		return FormatFLAC, nil
	}

	// OGG
	if bytes.HasPrefix(data, []byte("OggS")) {
		return FormatOGG, nil
	}

	return "", fmt.Errorf("unknown audio format")
}

func (d *DefaultContentDetector) detectVideoFormat(data []byte) (ContentFormat, error) {
	if len(data) < 12 {
		return "", fmt.Errorf("insufficient data for video format detection")
	}

	// MP4
	if len(data) >= 8 && (bytes.Equal(data[4:8], []byte("ftyp")) || bytes.Equal(data[4:8], []byte("mdat"))) {
		return FormatMP4, nil
	}

	// AVI
	if bytes.HasPrefix(data, []byte("RIFF")) && bytes.Equal(data[8:12], []byte("AVI ")) {
		return FormatAVI, nil
	}

	// WebM
	if bytes.HasPrefix(data, []byte{0x1A, 0x45, 0xDF, 0xA3}) {
		return FormatWEBM, nil
	}

	return "", fmt.Errorf("unknown video format")
}

func (d *DefaultContentDetector) detectDocumentFormat(data []byte) (ContentFormat, error) {
	if len(data) < 4 {
		return FormatTXT, nil // Default to text
	}

	// PDF
	if bytes.HasPrefix(data, []byte("%PDF")) {
		return FormatPDF, nil
	}

	// ZIP-based formats (DOCX)
	if bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		// Could be DOCX, but we'd need to examine internal structure
		return FormatDOCX, nil
	}

	// HTML
	if bytes.Contains(data[:min(len(data), 1024)], []byte("<html")) ||
		bytes.Contains(data[:min(len(data), 1024)], []byte("<!DOCTYPE")) {
		return FormatHTML, nil
	}

	// XML
	if bytes.HasPrefix(data, []byte("<?xml")) {
		return FormatXML, nil
	}

	// JSON
	trimmed := bytes.TrimSpace(data[:min(len(data), 1024)])
	if (bytes.HasPrefix(trimmed, []byte("{")) && bytes.HasSuffix(trimmed, []byte("}"))) ||
		(bytes.HasPrefix(trimmed, []byte("[")) && bytes.HasSuffix(trimmed, []byte("]"))) {
		return FormatJSON, nil
	}

	return FormatTXT, nil
}

func (d *DefaultContentDetector) detectTextFormat(data []byte) (ContentFormat, error) {
	sample := data
	if len(data) > 1024 {
		sample = data[:1024]
	}

	// Check for Markdown patterns
	if d.isMarkdown(sample) {
		return FormatMD, nil
	}

	// Check for CSV patterns
	if d.isCSV(sample) {
		return FormatCSV, nil
	}

	return FormatTXT, nil
}

func (d *DefaultContentDetector) isTextContent(data []byte) bool {
	if len(data) == 0 {
		return true
	}

	sample := data
	if len(data) > 512 {
		sample = data[:512]
	}

	// Check for null bytes (common in binary files)
	nullCount := 0
	for _, b := range sample {
		if b == 0 {
			nullCount++
		}
	}

	// If more than 1% null bytes, likely binary
	return float64(nullCount)/float64(len(sample)) < 0.01
}

func (d *DefaultContentDetector) isMarkdown(data []byte) bool {
	content := string(data)
	
	// Look for common Markdown patterns
	patterns := []string{
		"# ", "## ", "### ",  // Headers
		"* ", "- ", "+ ",     // Lists
		"```", "~~",          // Code blocks, strikethrough
		"[", "](", "![",      // Links and images
	}

	count := 0
	for _, pattern := range patterns {
		if strings.Contains(content, pattern) {
			count++
		}
	}

	return count >= 2 // If we find at least 2 Markdown patterns
}

func (d *DefaultContentDetector) isCSV(data []byte) bool {
	content := string(data)
	lines := strings.Split(content, "\n")
	
	if len(lines) < 2 {
		return false
	}

	// Check if first few lines have consistent comma count
	firstLineCommas := strings.Count(lines[0], ",")
	if firstLineCommas == 0 {
		return false
	}

	consistentLines := 0
	for i := 1; i < min(len(lines), 5); i++ {
		if strings.Count(lines[i], ",") == firstLineCommas {
			consistentLines++
		}
	}

	return consistentLines >= 2
}

func (d *DefaultContentDetector) isValidFormatForType(format ContentFormat, mediaType MediaType) bool {
	validFormats := map[MediaType][]ContentFormat{
		MediaTypeImage: {
			FormatJPEG, FormatPNG, FormatGIF, FormatWEBP, FormatBMP, FormatSVG,
		},
		MediaTypeAudio: {
			FormatMP3, FormatWAV, FormatFLAC, FormatAAC, FormatOGG, FormatM4A,
		},
		MediaTypeVideo: {
			FormatMP4, FormatAVI, FormatMOV, FormatWMV, FormatFLV, FormatMKV, FormatWEBM,
		},
		MediaTypeDocument: {
			FormatPDF, FormatDOCX, FormatTXT, FormatMD, FormatHTML, FormatXML, FormatJSON, FormatCSV,
		},
		MediaTypeText: {
			FormatTXT, FormatMD, FormatHTML, FormatXML, FormatJSON, FormatCSV,
		},
	}

	formats, exists := validFormats[mediaType]
	if !exists {
		return false
	}

	for _, validFormat := range formats {
		if validFormat == format {
			return true
		}
	}

	return false
}

func (d *DefaultContentDetector) getMediaTypeFromMime(mimeType string) MediaType {
	switch {
	case strings.HasPrefix(mimeType, "image/"):
		return MediaTypeImage
	case strings.HasPrefix(mimeType, "audio/"):
		return MediaTypeAudio
	case strings.HasPrefix(mimeType, "video/"):
		return MediaTypeVideo
	case strings.HasPrefix(mimeType, "text/"):
		return MediaTypeText
	case mimeType == "application/pdf":
		return MediaTypeDocument
	case strings.Contains(mimeType, "json"):
		return MediaTypeDocument
	case strings.Contains(mimeType, "xml"):
		return MediaTypeDocument
	default:
		return MediaTypeDocument
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

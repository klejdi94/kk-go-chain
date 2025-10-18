package multimodal

import (
	"context"
	"testing"
)

func TestDefaultContentDetector(t *testing.T) {
	detector := NewDefaultContentDetector()

	if detector == nil {
		t.Fatal("Expected detector to be non-nil")
	}
	if detector.maxSampleSize != 512 {
		t.Errorf("Expected max sample size 512, got %d", detector.maxSampleSize)
	}
}

func TestDetectType(t *testing.T) {
	detector := NewDefaultContentDetector()
	ctx := context.Background()

	tests := []struct {
		name     string
		data     []byte
		expected MediaType
		hasError bool
	}{
		{
			name:     "empty data",
			data:     []byte{},
			expected: "",
			hasError: true,
		},
		{
			name:     "JPEG image",
			data:     []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 0x4A, 0x46, 0x49, 0x46},
			expected: MediaTypeImage,
			hasError: false,
		},
		{
			name:     "PNG image",
			data:     []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A},
			expected: MediaTypeImage,
			hasError: false,
		},
		{
			name:     "PDF document",
			data:     []byte("%PDF-1.4\n"),
			expected: MediaTypeDocument,
			hasError: false,
		},
		{
			name:     "plain text",
			data:     []byte("Hello, world! This is plain text."),
			expected: MediaTypeText,
			hasError: false,
		},
		{
			name:     "JSON document",
			data:     []byte(`{"key": "value", "number": 42}`),
			expected: MediaTypeText, // JSON is detected as text by http.DetectContentType
			hasError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mediaType, err := detector.DetectType(ctx, tt.data)

			if tt.hasError {
				if err == nil {
					t.Error("Expected error but got none")
				}
				return
			}

			if err != nil {
				t.Errorf("Unexpected error: %v", err)
				return
			}

			if mediaType != tt.expected {
				t.Errorf("Expected media type %s, got %s", tt.expected, mediaType)
			}
		})
	}
}

func TestDetectImageFormat(t *testing.T) {
	detector := NewDefaultContentDetector()
	ctx := context.Background()

	tests := []struct {
		name     string
		data     []byte
		expected ContentFormat
		hasError bool
	}{
		{
			name:     "JPEG format",
			data:     []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 0x4A, 0x46, 0x49, 0x46},
			expected: FormatJPEG,
			hasError: false,
		},
		{
			name:     "PNG format",
			data:     []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A},
			expected: FormatPNG,
			hasError: false,
		},
		{
			name:     "GIF87a format",
			data:     []byte("GIF87a\x00\x00\x00\x00"),
			expected: FormatGIF,
			hasError: false,
		},
		{
			name:     "GIF89a format",
			data:     []byte("GIF89a\x00\x00\x00\x00"),
			expected: FormatGIF,
			hasError: false,
		},
		{
			name:     "WebP format",
			data:     []byte("RIFF\x00\x00\x00\x00WEBP"),
			expected: FormatWEBP,
			hasError: false,
		},
		{
			name:     "BMP format",
			data:     []byte("BM\x00\x00\x00\x00\x00\x00"),
			expected: FormatBMP,
			hasError: false,
		},
		{
			name:     "SVG format",
			data:     []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg">`),
			expected: FormatSVG,
			hasError: false,
		},
		{
			name:     "insufficient data",
			data:     []byte{0xFF},
			expected: "",
			hasError: true,
		},
		{
			name:     "unknown format",
			data:     []byte{0x00, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09},
			expected: "",
			hasError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			format, err := detector.DetectFormat(ctx, tt.data, MediaTypeImage)

			if tt.hasError {
				if err == nil {
					t.Error("Expected error but got none")
				}
				return
			}

			if err != nil {
				t.Errorf("Unexpected error: %v", err)
				return
			}

			if format != tt.expected {
				t.Errorf("Expected format %s, got %s", tt.expected, format)
			}
		})
	}
}

func TestDetectAudioFormat(t *testing.T) {
	detector := NewDefaultContentDetector()
	ctx := context.Background()

	tests := []struct {
		name     string
		data     []byte
		expected ContentFormat
		hasError bool
	}{
		{
			name:     "MP3 with ID3",
			data:     []byte("ID3\x03\x00\x00\x00\x00\x00\x00\x00\x00\x00"),
			expected: FormatMP3,
			hasError: false,
		},
		{
			name:     "MP3 without ID3",
			data:     []byte{0xFF, 0xFB, 0x90, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00},
			expected: FormatMP3,
			hasError: false,
		},
		{
			name:     "WAV format",
			data:     []byte("RIFF\x00\x00\x00\x00WAVE"),
			expected: FormatWAV,
			hasError: false,
		},
		{
			name:     "FLAC format",
			data:     []byte("fLaC\x00\x00\x00\x00\x00\x00\x00\x00"),
			expected: FormatFLAC,
			hasError: false,
		},
		{
			name:     "OGG format",
			data:     []byte("OggS\x00\x00\x00\x00\x00\x00\x00\x00"),
			expected: FormatOGG,
			hasError: false,
		},
		{
			name:     "insufficient data",
			data:     []byte{0xFF},
			expected: "",
			hasError: true,
		},
		{
			name:     "unknown format",
			data:     []byte{0x00, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0A, 0x0B},
			expected: "",
			hasError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			format, err := detector.DetectFormat(ctx, tt.data, MediaTypeAudio)

			if tt.hasError {
				if err == nil {
					t.Error("Expected error but got none")
				}
				return
			}

			if err != nil {
				t.Errorf("Unexpected error: %v", err)
				return
			}

			if format != tt.expected {
				t.Errorf("Expected format %s, got %s", tt.expected, format)
			}
		})
	}
}

func TestDetectDocumentFormat(t *testing.T) {
	detector := NewDefaultContentDetector()
	ctx := context.Background()

	tests := []struct {
		name     string
		data     []byte
		expected ContentFormat
		hasError bool
	}{
		{
			name:     "PDF format",
			data:     []byte("%PDF-1.4"),
			expected: FormatPDF,
			hasError: false,
		},
		{
			name:     "DOCX format (ZIP)",
			data:     []byte("PK\x03\x04"),
			expected: FormatDOCX,
			hasError: false,
		},
		{
			name:     "HTML format",
			data:     []byte("<html><head><title>Test</title></head></html>"),
			expected: FormatHTML,
			hasError: false,
		},
		{
			name:     "HTML with DOCTYPE",
			data:     []byte("<!DOCTYPE html><html></html>"),
			expected: FormatHTML,
			hasError: false,
		},
		{
			name:     "XML format",
			data:     []byte("<?xml version=\"1.0\"?><root></root>"),
			expected: FormatXML,
			hasError: false,
		},
		{
			name:     "JSON object",
			data:     []byte(`{"key": "value"}`),
			expected: FormatJSON,
			hasError: false,
		},
		{
			name:     "JSON array",
			data:     []byte(`[{"key": "value"}]`),
			expected: FormatJSON,
			hasError: false,
		},
		{
			name:     "plain text",
			data:     []byte("This is plain text content."),
			expected: FormatTXT,
			hasError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			format, err := detector.DetectFormat(ctx, tt.data, MediaTypeDocument)

			if tt.hasError {
				if err == nil {
					t.Error("Expected error but got none")
				}
				return
			}

			if err != nil {
				t.Errorf("Unexpected error: %v", err)
				return
			}

			if format != tt.expected {
				t.Errorf("Expected format %s, got %s", tt.expected, format)
			}
		})
	}
}

func TestDetectTextFormat(t *testing.T) {
	detector := NewDefaultContentDetector()
	ctx := context.Background()

	tests := []struct {
		name     string
		data     []byte
		expected ContentFormat
		hasError bool
	}{
		{
			name:     "Markdown format",
			data:     []byte("# Header\n\n* List item\n* Another item\n\n```code```"),
			expected: FormatMD,
			hasError: false,
		},
		{
			name:     "CSV format",
			data:     []byte("name,age,city\nJohn,30,NYC\nJane,25,LA"),
			expected: FormatCSV,
			hasError: false,
		},
		{
			name:     "plain text",
			data:     []byte("This is just plain text without special formatting."),
			expected: FormatTXT,
			hasError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			format, err := detector.DetectFormat(ctx, tt.data, MediaTypeText)

			if tt.hasError {
				if err == nil {
					t.Error("Expected error but got none")
				}
				return
			}

			if err != nil {
				t.Errorf("Unexpected error: %v", err)
				return
			}

			if format != tt.expected {
				t.Errorf("Expected format %s, got %s", tt.expected, format)
			}
		})
	}
}

func TestDetectMimeType(t *testing.T) {
	detector := NewDefaultContentDetector()
	ctx := context.Background()

	tests := []struct {
		name     string
		data     []byte
		expected string
		hasError bool
	}{
		{
			name:     "JPEG image",
			data:     []byte{0xFF, 0xD8, 0xFF},
			expected: "image/jpeg",
			hasError: false,
		},
		{
			name:     "PNG image",
			data:     []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A},
			expected: "image/png",
			hasError: false,
		},
		{
			name:     "plain text",
			data:     []byte("Hello, world!"),
			expected: "text/plain; charset=utf-8",
			hasError: false,
		},
		{
			name:     "empty data",
			data:     []byte{},
			expected: "",
			hasError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mimeType, err := detector.DetectMimeType(ctx, tt.data)

			if tt.hasError {
				if err == nil {
					t.Error("Expected error but got none")
				}
				return
			}

			if err != nil {
				t.Errorf("Unexpected error: %v", err)
				return
			}

			if mimeType != tt.expected {
				t.Errorf("Expected MIME type %s, got %s", tt.expected, mimeType)
			}
		})
	}
}

func TestValidateContent(t *testing.T) {
	detector := NewDefaultContentDetector()
	ctx := context.Background()

	t.Run("valid content", func(t *testing.T) {
		content := &MediaContent{
			Type:     MediaTypeImage,
			Format:   FormatJPEG,
			Data:     []byte("fake image data"),
			MimeType: "image/jpeg",
		}

		err := detector.ValidateContent(ctx, content)
		if err != nil {
			t.Errorf("Expected no error, got %v", err)
		}
	})

	t.Run("nil content", func(t *testing.T) {
		err := detector.ValidateContent(ctx, nil)
		if err == nil {
			t.Error("Expected error for nil content")
		}
	})

	t.Run("no content data", func(t *testing.T) {
		content := &MediaContent{
			Type:   MediaTypeImage,
			Format: FormatJPEG,
		}

		err := detector.ValidateContent(ctx, content)
		if err == nil {
			t.Error("Expected error for content with no data")
		}
	})

	t.Run("invalid format for type", func(t *testing.T) {
		content := &MediaContent{
			Type:   MediaTypeImage,
			Format: FormatMP3, // Audio format for image type
			Data:   []byte("fake data"),
		}

		err := detector.ValidateContent(ctx, content)
		if err == nil {
			t.Error("Expected error for invalid format/type combination")
		}
	})

	t.Run("mismatched MIME type", func(t *testing.T) {
		content := &MediaContent{
			Type:     MediaTypeImage,
			Format:   FormatJPEG,
			Data:     []byte("fake data"),
			MimeType: "audio/mp3", // Audio MIME type for image
		}

		err := detector.ValidateContent(ctx, content)
		if err == nil {
			t.Error("Expected error for mismatched MIME type")
		}
	})
}

func TestIsTextContent(t *testing.T) {
	detector := NewDefaultContentDetector()

	tests := []struct {
		name     string
		data     []byte
		expected bool
	}{
		{
			name:     "empty data",
			data:     []byte{},
			expected: true,
		},
		{
			name:     "plain text",
			data:     []byte("Hello, world!"),
			expected: true,
		},
		{
			name:     "text with newlines",
			data:     []byte("Line 1\nLine 2\nLine 3"),
			expected: true,
		},
		{
			name:     "binary data with many nulls",
			data:     []byte{0x00, 0x00, 0x00, 0x00, 0x00, 0x01, 0x02, 0x03},
			expected: false,
		},
		{
			name:     "mixed content with few nulls",
			data:     []byte("Hello\x00World"),
			expected: false, // 1 null in 11 chars = ~9% which is > 1%
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := detector.isTextContent(tt.data)
			if result != tt.expected {
				t.Errorf("Expected %v, got %v", tt.expected, result)
			}
		})
	}
}

func TestIsMarkdown(t *testing.T) {
	detector := NewDefaultContentDetector()

	tests := []struct {
		name     string
		data     []byte
		expected bool
	}{
		{
			name:     "markdown with headers and lists",
			data:     []byte("# Header\n\n* List item\n* Another item"),
			expected: true,
		},
		{
			name:     "markdown with code blocks",
			data:     []byte("Some text\n\n```javascript\nconsole.log('hello');\n```\n\n* List item"),
			expected: true, // Need at least 2 patterns
		},
		{
			name:     "markdown with links",
			data:     []byte("Check out [this link](https://example.com) and ![image](img.png)"),
			expected: true,
		},
		{
			name:     "plain text",
			data:     []byte("This is just plain text without markdown."),
			expected: false,
		},
		{
			name:     "single markdown element",
			data:     []byte("# Just a header"),
			expected: false, // Need at least 2 patterns
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := detector.isMarkdown(tt.data)
			if result != tt.expected {
				t.Errorf("Expected %v, got %v", tt.expected, result)
			}
		})
	}
}

func TestIsCSV(t *testing.T) {
	detector := NewDefaultContentDetector()

	tests := []struct {
		name     string
		data     []byte
		expected bool
	}{
		{
			name:     "valid CSV",
			data:     []byte("name,age,city\nJohn,30,NYC\nJane,25,LA"),
			expected: true,
		},
		{
			name:     "CSV with quotes",
			data:     []byte("name,description\n\"John Doe\",\"A person\"\n\"Jane Smith\",\"Another person\""),
			expected: true,
		},
		{
			name:     "single line",
			data:     []byte("name,age,city"),
			expected: false,
		},
		{
			name:     "no commas",
			data:     []byte("name age city\nJohn 30 NYC"),
			expected: false,
		},
		{
			name:     "inconsistent columns",
			data:     []byte("name,age,city\nJohn,30\nJane,25,LA,Extra"),
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := detector.isCSV(tt.data)
			if result != tt.expected {
				t.Errorf("Expected %v, got %v", tt.expected, result)
			}
		})
	}
}

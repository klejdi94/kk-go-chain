package multimodal

import (
	"context"
	"io"
	"time"
)

type MediaType string

const (
	MediaTypeImage    MediaType = "image"
	MediaTypeAudio    MediaType = "audio"
	MediaTypeVideo    MediaType = "video"
	MediaTypeDocument MediaType = "document"
	MediaTypeText     MediaType = "text"
)

type ContentFormat string

const (
	FormatJPEG ContentFormat = "jpeg"
	FormatPNG  ContentFormat = "png"
	FormatGIF  ContentFormat = "gif"
	FormatWEBP ContentFormat = "webp"
	FormatBMP  ContentFormat = "bmp"
	FormatSVG  ContentFormat = "svg"
)

const (
	FormatMP3  ContentFormat = "mp3"
	FormatWAV  ContentFormat = "wav"
	FormatFLAC ContentFormat = "flac"
	FormatAAC  ContentFormat = "aac"
	FormatOGG  ContentFormat = "ogg"
	FormatM4A  ContentFormat = "m4a"
)

const (
	FormatMP4  ContentFormat = "mp4"
	FormatAVI  ContentFormat = "avi"
	FormatMOV  ContentFormat = "mov"
	FormatWMV  ContentFormat = "wmv"
	FormatFLV  ContentFormat = "flv"
	FormatMKV  ContentFormat = "mkv"
	FormatWEBM ContentFormat = "webm"
)

const (
	FormatPDF  ContentFormat = "pdf"
	FormatDOCX ContentFormat = "docx"
	FormatTXT  ContentFormat = "txt"
	FormatMD   ContentFormat = "markdown"
	FormatHTML ContentFormat = "html"
	FormatXML  ContentFormat = "xml"
	FormatJSON ContentFormat = "json"
	FormatCSV  ContentFormat = "csv"
)

type MediaContent struct {
	ID          string                 `json:"id"`
	Type        MediaType              `json:"type"`
	Format      ContentFormat          `json:"format"`
	Data        []byte                 `json:"data,omitempty"`
	URL         string                 `json:"url,omitempty"`
	Reader      io.Reader              `json:"-"`
	Size        int64                  `json:"size"`
	MimeType    string                 `json:"mime_type"`
	Filename    string                 `json:"filename,omitempty"`
	Description string                 `json:"description,omitempty"`
	Metadata    map[string]interface{} `json:"metadata,omitempty"`
	CreatedAt   time.Time              `json:"created_at"`
}

type ProcessingOptions struct {
	MaxSize        int64                 `json:"max_size"`
	AllowedFormats []ContentFormat       `json:"allowed_formats"`
	Quality        int                   `json:"quality,omitempty"`
	Resize         *ResizeOptions        `json:"resize,omitempty"`
	Extract        *ExtractionOptions    `json:"extract,omitempty"`
	Transcription  *TranscriptionOptions `json:"transcription,omitempty"`
	OCR            *OCROptions           `json:"ocr,omitempty"`
	Validation     *ValidationOptions    `json:"validation,omitempty"`
}

type ResizeOptions struct {
	Width     int  `json:"width"`
	Height    int  `json:"height"`
	KeepRatio bool `json:"keep_ratio"`
}

type ExtractionOptions struct {
	ExtractText   bool `json:"extract_text"`
	ExtractImages bool `json:"extract_images"`
	ExtractAudio  bool `json:"extract_audio"`
	ExtractMeta   bool `json:"extract_metadata"`
}

type TranscriptionOptions struct {
	Language    string  `json:"language,omitempty"`
	Model       string  `json:"model,omitempty"`
	Temperature float64 `json:"temperature,omitempty"`
	Timestamps  bool    `json:"timestamps"`
}

type OCROptions struct {
	Language   string  `json:"language,omitempty"`
	Engine     string  `json:"engine,omitempty"`
	Confidence float64 `json:"confidence,omitempty"`
}

type ValidationOptions struct {
	CheckMalware     bool     `json:"check_malware"`
	AllowedMimeTypes []string `json:"allowed_mime_types"`
	MaxDimensions    *struct {
		Width  int `json:"width"`
		Height int `json:"height"`
	} `json:"max_dimensions,omitempty"`
	MaxDuration time.Duration `json:"max_duration,omitempty"`
}

type ProcessingResult struct {
	Content       *MediaContent          `json:"content"`
	ExtractedText string                 `json:"extracted_text,omitempty"`
	Transcription string                 `json:"transcription,omitempty"`
	OCRText       string                 `json:"ocr_text,omitempty"`
	Metadata      map[string]interface{} `json:"metadata"`
	Thumbnails    []*MediaContent        `json:"thumbnails,omitempty"`
	Warnings      []string               `json:"warnings,omitempty"`
	ProcessedAt   time.Time              `json:"processed_at"`
	Duration      time.Duration          `json:"duration"`
}

type MultiModalMessage struct {
	ID        string                 `json:"id"`
	Role      string                 `json:"role"` // "user", "assistant", "system"
	Text      string                 `json:"text,omitempty"`
	Contents  []*MediaContent        `json:"contents,omitempty"`
	Timestamp time.Time              `json:"timestamp"`
	Metadata  map[string]interface{} `json:"metadata,omitempty"`
}

type Processor interface {
	// Process processes media content with given options
	Process(ctx context.Context, content *MediaContent, opts *ProcessingOptions) (*ProcessingResult, error)

	// ProcessBatch processes multiple media contents
	ProcessBatch(ctx context.Context, contents []*MediaContent, opts *ProcessingOptions) ([]*ProcessingResult, error)

	// ValidateContent validates media content
	ValidateContent(ctx context.Context, content *MediaContent, opts *ValidationOptions) error

	// GetSupportedFormats returns supported formats for a media type
	GetSupportedFormats(mediaType MediaType) []ContentFormat

	// GetProcessorInfo returns information about the processor
	GetProcessorInfo() ProcessorInfo
}

type ProcessorInfo struct {
	Name             string                        `json:"name"`
	Version          string                        `json:"version"`
	SupportedTypes   []MediaType                   `json:"supported_types"`
	SupportedFormats map[MediaType][]ContentFormat `json:"supported_formats"`
	MaxFileSize      int64                         `json:"max_file_size"`
	Features         []string                      `json:"features"`
}

type ContentDetector interface {
	// DetectType detects media type from content
	DetectType(ctx context.Context, data []byte) (MediaType, error)

	// DetectFormat detects format from content
	DetectFormat(ctx context.Context, data []byte, mediaType MediaType) (ContentFormat, error)

	// DetectMimeType detects MIME type from content
	DetectMimeType(ctx context.Context, data []byte) (string, error)

	// ValidateContent validates content integrity
	ValidateContent(ctx context.Context, content *MediaContent) error
}

type Converter interface {
	// Convert converts media from one format to another
	Convert(ctx context.Context, content *MediaContent, targetFormat ContentFormat, opts *ProcessingOptions) (*MediaContent, error)

	// ConvertBatch converts multiple media contents
	ConvertBatch(ctx context.Context, contents []*MediaContent, targetFormat ContentFormat, opts *ProcessingOptions) ([]*MediaContent, error)

	// GetSupportedConversions returns supported conversion paths
	GetSupportedConversions() map[ContentFormat][]ContentFormat
}

type Storage interface {
	// Store stores media content and returns a reference
	Store(ctx context.Context, content *MediaContent) (string, error)

	// Retrieve retrieves media content by reference
	Retrieve(ctx context.Context, reference string) (*MediaContent, error)

	// Delete deletes media content by reference
	Delete(ctx context.Context, reference string) error

	// List lists stored media content with pagination
	List(ctx context.Context, mediaType MediaType, offset, limit int) ([]*MediaContent, error)

	// GetStorageInfo returns storage information
	GetStorageInfo() StorageInfo
}

type StorageInfo struct {
	Type           string `json:"type"`
	TotalSpace     int64  `json:"total_space"`
	UsedSpace      int64  `json:"used_space"`
	AvailableSpace int64  `json:"available_space"`
	MaxFileSize    int64  `json:"max_file_size"`
}

type MultiModalLLM interface {
	// GenerateFromMultiModal generates response from multi-modal input
	GenerateFromMultiModal(ctx context.Context, messages []*MultiModalMessage, opts ...MultiModalOption) (*MultiModalResponse, error)

	// StreamFromMultiModal streams response from multi-modal input
	StreamFromMultiModal(ctx context.Context, messages []*MultiModalMessage, opts ...MultiModalOption) (<-chan *MultiModalToken, error)

	// GetMultiModalCapabilities returns supported multi-modal capabilities
	GetMultiModalCapabilities() MultiModalCapabilities
}

type MultiModalResponse struct {
	Text         string                 `json:"text"`
	Contents     []*MediaContent        `json:"contents,omitempty"`
	TokensUsed   TokenUsage             `json:"tokens_used"`
	Model        string                 `json:"model"`
	Provider     string                 `json:"provider"`
	Duration     time.Duration          `json:"duration"`
	FinishReason string                 `json:"finish_reason"`
	Metadata     map[string]interface{} `json:"metadata,omitempty"`
}

type MultiModalToken struct {
	Text         string                 `json:"text,omitempty"`
	Content      *MediaContent          `json:"content,omitempty"`
	IsComplete   bool                   `json:"is_complete"`
	TokenIndex   int                    `json:"token_index"`
	FinishReason string                 `json:"finish_reason,omitempty"`
	Metadata     map[string]interface{} `json:"metadata,omitempty"`
}

type TokenUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
	ImageTokens      int `json:"image_tokens,omitempty"`
	AudioTokens      int `json:"audio_tokens,omitempty"`
	VideoTokens      int `json:"video_tokens,omitempty"`
}

type MultiModalCapabilities struct {
	SupportedInputTypes  []MediaType                   `json:"supported_input_types"`
	SupportedOutputTypes []MediaType                   `json:"supported_output_types"`
	MaxInputSize         int64                         `json:"max_input_size"`
	MaxOutputSize        int64                         `json:"max_output_size"`
	SupportedFormats     map[MediaType][]ContentFormat `json:"supported_formats"`
	Features             []string                      `json:"features"`
}

type MultiModalOption func(*MultiModalCallOptions)

type MultiModalCallOptions struct {
	Temperature    *float64               `json:"temperature,omitempty"`
	MaxTokens      *int                   `json:"max_tokens,omitempty"`
	TopP           *float64               `json:"top_p,omitempty"`
	Model          string                 `json:"model,omitempty"`
	SystemPrompt   string                 `json:"system_prompt,omitempty"`
	ProcessingOpts *ProcessingOptions     `json:"processing_options,omitempty"`
	OutputFormat   *OutputFormatOptions   `json:"output_format,omitempty"`
	Metadata       map[string]interface{} `json:"metadata,omitempty"`
}

type OutputFormatOptions struct {
	IncludeText   bool          `json:"include_text"`
	IncludeImages bool          `json:"include_images"`
	IncludeAudio  bool          `json:"include_audio"`
	ImageFormat   ContentFormat `json:"image_format,omitempty"`
	AudioFormat   ContentFormat `json:"audio_format,omitempty"`
	Quality       int           `json:"quality,omitempty"`
}

func WithMultiModalTemperature(temp float64) MultiModalOption {
	return func(opts *MultiModalCallOptions) {
		opts.Temperature = &temp
	}
}

func WithMultiModalMaxTokens(tokens int) MultiModalOption {
	return func(opts *MultiModalCallOptions) {
		opts.MaxTokens = &tokens
	}
}

func WithMultiModalModel(model string) MultiModalOption {
	return func(opts *MultiModalCallOptions) {
		opts.Model = model
	}
}

func WithProcessingOptions(procOpts *ProcessingOptions) MultiModalOption {
	return func(opts *MultiModalCallOptions) {
		opts.ProcessingOpts = procOpts
	}
}

func WithOutputFormat(outputOpts *OutputFormatOptions) MultiModalOption {
	return func(opts *MultiModalCallOptions) {
		opts.OutputFormat = outputOpts
	}
}

func WithMultiModalMetadata(metadata map[string]interface{}) MultiModalOption {
	return func(opts *MultiModalCallOptions) {
		opts.Metadata = metadata
	}
}

func ApplyMultiModalOptions(opts ...MultiModalOption) *MultiModalCallOptions {
	callOpts := &MultiModalCallOptions{}
	for _, opt := range opts {
		opt(callOpts)
	}
	return callOpts
}

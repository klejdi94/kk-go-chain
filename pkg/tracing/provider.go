package tracing

import (
	"context"
	"fmt"
	"log"
	"math/rand"
	"sync"
	"time"
)

type Config struct {
	ServiceName    string
	ServiceVersion string
	Environment    string
	Endpoint       string
	Headers        map[string]string
	SampleRate     float64
	BatchTimeout   time.Duration
	MaxBatchSize   int
	Enabled        bool
}

func DefaultConfig() Config {
	return Config{
		ServiceName:    "kk-go-chain",
		ServiceVersion: "1.0.0",
		Environment:    "development",
		SampleRate:     1.0,
		BatchTimeout:   5 * time.Second,
		MaxBatchSize:   512,
		Enabled:        true,
	}
}

type InMemoryProvider struct {
	config Config
	spans  []SpanData
	mu     sync.RWMutex
}

type SpanData struct {
	TraceID    string
	SpanID     string
	ParentID   string
	Name       string
	Kind       SpanKind
	StartTime  time.Time
	EndTime    time.Time
	Status     SpanStatus
	StatusDesc string
	Attributes []Attribute
	Events     []Event
	Error      error
}

func NewInMemoryProvider(config Config) *InMemoryProvider {
	return &InMemoryProvider{
		config: config,
		spans:  make([]SpanData, 0),
	}
}

func (p *InMemoryProvider) Tracer(name string, opts ...TracerOption) Tracer {
	config := &TracerConfig{}
	for _, opt := range opts {
		opt(config)
	}

	return &inMemoryTracer{
		provider: p,
		name:     name,
		config:   *config,
	}
}

func (p *InMemoryProvider) Shutdown(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	log.Printf("Shutting down tracer provider with %d spans", len(p.spans))
	return nil
}

func (p *InMemoryProvider) GetSpans() []SpanData {
	p.mu.RLock()
	defer p.mu.RUnlock()

	spans := make([]SpanData, len(p.spans))
	copy(spans, p.spans)
	return spans
}

func (p *InMemoryProvider) addSpan(span SpanData) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.spans = append(p.spans, span)

	if len(p.spans) > p.config.MaxBatchSize*2 {
		p.spans = p.spans[len(p.spans)-p.config.MaxBatchSize:]
	}
}

type inMemoryTracer struct {
	provider *InMemoryProvider
	name     string
	config   TracerConfig
}

func (t *inMemoryTracer) Start(ctx context.Context, name string, opts ...SpanOption) (context.Context, Span) {
	if !t.provider.config.Enabled {
		return ctx, &noopSpan{}
	}

	config := &SpanConfig{
		Kind:      SpanKindInternal,
		Timestamp: time.Now(),
	}

	for _, opt := range opts {
		opt(config)
	}

	span := &inMemorySpan{
		provider:   t.provider,
		name:       name,
		kind:       config.Kind,
		startTime:  config.Timestamp,
		attributes: config.Attributes,
		events:     make([]Event, 0),
		traceID:    generateTraceID(),
		spanID:     generateSpanID(),
	}

	if parentSpan := SpanFromContext(ctx); parentSpan != nil {
		if _, isNoop := parentSpan.(*noopSpan); !isNoop {
			if parent, ok := parentSpan.(*inMemorySpan); ok {
				span.parentID = parent.spanID
				span.traceID = parent.traceID
			}
		}
	}

	newCtx := ContextWithSpan(ctx, span)
	return newCtx, span
}

type inMemorySpan struct {
	provider   *InMemoryProvider
	traceID    string
	spanID     string
	parentID   string
	name       string
	kind       SpanKind
	startTime  time.Time
	endTime    time.Time
	status     SpanStatus
	statusDesc string
	attributes []Attribute
	events     []Event
	error      error
	ended      bool
	mu         sync.Mutex
}

func (s *inMemorySpan) SetName(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.name = name
}

func (s *inMemorySpan) SetStatus(status SpanStatus, description string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status = status
	s.statusDesc = description
}

func (s *inMemorySpan) SetAttributes(attributes ...Attribute) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.attributes = append(s.attributes, attributes...)
}

func (s *inMemorySpan) AddEvent(name string, attributes ...Attribute) {
	s.mu.Lock()
	defer s.mu.Unlock()

	event := Event{
		Name:       name,
		Timestamp:  time.Now(),
		Attributes: attributes,
	}
	s.events = append(s.events, event)
}

func (s *inMemorySpan) RecordError(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.error = err
	s.status = SpanStatusError

	event := Event{
		Name:       "exception",
		Timestamp:  time.Now(),
		Attributes: []Attribute{String("exception.message", err.Error())},
	}
	s.events = append(s.events, event)
}

func (s *inMemorySpan) End() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.ended {
		return
	}

	s.ended = true
	s.endTime = time.Now()

	spanData := SpanData{
		TraceID:    s.traceID,
		SpanID:     s.spanID,
		ParentID:   s.parentID,
		Name:       s.name,
		Kind:       s.kind,
		StartTime:  s.startTime,
		EndTime:    s.endTime,
		Status:     s.status,
		StatusDesc: s.statusDesc,
		Attributes: s.attributes,
		Events:     s.events,
		Error:      s.error,
	}

	s.provider.addSpan(spanData)
}

func (s *inMemorySpan) Context() context.Context {
	return context.Background()
}

func generateTraceID() string {
	return fmt.Sprintf("trace-%d-%d", time.Now().UnixNano(), rand.Int63())
}

func generateSpanID() string {
	return fmt.Sprintf("span-%d-%d", time.Now().UnixNano(), rand.Int63())
}

var globalProvider TracerProvider = NewInMemoryProvider(DefaultConfig())

func SetGlobalTracerProvider(provider TracerProvider) {
	globalProvider = provider
}

func GetGlobalTracerProvider() TracerProvider {
	return globalProvider
}

func GetTracer(name string, opts ...TracerOption) Tracer {
	return globalProvider.Tracer(name, opts...)
}

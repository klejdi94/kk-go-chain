package tracing

import (
	"context"
	"time"
)

type SpanKind int

const (
	SpanKindInternal SpanKind = iota
	SpanKindServer
	SpanKindClient
	SpanKindProducer
	SpanKindConsumer
)

type SpanStatus int

const (
	SpanStatusUnset SpanStatus = iota
	SpanStatusOK
	SpanStatusError
)

type Attribute struct {
	Key   string
	Value interface{}
}

type Event struct {
	Name       string
	Timestamp  time.Time
	Attributes []Attribute
}

type Span interface {
	SetName(name string)
	SetStatus(status SpanStatus, description string)
	SetAttributes(attributes ...Attribute)
	AddEvent(name string, attributes ...Attribute)
	RecordError(err error)
	End()
	Context() context.Context
}

type Tracer interface {
	Start(ctx context.Context, name string, opts ...SpanOption) (context.Context, Span)
}

type TracerProvider interface {
	Tracer(name string, opts ...TracerOption) Tracer
	Shutdown(ctx context.Context) error
}

type SpanOption func(*SpanConfig)

type SpanConfig struct {
	Kind       SpanKind
	Attributes []Attribute
	Timestamp  time.Time
}

type TracerOption func(*TracerConfig)

type TracerConfig struct {
	Version    string
	SchemaURL  string
	Attributes []Attribute
}

func WithSpanKind(kind SpanKind) SpanOption {
	return func(config *SpanConfig) {
		config.Kind = kind
	}
}

func WithAttributes(attributes ...Attribute) SpanOption {
	return func(config *SpanConfig) {
		config.Attributes = append(config.Attributes, attributes...)
	}
}

func WithTimestamp(timestamp time.Time) SpanOption {
	return func(config *SpanConfig) {
		config.Timestamp = timestamp
	}
}

func String(key, value string) Attribute {
	return Attribute{Key: key, Value: value}
}

func Int(key string, value int) Attribute {
	return Attribute{Key: key, Value: value}
}

func Int64(key string, value int64) Attribute {
	return Attribute{Key: key, Value: value}
}

func Float64(key string, value float64) Attribute {
	return Attribute{Key: key, Value: value}
}

func Bool(key string, value bool) Attribute {
	return Attribute{Key: key, Value: value}
}

func SpanFromContext(ctx context.Context) Span {
	if span, ok := ctx.Value(spanContextKey{}).(Span); ok {
		return span
	}
	return &noopSpan{}
}

func ContextWithSpan(ctx context.Context, span Span) context.Context {
	return context.WithValue(ctx, spanContextKey{}, span)
}

type spanContextKey struct{}

type noopSpan struct{}

func (s *noopSpan) SetName(name string)                             {}
func (s *noopSpan) SetStatus(status SpanStatus, description string) {}
func (s *noopSpan) SetAttributes(attributes ...Attribute)           {}
func (s *noopSpan) AddEvent(name string, attributes ...Attribute)   {}
func (s *noopSpan) RecordError(err error)                           {}
func (s *noopSpan) End()                                            {}
func (s *noopSpan) Context() context.Context                        { return context.Background() }

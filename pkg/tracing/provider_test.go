package tracing

import (
	"context"
	"testing"
	"time"
)

func TestDefaultConfig(t *testing.T) {
	config := DefaultConfig()

	if config.ServiceName != "kk-go-chain" {
		t.Errorf("Expected service name 'kk-go-chain', got %s", config.ServiceName)
	}
	if config.ServiceVersion != "1.0.0" {
		t.Errorf("Expected service version '1.0.0', got %s", config.ServiceVersion)
	}
	if config.Environment != "development" {
		t.Errorf("Expected environment 'development', got %s", config.Environment)
	}
	if config.SampleRate != 1.0 {
		t.Errorf("Expected sample rate 1.0, got %f", config.SampleRate)
	}
	if !config.Enabled {
		t.Error("Expected tracing to be enabled by default")
	}
}

func TestInMemoryProvider(t *testing.T) {
	config := DefaultConfig()
	provider := NewInMemoryProvider(config)

	t.Run("tracer creation", func(t *testing.T) {
		tracer := provider.Tracer("test-tracer")
		if tracer == nil {
			t.Fatal("Expected tracer to be non-nil")
		}
	})

	t.Run("span creation and completion", func(t *testing.T) {
		tracer := provider.Tracer("test-tracer")
		ctx := context.Background()

		ctx, span := tracer.Start(ctx, "test-operation")
		if span == nil {
			t.Fatal("Expected span to be non-nil")
		}

		span.SetAttributes(String("test.key", "test.value"))
		span.AddEvent("test.event", String("event.key", "event.value"))
		span.End()

		// Check that span was recorded
		spans := provider.GetSpans()
		if len(spans) != 1 {
			t.Errorf("Expected 1 span, got %d", len(spans))
		}

		spanData := spans[0]
		if spanData.Name != "test-operation" {
			t.Errorf("Expected span name 'test-operation', got %s", spanData.Name)
		}
		if spanData.Status != SpanStatusUnset {
			t.Errorf("Expected span status unset, got %v", spanData.Status)
		}
		if len(spanData.Attributes) != 1 {
			t.Errorf("Expected 1 attribute, got %d", len(spanData.Attributes))
		}
		if len(spanData.Events) != 1 {
			t.Errorf("Expected 1 event, got %d", len(spanData.Events))
		}
	})

	t.Run("span hierarchy", func(t *testing.T) {
		tracer := provider.Tracer("test-tracer")
		ctx := context.Background()

		// Create parent span
		ctx, parentSpan := tracer.Start(ctx, "parent-operation")
		parentSpan.SetAttributes(String("span.type", "parent"))

		// Create child span
		ctx, childSpan := tracer.Start(ctx, "child-operation")
		childSpan.SetAttributes(String("span.type", "child"))

		childSpan.End()
		parentSpan.End()

		spans := provider.GetSpans()
		if len(spans) != 3 { // 2 new spans + 1 from previous test
			t.Errorf("Expected 3 spans total, got %d", len(spans))
		}

		// Find parent and child spans
		var parentData, childData *SpanData
		for i := range spans {
			if spans[i].Name == "parent-operation" {
				parentData = &spans[i]
			}
			if spans[i].Name == "child-operation" {
				childData = &spans[i]
			}
		}

		if parentData == nil {
			t.Fatal("Parent span not found")
		}
		if childData == nil {
			t.Fatal("Child span not found")
		}

		// Child should have parent's trace ID and span ID as parent ID
		if childData.TraceID != parentData.TraceID {
			t.Error("Child span should have same trace ID as parent")
		}
		if childData.ParentID != parentData.SpanID {
			t.Error("Child span should have parent's span ID as parent ID")
		}
	})

	t.Run("span with error", func(t *testing.T) {
		tracer := provider.Tracer("test-tracer")
		ctx := context.Background()

		ctx, span := tracer.Start(ctx, "error-operation")
		span.RecordError(context.DeadlineExceeded)
		span.SetStatus(SpanStatusError, "Operation failed")
		span.End()

		spans := provider.GetSpans()
		var errorSpan *SpanData
		for i := range spans {
			if spans[i].Name == "error-operation" {
				errorSpan = &spans[i]
				break
			}
		}

		if errorSpan == nil {
			t.Fatal("Error span not found")
		}

		if errorSpan.Status != SpanStatusError {
			t.Errorf("Expected span status error, got %v", errorSpan.Status)
		}
		if errorSpan.StatusDesc != "Operation failed" {
			t.Errorf("Expected status description 'Operation failed', got %s", errorSpan.StatusDesc)
		}
		if errorSpan.Error == nil {
			t.Error("Expected error to be recorded")
		}

		// Should have exception event
		hasExceptionEvent := false
		for _, event := range errorSpan.Events {
			if event.Name == "exception" {
				hasExceptionEvent = true
				break
			}
		}
		if !hasExceptionEvent {
			t.Error("Expected exception event to be recorded")
		}
	})

	t.Run("disabled tracing", func(t *testing.T) {
		disabledConfig := config
		disabledConfig.Enabled = false
		disabledProvider := NewInMemoryProvider(disabledConfig)

		tracer := disabledProvider.Tracer("test-tracer")
		ctx := context.Background()

		ctx, span := tracer.Start(ctx, "disabled-operation")

		// Should return noop span
		if _, ok := span.(*noopSpan); !ok {
			t.Error("Expected noop span when tracing is disabled")
		}
	})

	t.Run("shutdown", func(t *testing.T) {
		err := provider.Shutdown(context.Background())
		if err != nil {
			t.Errorf("Expected no error on shutdown, got %v", err)
		}
	})
}

func TestSpanFromContext(t *testing.T) {
	t.Run("span in context", func(t *testing.T) {
		provider := NewInMemoryProvider(DefaultConfig())
		tracer := provider.Tracer("test-tracer")
		ctx := context.Background()

		ctx, originalSpan := tracer.Start(ctx, "test-operation")
		retrievedSpan := SpanFromContext(ctx)

		if retrievedSpan != originalSpan {
			t.Error("Retrieved span should match original span")
		}

		originalSpan.End()
	})

	t.Run("no span in context", func(t *testing.T) {
		ctx := context.Background()
		span := SpanFromContext(ctx)

		if _, ok := span.(*noopSpan); !ok {
			t.Error("Expected noop span when no span in context")
		}
	})
}

func TestContextWithSpan(t *testing.T) {
	provider := NewInMemoryProvider(DefaultConfig())
	tracer := provider.Tracer("test-tracer")
	ctx := context.Background()

	_, span := tracer.Start(ctx, "test-operation")
	newCtx := ContextWithSpan(ctx, span)

	retrievedSpan := SpanFromContext(newCtx)
	if retrievedSpan != span {
		t.Error("Retrieved span should match the span added to context")
	}

	span.End()
}

func TestNoopSpan(t *testing.T) {
	span := &noopSpan{}

	// These should not panic
	span.SetName("test")
	span.SetStatus(SpanStatusOK, "test")
	span.SetAttributes(String("key", "value"))
	span.AddEvent("test", String("key", "value"))
	span.RecordError(context.DeadlineExceeded)
	span.End()

	ctx := span.Context()
	if ctx != context.Background() {
		t.Error("Noop span should return background context")
	}
}

func TestGenerateIDs(t *testing.T) {
	traceID1 := generateTraceID()
	traceID2 := generateTraceID()

	if traceID1 == traceID2 {
		t.Error("Generated trace IDs should be unique")
	}

	spanID1 := generateSpanID()
	spanID2 := generateSpanID()

	if spanID1 == spanID2 {
		t.Error("Generated span IDs should be unique")
	}
}

func TestGlobalTracerProvider(t *testing.T) {
	originalProvider := GetGlobalTracerProvider()

	config := DefaultConfig()
	newProvider := NewInMemoryProvider(config)

	SetGlobalTracerProvider(newProvider)

	retrievedProvider := GetGlobalTracerProvider()
	if retrievedProvider != newProvider {
		t.Error("Global tracer provider should match the set provider")
	}

	tracer := GetTracer("test-tracer")
	if tracer == nil {
		t.Error("Should be able to get tracer from global provider")
	}

	// Restore original provider
	SetGlobalTracerProvider(originalProvider)
}

func TestSpanTiming(t *testing.T) {
	provider := NewInMemoryProvider(DefaultConfig())
	tracer := provider.Tracer("test-tracer")
	ctx := context.Background()

	start := time.Now()
	ctx, span := tracer.Start(ctx, "timed-operation")

	// Simulate some work
	time.Sleep(10 * time.Millisecond)

	span.End()
	end := time.Now()

	spans := provider.GetSpans()
	var timedSpan *SpanData
	for i := range spans {
		if spans[i].Name == "timed-operation" {
			timedSpan = &spans[i]
			break
		}
	}

	if timedSpan == nil {
		t.Fatal("Timed span not found")
	}

	if timedSpan.StartTime.Before(start) {
		t.Error("Span start time should be after test start time")
	}
	if timedSpan.EndTime.After(end) {
		t.Error("Span end time should be before test end time")
	}
	if timedSpan.EndTime.Before(timedSpan.StartTime) {
		t.Error("Span end time should be after start time")
	}
}

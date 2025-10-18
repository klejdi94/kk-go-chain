package tracing

import (
	"context"
	"time"
)

const (
	LLMOperationName         = "llm.generate"
	EmbeddingOperationName   = "embedding.generate"
	VectorStoreOperationName = "vectorstore.query"
	ChainOperationName       = "chain.execute"
	ToolOperationName        = "tool.execute"
)

func StartLLMSpan(ctx context.Context, provider, model string) (context.Context, Span) {
	tracer := GetTracer("kk-go-chain/llm")
	ctx, span := tracer.Start(ctx, LLMOperationName,
		WithSpanKind(SpanKindClient),
		WithAttributes(
			String("llm.provider", provider),
			String("llm.model", model),
		),
	)
	return ctx, span
}

func StartEmbeddingSpan(ctx context.Context, provider, model string, textCount int) (context.Context, Span) {
	tracer := GetTracer("kk-go-chain/embedding")
	ctx, span := tracer.Start(ctx, EmbeddingOperationName,
		WithSpanKind(SpanKindClient),
		WithAttributes(
			String("embedding.provider", provider),
			String("embedding.model", model),
			Int("embedding.text_count", textCount),
		),
	)
	return ctx, span
}

func StartVectorStoreSpan(ctx context.Context, provider, operation string) (context.Context, Span) {
	tracer := GetTracer("kk-go-chain/vectorstore")
	ctx, span := tracer.Start(ctx, VectorStoreOperationName,
		WithSpanKind(SpanKindClient),
		WithAttributes(
			String("vectorstore.provider", provider),
			String("vectorstore.operation", operation),
		),
	)
	return ctx, span
}

func StartChainSpan(ctx context.Context, chainType string, stepCount int) (context.Context, Span) {
	tracer := GetTracer("kk-go-chain/chain")
	ctx, span := tracer.Start(ctx, ChainOperationName,
		WithSpanKind(SpanKindInternal),
		WithAttributes(
			String("chain.type", chainType),
			Int("chain.step_count", stepCount),
		),
	)
	return ctx, span
}

func StartToolSpan(ctx context.Context, toolName string) (context.Context, Span) {
	tracer := GetTracer("kk-go-chain/tool")
	ctx, span := tracer.Start(ctx, ToolOperationName,
		WithSpanKind(SpanKindInternal),
		WithAttributes(
			String("tool.name", toolName),
		),
	)
	return ctx, span
}

func RecordLLMTokens(span Span, promptTokens, completionTokens, totalTokens int) {
	span.SetAttributes(
		Int("llm.tokens.prompt", promptTokens),
		Int("llm.tokens.completion", completionTokens),
		Int("llm.tokens.total", totalTokens),
	)
}

func RecordLLMDuration(span Span, duration time.Duration) {
	span.SetAttributes(
		Int64("llm.duration_ms", duration.Milliseconds()),
	)
}

func RecordEmbeddingTokens(span Span, tokensUsed int) {
	span.SetAttributes(
		Int("embedding.tokens_used", tokensUsed),
	)
}

func RecordVectorStoreResults(span Span, resultCount int) {
	span.SetAttributes(
		Int("vectorstore.result_count", resultCount),
	)
}

func RecordChainResult(span Span, success bool, stepResults []bool) {
	span.SetAttributes(
		Bool("chain.success", success),
		Int("chain.completed_steps", countTrue(stepResults)),
	)
}

func RecordToolResult(span Span, success bool, outputSize int) {
	span.SetAttributes(
		Bool("tool.success", success),
		Int("tool.output_size", outputSize),
	)
}

func countTrue(bools []bool) int {
	count := 0
	for _, b := range bools {
		if b {
			count++
		}
	}
	return count
}

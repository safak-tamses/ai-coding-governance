package aigwobservability

import (
	"context"
	"os"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/stdout/stdouttrace"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// OpenTelemetry tracing (master plan §13.3). Tracing wraps a real OTel
// TracerProvider so tool-execution and policy-evaluation spans are emitted to a
// configurable exporter (stdout here; swap for OTLP in deployment without
// changing call sites).
type Tracing struct {
	tp     *sdktrace.TracerProvider
	tracer trace.Tracer
}

// NewTracing builds a TracerProvider from a span processor and installs it as
// the global provider.
func NewTracing(sp sdktrace.SpanProcessor) *Tracing {
	res, _ := resource.Merge(resource.Default(), resource.NewSchemaless(
		attribute.String("service.name", "aigw-gateway"),
	))
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithSpanProcessor(sp),
		sdktrace.WithResource(res),
	)
	otel.SetTracerProvider(tp)
	return &Tracing{tp: tp, tracer: tp.Tracer("github.com/ai-coding-governance/aigw")}
}

// NewStdoutTracing emits spans to stdout (useful for local runs).
func NewStdoutTracing() (*Tracing, error) {
	exp, err := stdouttrace.New(stdouttrace.WithPrettyPrint())
	if err != nil {
		return nil, err
	}
	return NewTracing(sdktrace.NewBatchSpanProcessor(exp)), nil
}

// NewStderrTracing emits spans to stderr so stdout stays a clean MCP channel.
func NewStderrTracing() (*Tracing, error) {
	exp, err := stdouttrace.New(stdouttrace.WithWriter(os.Stderr))
	if err != nil {
		return nil, err
	}
	return NewTracing(sdktrace.NewBatchSpanProcessor(exp)), nil
}

// StartSpan starts a span for a tool/policy operation, tagging the operation.
func (t *Tracing) StartSpan(ctx context.Context, name string, attrs ...attribute.KeyValue) (context.Context, trace.Span) {
	return t.tracer.Start(ctx, name, trace.WithAttributes(attrs...))
}

// Shutdown flushes and stops the provider.
func (t *Tracing) Shutdown(ctx context.Context) error { return t.tp.Shutdown(ctx) }

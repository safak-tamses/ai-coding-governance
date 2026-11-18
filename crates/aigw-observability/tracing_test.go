package aigwobservability

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/stdout/stdouttrace"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestTracingEmitsSpans(t *testing.T) {
	rec := tracetest.NewSpanRecorder()
	tr := NewTracing(rec)
	defer tr.Shutdown(context.Background())

	_, span := tr.StartSpan(context.Background(), "tool.workspace.apply_patch",
		attribute.String("operation", "workspace.apply_patch"),
		attribute.String("decision", "DENY"))
	span.End()

	ended := rec.Ended()
	if len(ended) != 1 {
		t.Fatalf("expected 1 span, got %d", len(ended))
	}
	if ended[0].Name() != "tool.workspace.apply_patch" {
		t.Fatalf("unexpected span name: %s", ended[0].Name())
	}
	found := false
	for _, a := range ended[0].Attributes() {
		if a.Key == "decision" && a.Value.AsString() == "DENY" {
			found = true
		}
	}
	if !found {
		t.Fatal("decision attribute not recorded on span")
	}
}

// Exercises a REAL OTel exporter (stdouttrace) end to end: spans are exported
// (serialized) to a writer, not just recorded in memory.
func TestRealStdoutExporter(t *testing.T) {
	var buf bytes.Buffer
	exp, err := stdouttrace.New(stdouttrace.WithWriter(&buf))
	if err != nil {
		t.Fatal(err)
	}
	tr := NewTracing(sdktrace.NewSimpleSpanProcessor(exp))

	_, span := tr.StartSpan(context.Background(), "tool.process.run_profile",
		attribute.String("profile", "maven-test"))
	span.End()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := tr.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, "tool.process.run_profile") {
		t.Fatalf("exporter did not emit the span:\n%s", out)
	}
	if !strings.Contains(out, "maven-test") {
		t.Fatalf("exporter did not emit the attribute:\n%s", out)
	}
}

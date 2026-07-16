package observability

import (
	"context"
	"testing"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

func TestTraceFields_EmptyWithoutSpan(t *testing.T) {
	if attrs := TraceFields(context.Background()); attrs != nil {
		t.Fatalf("expected nil attrs, got %v", attrs)
	}
}

func TestTraceFields_ReturnsIDsWhenSpanRecording(t *testing.T) {
	tp := sdktrace.NewTracerProvider()
	defer func() { _ = tp.Shutdown(context.Background()) }()
	otel.SetTracerProvider(tp)

	tracer := tp.Tracer("test")
	ctx, span := tracer.Start(context.Background(), "probe")
	defer span.End()

	attrs := TraceFields(ctx)
	if len(attrs) != 2 {
		t.Fatalf("attrs=%v", attrs)
	}
	if attrs[0].Key != "trace_id" || attrs[0].Value.String() == "" {
		t.Fatalf("trace_id attr=%v", attrs[0])
	}
	if attrs[1].Key != "span_id" || attrs[1].Value.String() == "" {
		t.Fatalf("span_id attr=%v", attrs[1])
	}
}

func TestInitTracing_NoOpWhenEndpointEmpty(t *testing.T) {
	shutdown, err := InitTracing(context.Background(), TracingConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if err := shutdown(context.Background()); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
}

func TestTrimOTLPEndpoint_StripsScheme(t *testing.T) {
	cases := map[string]string{
		"http://otel:4318":  "otel:4318",
		"https://otel:4318": "otel:4318",
		"  otel:4318  ":     "otel:4318",
	}
	for in, want := range cases {
		if got := trimOTLPEndpoint(in); got != want {
			t.Errorf("trimOTLPEndpoint(%q)=%q want %q", in, got, want)
		}
	}
}

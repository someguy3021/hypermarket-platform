package obs

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
	tracenoop "go.opentelemetry.io/otel/trace/noop"
)

// TracerConfig mirrors the OTel conventions used across all services.
type TracerConfig struct {
	ServiceName    string  // OTel resource: service.name
	ServiceVersion string  // OTel resource: service.version
	Endpoint       string  // OTLP/gRPC endpoint; empty disables tracing
	SampleRatio    float64 // parent-based trace ID ratio sampling
}

// InitTracer installs the global tracer provider and W3C propagators.
// With an empty endpoint it installs a no-op provider instead, so services
// run cleanly without a collector (local/dev default).
// The returned function flushes and shuts the provider down.
func InitTracer(ctx context.Context, cfg TracerConfig) (func(context.Context) error, error) {
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	if cfg.Endpoint == "" {
		otel.SetTracerProvider(tracenoop.NewTracerProvider())
		return func(context.Context) error { return nil }, nil
	}

	res, err := resource.New(ctx,
		resource.WithAttributes(
			semconv.ServiceName(cfg.ServiceName),
			semconv.ServiceVersion(cfg.ServiceVersion),
		),
	)
	if err != nil {
		return nil, err
	}

	exporter, err := otlptracegrpc.New(ctx,
		otlptracegrpc.WithEndpoint(cfg.Endpoint),
		otlptracegrpc.WithInsecure(), // collector sits inside the trusted cluster network
	)
	if err != nil {
		return nil, err
	}

	ratio := cfg.SampleRatio
	if ratio <= 0 || ratio > 1 {
		ratio = 1
	}
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(res),
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(ratio))),
	)
	otel.SetTracerProvider(tp)
	return tp.Shutdown, nil
}

// Span returns the package-standard tracer; all services name spans
// with this tracer so dashboards stay uniform.
func Span(ctx context.Context, name string) (context.Context, func()) {
	ctx, span := otel.Tracer("hm").Start(ctx, name)
	return ctx, func() { span.End() }
}

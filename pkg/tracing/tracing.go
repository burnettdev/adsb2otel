package tracing

import (
	"context"
	"fmt"
	"log"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/trace"

	"github.com/burnettdev/adsb2otel/pkg/otel/otlpconfig"
)

// InitTracing initializes OpenTelemetry tracing. The returned shutdown
// function is always non-nil and safe to call, even when an error is returned.
func InitTracing() (func(), error) {
	noop := func() {}

	if !otlpconfig.Enabled("OTEL_TRACING_ENABLED", false) {
		log.Println("OpenTelemetry tracing is disabled")
		return noop, nil
	}

	cfg := otlpconfig.Resolve(otlpconfig.Traces)
	ctx := context.Background()

	var exporter trace.SpanExporter
	var err error
	if cfg.Protocol == "grpc" {
		opts := []otlptracegrpc.Option{otlptracegrpc.WithEndpoint(cfg.Endpoint)}
		if cfg.Insecure {
			opts = append(opts, otlptracegrpc.WithInsecure())
		}
		if len(cfg.Headers) > 0 {
			opts = append(opts, otlptracegrpc.WithHeaders(cfg.Headers))
		}
		exporter, err = otlptracegrpc.New(ctx, opts...)
	} else {
		opts := []otlptracehttp.Option{
			otlptracehttp.WithEndpoint(cfg.Endpoint),
			otlptracehttp.WithURLPath(cfg.URLPath),
		}
		if cfg.Insecure {
			opts = append(opts, otlptracehttp.WithInsecure())
		}
		if len(cfg.Headers) > 0 {
			opts = append(opts, otlptracehttp.WithHeaders(cfg.Headers))
		}
		exporter, err = otlptracehttp.New(ctx, opts...)
	}
	if err != nil {
		return noop, fmt.Errorf("create OTLP trace exporter: %w", err)
	}

	res, err := otlpconfig.Resource(ctx)
	if err != nil {
		// Partial resources are still usable; report but carry on.
		log.Printf("OpenTelemetry resource detection: %v", err)
	}

	tp := trace.NewTracerProvider(
		trace.WithBatcher(exporter),
		trace.WithResource(res),
	)
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.TraceContext{})

	log.Printf("OpenTelemetry tracing initialized (protocol: %s, endpoint: %s, insecure: %t)", cfg.Protocol, cfg.Endpoint, cfg.Insecure)

	return func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := tp.Shutdown(ctx); err != nil {
			log.Printf("Error shutting down tracer provider: %v", err)
		}
	}, nil
}

package logs

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	otellog "go.opentelemetry.io/otel/log"
	sdklog "go.opentelemetry.io/otel/sdk/log"

	"github.com/burnettdev/adsb2otel/pkg/otel/otlpconfig"
)

var (
	globalLoggerProvider *sdklog.LoggerProvider
	mu                   sync.RWMutex
)

// InitLogs initializes OpenTelemetry logging. The returned shutdown function
// is always non-nil and safe to call, even when an error is returned.
func InitLogs() (func(), error) {
	noop := func() {}

	if !otlpconfig.Enabled("OTEL_LOGS_ENABLED", true) {
		log.Println("OpenTelemetry logging is disabled")
		return noop, nil
	}

	cfg := otlpconfig.Resolve(otlpconfig.Logs)
	ctx := context.Background()

	var exporter sdklog.Exporter
	var err error
	if cfg.Protocol == "grpc" {
		opts := []otlploggrpc.Option{otlploggrpc.WithEndpoint(cfg.Endpoint)}
		if cfg.Insecure {
			opts = append(opts, otlploggrpc.WithInsecure())
		}
		if len(cfg.Headers) > 0 {
			opts = append(opts, otlploggrpc.WithHeaders(cfg.Headers))
		}
		exporter, err = otlploggrpc.New(ctx, opts...)
	} else {
		opts := []otlploghttp.Option{
			otlploghttp.WithEndpoint(cfg.Endpoint),
			otlploghttp.WithURLPath(cfg.URLPath),
		}
		if cfg.Insecure {
			opts = append(opts, otlploghttp.WithInsecure())
		}
		if len(cfg.Headers) > 0 {
			opts = append(opts, otlploghttp.WithHeaders(cfg.Headers))
		}
		exporter, err = otlploghttp.New(ctx, opts...)
	}
	if err != nil {
		return noop, fmt.Errorf("create OTLP log exporter: %w", err)
	}

	res, err := otlpconfig.Resource(ctx)
	if err != nil {
		// Partial resources are still usable; report but carry on.
		log.Printf("OpenTelemetry resource detection: %v", err)
	}

	lp := sdklog.NewLoggerProvider(
		sdklog.WithProcessor(sdklog.NewBatchProcessor(exporter)),
		sdklog.WithResource(res),
	)

	mu.Lock()
	globalLoggerProvider = lp
	mu.Unlock()

	log.Printf("OpenTelemetry logging initialized (protocol: %s, endpoint: %s, insecure: %t)", cfg.Protocol, cfg.Endpoint, cfg.Insecure)

	return func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := lp.Shutdown(ctx); err != nil {
			log.Printf("Error shutting down logger provider: %v", err)
		}
	}, nil
}

// GetLogger returns a logger instance for the given name, or nil if logging
// has not been initialized.
func GetLogger(name string) otellog.Logger {
	mu.RLock()
	defer mu.RUnlock()
	if globalLoggerProvider == nil {
		return nil
	}
	return globalLoggerProvider.Logger(name)
}

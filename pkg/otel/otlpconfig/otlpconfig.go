// Package otlpconfig resolves OTLP exporter settings from environment
// variables, shared by the logs and traces exporters.
//
// Precedence follows the OpenTelemetry specification: a signal-specific
// variable (e.g. OTEL_EXPORTER_OTLP_LOGS_ENDPOINT) overrides the shared one
// (OTEL_EXPORTER_OTLP_ENDPOINT).
package otlpconfig

import (
	"context"
	"net/url"
	"os"
	"strings"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/resource"
)

// Signal identifies an OTLP signal type.
type Signal string

const (
	Logs   Signal = "LOGS"
	Traces Signal = "TRACES"
)

// ServiceVersion is the version reported in the service.version resource
// attribute. It is overridden at build time via -ldflags.
var ServiceVersion = "dev"

// Config holds resolved exporter settings.
type Config struct {
	Protocol string            // "http" or "grpc"
	Endpoint string            // host:port
	URLPath  string            // HTTP only, e.g. "/v1/logs"
	Insecure bool              // plaintext (no TLS)
	Headers  map[string]string // export headers
}

// Resolve builds the exporter configuration for the given signal.
func Resolve(signal Signal) Config {
	protocol := strings.ToLower(lookup(signal, "PROTOCOL"))
	switch {
	case protocol == "", strings.HasPrefix(protocol, "http"):
		protocol = "http" // accepts "http", "http/protobuf"
	case protocol == "grpc":
	default:
		protocol = "http"
	}

	defaultPath := "/v1/" + strings.ToLower(string(signal))
	cfg := Config{
		Protocol: protocol,
		URLPath:  defaultPath,
		Insecure: true,
		Headers:  ParseHeaders(lookup(signal, "HEADERS")),
	}

	// Signal-specific endpoints are used as-is (full URL path);
	// the shared endpoint gets the signal path appended.
	raw, signalSpecific := os.LookupEnv(signalKey(signal, "ENDPOINT"))
	if !signalSpecific || raw == "" {
		raw, signalSpecific = os.Getenv(sharedKey("ENDPOINT")), false
	}

	scheme := ""
	if raw == "" {
		cfg.Endpoint = "localhost:4318"
		if protocol == "grpc" {
			cfg.Endpoint = "localhost:4317"
		}
	} else {
		if i := strings.Index(raw, "://"); i >= 0 {
			scheme = strings.ToLower(raw[:i])
		} else {
			// Legacy form without a scheme, e.g. "localhost:4318".
			raw = "http://" + raw
		}
		if u, err := url.Parse(raw); err == nil && u.Host != "" {
			cfg.Endpoint = u.Host
			path := strings.TrimSuffix(u.Path, "/")
			switch {
			case signalSpecific:
				if path != "" {
					cfg.URLPath = path
				}
			case strings.HasSuffix(path, defaultPath):
				cfg.URLPath = path // tolerate ".../v1/logs" on the shared var
			default:
				cfg.URLPath = path + defaultPath
			}
		} else {
			cfg.Endpoint = strings.TrimPrefix(raw, "http://")
		}
	}

	// As per the OTel spec, an http:// or https:// scheme decides whether TLS is
	// used, so INSECURE=true can never downgrade an https:// endpoint and send
	// credentials in plaintext. INSECURE only applies to endpoints without one
	// of those schemes, which default to plaintext.
	switch scheme {
	case "https":
		cfg.Insecure = false
	case "http":
		cfg.Insecure = true
	default:
		if v := lookup(signal, "INSECURE"); v != "" {
			cfg.Insecure = IsTrue(v)
		}
	}

	return cfg
}

// Resource returns the OTel resource for this service. OTEL_SERVICE_NAME and
// OTEL_RESOURCE_ATTRIBUTES override the defaults.
func Resource(ctx context.Context) (*resource.Resource, error) {
	return resource.New(ctx,
		resource.WithAttributes(
			attribute.String("service.name", "adsb2otel"),
			attribute.String("service.version", ServiceVersion),
		),
		resource.WithTelemetrySDK(),
		resource.WithProcessPID(),
		resource.WithProcessRuntimeName(),
		resource.WithProcessRuntimeVersion(),
		resource.WithProcessRuntimeDescription(),
		resource.WithFromEnv(),
	)
}

// ParseHeaders parses "key1=value1,key2=value2". Values are URL-decoded as
// per the OTel spec (so "Basic%20abc" becomes "Basic abc"); values that are
// not valid URL encoding are used verbatim.
func ParseHeaders(s string) map[string]string {
	headers := make(map[string]string)
	for _, pair := range strings.Split(s, ",") {
		kv := strings.SplitN(strings.TrimSpace(pair), "=", 2)
		if len(kv) != 2 {
			continue
		}
		key := strings.TrimSpace(kv[0])
		if key == "" {
			continue
		}
		val := strings.TrimSpace(kv[1])
		if decoded, err := url.PathUnescape(val); err == nil {
			val = decoded
		}
		headers[key] = val
	}
	return headers
}

// Enabled reports whether an env-var toggle is on, with a default when unset.
func Enabled(key string, def bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	return IsTrue(v)
}

// IsTrue reports whether s is a truthy value.
func IsTrue(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "true", "1", "yes", "on":
		return true
	}
	return false
}

func sharedKey(name string) string { return "OTEL_EXPORTER_OTLP_" + name }

func signalKey(signal Signal, name string) string {
	return "OTEL_EXPORTER_OTLP_" + string(signal) + "_" + name
}

// lookup returns the signal-specific value if set, else the shared value.
func lookup(signal Signal, name string) string {
	if v := os.Getenv(signalKey(signal, name)); v != "" {
		return v
	}
	return os.Getenv(sharedKey(name))
}

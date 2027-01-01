package otlpconfig

import (
	"context"
	"os"
	"strings"
	"testing"
)

func clearEnv(t *testing.T) {
	t.Helper()
	for _, kv := range os.Environ() {
		if k, _, _ := strings.Cut(kv, "="); strings.HasPrefix(k, "OTEL_") {
			t.Setenv(k, "") // registers restore
			os.Unsetenv(k)
		}
	}
}

func TestResolve(t *testing.T) {
	tests := []struct {
		name   string
		signal Signal
		env    map[string]string
		want   Config
	}{
		{
			name:   "defaults http",
			signal: Logs,
			want:   Config{Protocol: "http", Endpoint: "localhost:4318", URLPath: "/v1/logs", Insecure: true},
		},
		{
			name:   "defaults grpc uses 4317",
			signal: Traces,
			env:    map[string]string{"OTEL_EXPORTER_OTLP_PROTOCOL": "grpc"},
			want:   Config{Protocol: "grpc", Endpoint: "localhost:4317", URLPath: "/v1/traces", Insecure: true},
		},
		{
			name:   "legacy host:port without scheme stays insecure",
			signal: Logs,
			env:    map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "collector:4318"},
			want:   Config{Protocol: "http", Endpoint: "collector:4318", URLPath: "/v1/logs", Insecure: true},
		},
		{
			name:   "https endpoint with base path implies TLS",
			signal: Logs,
			env:    map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "https://otlp-gateway.grafana.net/otlp"},
			want:   Config{Protocol: "http", Endpoint: "otlp-gateway.grafana.net", URLPath: "/otlp/v1/logs", Insecure: false},
		},
		{
			name:   "insecure cannot downgrade https",
			signal: Traces,
			env: map[string]string{
				"OTEL_EXPORTER_OTLP_ENDPOINT": "https://example.com",
				"OTEL_EXPORTER_OTLP_INSECURE": "true",
			},
			want: Config{Protocol: "http", Endpoint: "example.com", URLPath: "/v1/traces", Insecure: false},
		},
		{
			name:   "http scheme is plaintext even with insecure=false",
			signal: Logs,
			env: map[string]string{
				"OTEL_EXPORTER_OTLP_ENDPOINT": "http://c:4318",
				"OTEL_EXPORTER_OTLP_INSECURE": "false",
			},
			want: Config{Protocol: "http", Endpoint: "c:4318", URLPath: "/v1/logs", Insecure: true},
		},
		{
			name:   "insecure=false enables TLS without a scheme",
			signal: Logs,
			env: map[string]string{
				"OTEL_EXPORTER_OTLP_ENDPOINT": "c:4318",
				"OTEL_EXPORTER_OTLP_INSECURE": "false",
			},
			want: Config{Protocol: "http", Endpoint: "c:4318", URLPath: "/v1/logs", Insecure: false},
		},
		{
			name:   "signal-specific overrides shared",
			signal: Logs,
			env: map[string]string{
				"OTEL_EXPORTER_OTLP_ENDPOINT":      "http://shared:4318",
				"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT": "https://logs.example.com/custom/path",
				"OTEL_EXPORTER_OTLP_PROTOCOL":      "grpc",
				"OTEL_EXPORTER_OTLP_LOGS_PROTOCOL": "http/protobuf",
				"OTEL_EXPORTER_OTLP_INSECURE":      "true",
				"OTEL_EXPORTER_OTLP_LOGS_INSECURE": "false",
			},
			want: Config{Protocol: "http", Endpoint: "logs.example.com", URLPath: "/custom/path", Insecure: false},
		},
		{
			name:   "shared endpoint already ending in signal path",
			signal: Logs,
			env:    map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "http://c:4318/v1/logs"},
			want:   Config{Protocol: "http", Endpoint: "c:4318", URLPath: "/v1/logs", Insecure: true},
		},
		{
			name:   "signal-specific endpoint without path gets default",
			signal: Traces,
			env:    map[string]string{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": "grpc://tempo:4317"},
			want:   Config{Protocol: "http", Endpoint: "tempo:4317", URLPath: "/v1/traces", Insecure: true},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearEnv(t)
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			got := Resolve(tt.signal)
			got.Headers = nil
			if got.Protocol != tt.want.Protocol || got.Endpoint != tt.want.Endpoint ||
				got.URLPath != tt.want.URLPath || got.Insecure != tt.want.Insecure {
				t.Errorf("Resolve() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestSignalHeadersOverrideShared(t *testing.T) {
	clearEnv(t)
	t.Setenv("OTEL_EXPORTER_OTLP_HEADERS", "a=shared")
	t.Setenv("OTEL_EXPORTER_OTLP_LOGS_HEADERS", "a=logs")
	if got := Resolve(Logs).Headers["a"]; got != "logs" {
		t.Errorf("headers = %q, want logs", got)
	}
	if got := Resolve(Traces).Headers["a"]; got != "shared" {
		t.Errorf("headers = %q, want shared", got)
	}
}

func TestParseHeaders(t *testing.T) {
	got := ParseHeaders("Authorization=Basic%20abc=, x-key = v ,bad,=novalue,raw=100%")
	want := map[string]string{"Authorization": "Basic abc=", "x-key": "v", "raw": "100%"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
}

func TestResourceFromEnv(t *testing.T) {
	clearEnv(t)
	t.Setenv("OTEL_SERVICE_NAME", "my-feeder")
	res, err := Resource(context.Background())
	if err != nil {
		t.Fatalf("Resource() error: %v", err)
	}
	attrs := map[string]string{}
	for _, kv := range res.Attributes() {
		attrs[string(kv.Key)] = kv.Value.Emit()
	}
	if attrs["service.name"] != "my-feeder" {
		t.Errorf("service.name = %q, want my-feeder", attrs["service.name"])
	}
	if attrs["telemetry.sdk.version"] == "" || attrs["telemetry.sdk.version"] == "1.31.0" {
		t.Errorf("telemetry.sdk.version = %q, want real SDK version", attrs["telemetry.sdk.version"])
	}
}

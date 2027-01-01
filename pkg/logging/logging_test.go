package logging

import "testing"

func TestIsSensitiveEnvVar(t *testing.T) {
	for name, want := range map[string]bool{
		"OTEL_EXPORTER_OTLP_HEADERS":      true,
		"OTEL_EXPORTER_OTLP_LOGS_HEADERS": true,
		"GRAFANA_API_KEY":                 true,
		"DB_PASSWORD":                     true,
		"FLIGHT_DATA_URL":                 false,
		"LOG_LEVEL":                       false,
	} {
		if got := isSensitiveEnvVar(name); got != want {
			t.Errorf("isSensitiveEnvVar(%q) = %v, want %v", name, got, want)
		}
	}
}

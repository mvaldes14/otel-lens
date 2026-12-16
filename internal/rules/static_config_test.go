package rules

import (
	"strings"
	"testing"

	"github.com/mvaldes14/otel-lens/internal/config"
)

func TestUnusedComponents(t *testing.T) {
	const base = `
receivers: {otlp: {protocols: {grpc: {}}}}
processors: {batch/unused: {}, batch/active: {}}
exporters: {otlp: {endpoint: local.invalid:4317}}
extensions: {health_check: {}}
service:
  extensions: [health_check]
  pipelines:
    logs: {receivers: [otlp], processors: [batch/active], exporters: [otlp]}
`
	for _, tt := range []struct {
		name, yaml string
		want       Outcome
	}{
		{"bounded", base, Finding},
		{"other component type", strings.Replace(base, "batch/unused: {}", "batch/unused: {}, custom: {}", 1), Unknown},
		{"custom setting", strings.Replace(base, "endpoint: local.invalid:4317", "endpoint: local.invalid:4317, middlewares: []", 1), Unknown},
		{"unresolved wiring", strings.Replace(base, "[batch/active]", "['${env:PROCESSOR}']", 1), Unknown},
		{"unmatched edge", strings.Replace(base, "[batch/active]", "[batch/missing]", 1), Unknown},
		{"other service fields", strings.Replace(base, "service:\n", "service:\n  telemetry: {}\n", 1), Unknown},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := unusedComponents(graphFor(t, tt.yaml))
			assertComponent(t, got, config.Processor, "batch/unused", tt.want)
			assertComponent(t, got, config.Extension, "health_check", Pass)
		})
	}
}

func TestUsedIncludesConfiguredAuthenticator(t *testing.T) {
	got := unusedComponents(graphFor(t, `
exporters: {otlp/inactive: {auth: {authenticator: basicauth/literal}}}
extensions: {basicauth/literal: {}, health_check: {}}
`))
	assertComponent(t, got, config.Extension, "basicauth/literal", Pass)
	assertComponent(t, got, config.Extension, "health_check", Unknown)
}

func TestTLSByTransport(t *testing.T) {
	for _, tt := range []struct {
		name, id, settings string
		want               Outcome
		pathSuffix         string
	}{
		{"gRPC plaintext", "otlp", `endpoint: local.invalid:4317, tls: {insecure: true}`, Finding, ".insecure"},
		{"gRPC HTTPS override", "otlp", `endpoint: https://local.invalid:4317, tls: {insecure: true, insecure_skip_verify: true}`, Pass, ".tls"},
		{"gRPC CA override", "otlp", `endpoint: local.invalid:4317, tls: {insecure: true, ca_file: root.pem}`, Pass, ".tls"},
		{"gRPC CA and skip", "otlp", `endpoint: local.invalid:4317, tls: {insecure: true, ca_file: root.pem, insecure_skip_verify: true}`, Finding, ".insecure_skip_verify"},
		{"gRPC http prefix not decisive", "otlp", `endpoint: http://local.invalid:4317, tls: {insecure_skip_verify: true}`, Finding, ".insecure_skip_verify"},
		{"unsupported gRPC target", "otlp", `endpoint: dns:///local.invalid:4317, tls: {insecure: true}`, Unknown, ".tls"},
		{"HTTP HTTPS skip", "otlphttp", `endpoint: https://local.invalid, tls: {insecure_skip_verify: true}`, Finding, ".insecure_skip_verify"},
		{"HTTP HTTPS insecure alone", "otlphttp", `endpoint: https://local.invalid, tls: {insecure: true}`, Pass, ".tls"},
		{"HTTP HTTPS with CA loads skip flag", "otlphttp", `endpoint: https://local.invalid, tls: {insecure: true, insecure_skip_verify: true, ca_file: root.pem}`, Finding, ".insecure_skip_verify"},
		{"HTTP HTTPS without CA uses default verification", "otlphttp", `endpoint: https://local.invalid, tls: {insecure: true, insecure_skip_verify: true}`, Pass, ".tls"},
		{"HTTP no TLS", "otlphttp", `endpoint: http://local.invalid, tls: {insecure_skip_verify: true}`, NotApplicable, ".tls"},
		{"HTTP signal override", "otlphttp", `endpoint: http://local.invalid, logs_endpoint: https://secure.invalid/v1/logs, tls: {insecure_skip_verify: true}`, Finding, ".insecure_skip_verify"},
		{"HTTP override unresolved", "otlphttp", `endpoint: https://local.invalid, logs_endpoint: '${env:LOGS}', tls: {insecure_skip_verify: true}`, Unknown, ".tls"},
		{"HTTP irrelevant override", "otlphttp", `endpoint: https://local.invalid, traces_endpoint: '${env:TRACES}', tls: {insecure_skip_verify: true}`, Finding, ".insecure_skip_verify"},
		{"no explicit flags", "otlp", `endpoint: local.invalid:4317`, NotApplicable, ".tls"},
		{"false flags", "otlp", `tls: {insecure: false}`, Pass, ".tls"},
		{"quoted flag", "otlp", `endpoint: local.invalid:4317, tls: {insecure: 'true'}`, Unknown, ".tls"},
		{"opaque CA", "otlp", `endpoint: local.invalid:4317, tls: {insecure: true, ca_file: '${env:CA}'}`, Unknown, ".tls"},
		{"custom exporter", "other", `endpoint: local.invalid:4317, tls: {insecure: true}`, Unknown, ".tls"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			g := graphFor(t, "exporters: {"+tt.id+": {"+tt.settings+"}}\nservice: {pipelines: {logs: {exporters: ["+tt.id+"]}}}")
			got := exporterTLS(g)
			if len(got) != 1 || got[0].Outcome != tt.want || got[0].PipelineID != "logs" ||
				!strings.HasSuffix(got[0].ConfigPath, tt.pathSuffix) {
				t.Fatalf("got %+v, want %s %s", got, tt.want, tt.pathSuffix)
			}
		})
	}
}

func TestTLSSharedEvidence(t *testing.T) {
	got := exporterTLS(graphFor(t, `
exporters:
  otlphttp/shared: {endpoint: 'https://secure.invalid', logs_endpoint: 'http://local.invalid/v1/logs', tls: {insecure_skip_verify: true}}
  otlp/inactive: {endpoint: 'local.invalid:4317', tls: {insecure: true}}
service:
  pipelines:
    metrics: {exporters: [otlphttp/shared, otlphttp/shared]}
    traces: {exporters: [otlphttp/shared]}
    logs: {exporters: [otlphttp/shared]}
`))
	if len(got) != 2 || got[0].Outcome != Finding || got[0].PipelineID != "" ||
		got[1].Outcome != NotApplicable || got[1].PipelineID != "logs" {
		t.Fatalf("expected one shared finding and one distinct logs outcome: %+v", got)
	}
}

func graphFor(t *testing.T, yaml string) config.Graph {
	t.Helper()
	doc, err := config.Parse(strings.NewReader(yaml))
	if err != nil {
		t.Fatal(err)
	}
	return doc.ActiveGraph()
}

func assertComponent(t *testing.T, results []Result, kind config.ComponentKind, id string, want Outcome) {
	t.Helper()
	for _, r := range results {
		if r.ComponentKind == kind && r.ComponentID == id {
			if r.Outcome != want {
				t.Fatalf("%s %s: got %s, want %s", kind, id, r.Outcome, want)
			}
			return
		}
	}
	t.Fatalf("missing %s %s", kind, id)
}

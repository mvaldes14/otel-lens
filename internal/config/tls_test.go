package config

import (
	"strings"
	"testing"
)

func TestClientTLSProjection(t *testing.T) {
	unknown := ClientTLS{Insecure: BoolUnknown, SkipVerify: BoolUnknown, CAPresent: BoolUnknown}
	for _, tt := range []struct {
		name, settings string
		want           ClientTLS
	}{
		{"omitted block", `{}`, ClientTLS{}},
		{"empty block", `{tls: {}}`, ClientTLS{CAPresent: BoolFalse}},
		{"explicit flags", `{tls: {insecure: True, insecure_skip_verify: false}}`, ClientTLS{Insecure: BoolTrue, SkipVerify: BoolFalse, CAPresent: BoolFalse}},
		{"no coercion", `{tls: {insecure: 'true', insecure_skip_verify: 1}}`, ClientTLS{Insecure: BoolUnknown, SkipVerify: BoolUnknown, CAPresent: BoolFalse}},
		{"empty CA", `{tls: {ca_pem: '', ca_file: ''}}`, ClientTLS{CAPresent: BoolFalse}},
		{"present CA", `{tls: {ca_pem: synthetic-private-pem, insecure_skip_verify: true}}`, ClientTLS{SkipVerify: BoolTrue, CAPresent: BoolTrue}},
		{"wrong CA type", `{tls: {ca_file: []}}`, ClientTLS{CAPresent: BoolUnknown}},
		{"opaque TLS", `{tls: '${env:TLS}'}`, unknown},
		{"null TLS", `{tls: null}`, unknown},
		{"possible override", `{tls: {insecure: true, include: tls.yaml}}`, unknown},
		{"unresolved CA", `{tls: {insecure: true, ca_file: '${env:CA_FILE}'}}`, unknown},
		{"unrelated headers", `{tls: {insecure: false}, headers: {Authorization: '${env:TOKEN}'}}`, ClientTLS{Insecure: BoolFalse, CAPresent: BoolFalse}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			g := parseTLSGraph(t, "exporters: {otlp/acme: "+tt.settings+"}")
			got := g.Components[0].ClientTLS
			if got == nil || got.Insecure != tt.want.Insecure || got.SkipVerify != tt.want.SkipVerify || got.CAPresent != tt.want.CAPresent {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestClientTLSExporterScope(t *testing.T) {
	g := parseTLSGraph(t, `
exporters:
  otlphttp/named: {tls: {insecure_skip_verify: true}}
  custom: {tls: {insecure: true}}
service:
  pipelines:
    logs: {exporters: [otlphttp/named, custom]}
`)
	refs := g.Pipelines[0].Exporters
	if refs[0].Target.ClientTLS == nil || refs[0].Target.ClientTLS.SkipVerify != BoolTrue || refs[1].Target.ClientTLS != nil {
		t.Fatal("TLS projection must be shared with OTLP references and must not interpret custom exporters")
	}
}

func TestClientTLSEndpointsWithoutCoverageGaps(t *testing.T) {
	g := parseTLSGraph(t, `
exporters:
  otlphttp: {endpoint: 'https://local.invalid', logs_endpoint: 'http://local.invalid/v1/logs'}
`)
	// With only literal settings, there is no per-component gap map to allocate.
	tls := g.Components[0].ClientTLS
	if tls == nil || tls.EndpointFor("traces") != EndpointHTTPS || tls.EndpointFor("logs") != EndpointPlain {
		t.Fatalf("literal route projection failed: %+v", tls)
	}
}

func parseTLSGraph(t *testing.T, yaml string) Graph {
	t.Helper()
	doc, err := Parse(strings.NewReader(yaml))
	if err != nil {
		t.Fatal(err)
	}
	return doc.ActiveGraph()
}

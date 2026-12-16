package config

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	nested := func(n int) string { return "unknown: " + strings.Repeat("[", n) + "0" + strings.Repeat("]", n) }
	block := func(n int) string {
		var b strings.Builder
		for i := range n {
			fmt.Fprintf(&b, "%sx:\n", strings.Repeat(" ", i))
		}
		fmt.Fprintf(&b, "%sleaf: true\n", strings.Repeat(" ", n))
		return b.String()
	}
	cases := []struct {
		name, input string
		want        error
	}{
		{"empty map", "{}", nil},
		{"document markers", "---\n{}\n...\n# comment\n", nil},
		{"unknown fields", "exporters: {custom/name: {custom_settings: [null, true, {custom_key: 123}]}}", nil},
		{"nullable component", "receivers: {otlp: null}", nil},
		{"empty stream", "# just a comment", errYAML},
		{"empty document", "---\n", errShape},
		{"malformed", "exporters: [", errYAML},
		{"wrong root", "[receivers, exporters]", errShape},
		{"wrong section shape", "receivers: [otlp]", errShape},
		{"wrong component shape", "receivers: {otlp: false}", errShape},
		{"wrong pipeline shape", "service: {pipelines: {traces: false}}", errShape},
		{"wrong references", "service: {pipelines: {traces: {receivers: [true]}}}", errShape},
		{"duplicate root", "service: {}\nservice: {}", errDuplicate},
		{"duplicate nested decoded key", "unknown: [ {secret: 1, \"sec\\u0072et\": 2} ]", errDuplicate},
		{"duplicate unresolved key", "unknown: {'${env:X}': a, '${env:X}': b}", errDuplicate},
		{"multiple documents", "{}\n---\n{}", errDocuments},
		{"empty second document", "{}\n---\n", errDocuments},
		{"invalid trailing content", "{}\n...\n[", errYAML},
		{"non-string key", "{17: true}", errUnsafe},
		{"complex key", "{? [one, two]: true}", errUnsafe},
		{"anchor", "unknown: &name {}", errUnsafe},
		{"alias cycle", "unknown: &name [*name]", errUnsafe},
		{"merge", "unknown: {<<: {key: value}}", errUnsafe},
		{"custom tag", "unknown: !custom private", errUnsafe},
		{"quoted merge-looking key", "unknown: {\"<<\": ordinary}", nil},
		{"bytes at cap", "{}" + strings.Repeat(" ", MaxBytes-2), nil},
		{"bytes over cap", "{}" + strings.Repeat(" ", MaxBytes-1), errSize},
		{"flow depth at cap", nested(MaxDepth - 2), nil},
		{"flow depth over cap", nested(MaxDepth - 1), errDepth},
		{"block depth at cap", block(MaxDepth - 2), nil},
		{"block depth over cap", block(MaxDepth - 1), errDepth},
		{"upstream scanner bound", nested(10001), errYAML},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := Parse(strings.NewReader(tc.input))
			if !errors.Is(err, tc.want) || (doc != nil) != (tc.want == nil) {
				t.Fatalf("doc present = %t, err = %v; want %v", doc != nil, err, tc.want)
			}
		})
	}
}

func TestReadFileStructure(t *testing.T) {
	doc, err := ReadFile("../../testdata/collector.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(doc.Receivers, []string{"otlp/ingest"}) ||
		!slices.Equal(doc.Processors, []string{"memory_limiter", "batch"}) ||
		!slices.Equal(doc.Exporters, []string{"otlp/backend"}) ||
		len(doc.Pipelines) != 2 || doc.Pipelines[0].ID != "traces/primary" || doc.Pipelines[1].ID != "metrics/ops" {
		t.Fatalf("unexpected declarations or pipeline order")
	}
	for _, p := range doc.Pipelines {
		if !slices.Equal(p.Receivers, doc.Receivers) || !slices.Equal(p.Processors, doc.Processors) ||
			!slices.Equal(p.Exporters, doc.Exporters) {
			t.Errorf("unexpected reference lists")
		}
	}
	if len(doc.CoverageGaps()) != 0 {
		t.Fatal("unexpected gaps")
	}
}

func TestScopedCoverage(t *testing.T) {
	t.Setenv("OTELLENS_SECRET", "must-not-resolve")
	input := `receivers:
  custom/actual:
    normal: https://example.invalid:443
    custom_setting: ${env:OTELLENS_SECRET}
    optional: !include private.yml
  '${env:KEY}': {}
exporters:
  custom/actual:
    endpoint: 'file:/not-read'
  custom/other:
    endpoint: https://example.invalid:443
processors:
  custom/inline: 'yaml:{}'
service:
  pipelines:
    traces/main:
      receivers: [custom/actual, '${env:RECEIVER}', custom/other]
      exporters: [custom/actual]
      processors: {include: private.yml}
    metrics/known:
      receivers: [custom/actual]
  extensions: '${file:/not-read}'
`
	doc, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(doc.Receivers, []string{"custom/actual"}) ||
		len(doc.Pipelines) != 2 ||
		!slices.Equal(doc.Pipelines[0].Receivers, []string{"custom/actual", "", "custom/other"}) ||
		len(doc.Pipelines[0].Processors) != 0 || len(doc.ServiceExtensions) != 0 {
		t.Fatal("unresolved data was promoted to literal evidence")
	}
	for _, tc := range []struct {
		name string
		path []string
		want []string
	}{
		{"all", nil, []string{"unresolved substitution", "unresolved include", "unresolved substitution", "unresolved provider", "unresolved provider", "unresolved substitution", "unresolved include", "unresolved substitution"}},
		{"unknown key shadows fields in mapping", []string{"receivers", "missing"}, []string{"unresolved substitution"}},
		{"provider setting", []string{"exporters", "custom/actual", "endpoint"}, []string{"unresolved provider"}},
		{"unrelated config", []string{"exporters", "custom/other"}, nil},
		{"list item", []string{"service", "pipelines", "traces/main", "receivers", "1"}, []string{"unresolved substitution"}},
		{"unrelated list item", []string{"service", "pipelines", "traces/main", "receivers", "2"}, nil},
		{"unrelated pipeline", []string{"service", "pipelines", "metrics/known"}, nil},
		{"include wrapper", []string{"service", "pipelines", "traces/main", "processors"}, []string{"unresolved include"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var reasons []string
			for _, g := range doc.CoverageGaps(tc.path...) {
				if g.Line < 1 || g.Column < 1 {
					t.Errorf("invalid gap location: %+v", g)
				}
				reasons = append(reasons, g.Reason)
			}
			if !slices.Equal(reasons, tc.want) {
				t.Errorf("reasons = %v, want %v", reasons, tc.want)
			}
		})
	}
}

func TestBoundedReadAndSanitizedIO(t *testing.T) {
	r := strings.NewReader(strings.Repeat(" ", MaxBytes+64))
	if _, err := Parse(r); !errors.Is(err, errSize) || r.Len() != 63 {
		t.Fatalf("err = %v, remaining = %d", err, r.Len())
	}
	if _, err := Parse(failingReader{}); err != errFile {
		t.Fatalf("unexpected sanitized error: %v", err)
	}
	if _, err := ReadFile(t.TempDir()); err != errFile {
		t.Fatalf("unexpected directory error: %v", err)
	}
	fi, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer fi.Close()
	if _, err := ReadFile(fi.Name()); err != errFile {
		t.Fatalf("unexpected device error: %v", err)
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) {
	return 0, &os.PathError{Op: "read", Path: "private-token", Err: io.ErrUnexpectedEOF}
}

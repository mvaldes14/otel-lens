package report

import (
	"bytes"
	"encoding/json"
	"flag"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mvaldes14/otel-lens/internal/metrics"
	dto "github.com/prometheus/client_model/go"
	"github.com/prometheus/common/expfmt"
	"github.com/prometheus/common/model"
	"google.golang.org/protobuf/proto"
)

var updateOverview = flag.Bool("update-overview", false, "regenerate operational overview goldens")

func overviewFixtureResult(t *testing.T) metrics.Result {
	t.Helper()
	return overviewFixturePair(t, "0.166.0", "failed")
}

func overviewFixturePair(t *testing.T, release, phase string) metrics.Result {
	t.Helper()
	var result metrics.Result
	for i, name := range []string{phase + "-1.prom", phase + "-2.prom"} {
		file := filepath.Join("..", "..", "testdata", "runtime", "snapshots", "contrib-"+release, name)
		body, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		p := expfmt.NewTextParser(model.LegacyValidation)
		families, err := p.TextToMetricFamilies(bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		at := time.Date(2026, 1, 1, 0, 0, 5*i, 0, time.UTC)
		result.Samples = append(result.Samples, metrics.Sample{Slot: at, CapturedAt: at.Add(time.Millisecond), Families: families})
	}
	return result
}

func TestInspectOverviewGoldenAndAdditiveContract(t *testing.T) {
	result := overviewFixtureResult(t)
	r := NewInspectOverview(result, 5*time.Second, "", false)
	legacy := NewInspect(result, 5*time.Second, "")
	text := r.Text()
	if !bytes.HasPrefix(text, legacy.Text()) {
		t.Fatal("inspect legacy text changed")
	}
	data, err := r.JSON()
	if err != nil {
		t.Fatal(err)
	}
	legacyJSON, err := legacy.JSON()
	if err != nil {
		t.Fatal(err)
	}
	decode := func(b []byte) map[string]json.RawMessage {
		t.Helper()
		var decoded map[string]json.RawMessage
		if err := json.Unmarshal(b, &decoded); err != nil {
			t.Fatal(err)
		}
		return decoded
	}
	fields := decode(data)
	overview, ok := fields["operational_overview"]
	delete(fields, "operational_overview")
	if !ok || !maps.EqualFunc(fields, decode(legacyJSON), func(a, b json.RawMessage) bool { return bytes.Equal(a, b) }) {
		t.Fatal("expected exactly one additive inspect JSON field")
	}
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, overview, "", "  "); err != nil {
		t.Fatal(err)
	}
	pretty.WriteByte('\n')
	for _, out := range []struct {
		suffix string
		body   []byte
	}{{"text", text[len(legacy.Text()):]}, {"json", pretty.Bytes()}} {
		for _, private := range []string{"otlphttp/fixture", "fixture-instance", "127.0.0.1", "/v1/logs", "InvalidArgument"} {
			if bytes.Contains(out.body, []byte(private)) {
				t.Fatalf("redacted overview leaks %q", private)
			}
		}
		path := filepath.Join("..", "..", "testdata", "runtime", "operational-overview.golden."+out.suffix)
		if *updateOverview {
			if err := os.WriteFile(path, out.body, 0644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(out.body, want) {
			t.Errorf("%s differs from golden:\n%s", out.suffix, out.body)
		}
	}
}

func TestInspectOverviewOptInNameSafety(t *testing.T) {
	for _, name := range []string{
		"otlphttp/Safe-name_01", "otlphttp/private.example.com", "otlphttp/https://token@private",
		"otlphttp/private?token=x", "otlphttp/private/extra", "otlphttp/private\nx",
		"otlphttp/private\x1b[31m", "otlphttp/private\u202e", "otlphttp/" + strings.Repeat("x", 128),
	} {
		t.Run(name, func(t *testing.T) {
			result := overviewFixtureResult(t)
			for _, s := range result.Samples {
				for _, family := range s.Families {
					for _, m := range family.Metric {
						for _, l := range m.Label {
							if l.GetName() == "exporter" {
								l.Value = proto.String(name)
							}
						}
					}
				}
			}
			redacted := NewInspectOverview(result, 5*time.Second, "", false)
			named := NewInspectOverview(result, 5*time.Second, "", true)
			want := name == "otlphttp/Safe-name_01"
			_, findings, _ := bytes.Cut(named.Text(), []byte("\nOperational findings"))
			if bytes.Contains(named.Text(), []byte(name)) != want || bytes.Contains(findings, []byte(name)) != want || bytes.Contains(redacted.Text(), []byte(name)) {
				t.Fatal("component ID visibility violates opt-in validation")
			}
			if bytes.Contains(named.Text(), []byte("127.0.0.1")) || bytes.Contains(named.Text(), []byte("/v1/logs")) {
				t.Fatal("opt-in exposed a destination label")
			}
			redactedJSON, err := redacted.JSON()
			if err != nil {
				t.Fatal(err)
			}
			namedJSON, err := named.JSON()
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(redactedJSON, namedJSON) || bytes.Contains(namedJSON, []byte(name)) {
				t.Fatal("name leaked into JSON projection")
			}
		})
	}
}

func TestInspectOverviewPreservesUnknowns(t *testing.T) {
	result := overviewFixtureResult(t)
	// Valid latest queue point after a capacity change has no occupancy trend.
	result.Samples[1].Families[metrics.QueueCapacityFamily].Metric[0].Gauge.Value = proto.Float64(8)
	delete(result.Samples[1].Families, "otelcol_exporter_sent_log_records")
	r := NewInspectOverview(result, 5*time.Second, "", false)
	text := string(r.Text())
	for _, want := range []string{"4/8 queue_units (50% occupied)", "Occupancy change: unknown", "queue_capacity_changed", "missing_metric_family", "insufficient_interval"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
	for _, s := range result.Samples {
		for _, l := range s.Families["target_info"].Metric[0].Label {
			if l.GetName() == "service_version" {
				l.Value = proto.String("unchecked-private-version")
			}
		}
	}
	r = NewInspectOverview(result, 5*time.Second, "0.166.0", false)
	text = string(r.Text())
	_, overviewText, ok := strings.Cut(text, "\nOperational overview")
	if !ok || strings.Contains(overviewText, "unchecked-private-version") || !strings.Contains(overviewText, "unsupported_source_profile") {
		t.Fatal("overview leaked metadata or trusted claimed release")
	}
	data, err := json.Marshal(r.OperationalOverview)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte("unchecked-private-version")) {
		t.Fatal("overview JSON leaked metadata")
	}
}

func TestInspectOperationalFindingsKeepOrdinalsAndPrivateLabelsSeparate(t *testing.T) {
	result := overviewFixtureResult(t)
	for _, s := range result.Samples {
		f := s.Families["otelcol_exporter_enqueue_failed_log_records"].Metric[0]
		for _, l := range f.Label {
			if l.GetName() == "exporter" {
				l.Value = proto.String("otlphttp/A-finding-only")
			}
		}
		f.Label = append(f.Label, &dto.LabelPair{Name: proto.String("private_label_key"), Value: proto.String("private-label-value")})
	}
	r := NewInspectOverview(result, 5*time.Second, "", true)
	for _, f := range r.OperationalOverview.Findings {
		switch f.ID {
		case "RUN001":
			if f.Component != "exporter#1" {
				t.Fatalf("existing observation ordinal changed: %s", f.Component)
			}
		case "RUN002":
			if f.Component != "exporter#2" || len(f.Context) != 0 || f.Evidence.Value != 92 {
				t.Fatalf("incorrect failure identity or attached unrelated context: %+v", f)
			}
		}
	}
	if len(r.OperationalOverview.Findings) != 4 {
		t.Fatal("wrong number of findings")
	}
	data, err := r.JSON()
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{"private_label_key", "private-label-value", "InvalidArgument", "127.0.0.1", "/v1/logs", "fixture-instance"} {
		if bytes.Contains(data, []byte(private)) || bytes.Contains(r.Text(), []byte(private)) {
			t.Fatalf("private label leaked: %q", private)
		}
	}
	if bytes.Contains(data, []byte("A-finding-only")) || !bytes.Contains(r.Text(), []byte("A-finding-only")) {
		t.Fatal("finding component name did not follow text-only opt-in")
	}
}

func TestInspectOperationalCoverageDistinguishesZeroAndAbsent(t *testing.T) {
	for _, release := range []string{"0.144.0", "0.166.0"} {
		t.Run(release, func(t *testing.T) {
			r := NewInspectOverview(overviewFixturePair(t, release, "healthy"), 5*time.Second, "", false)
			o := r.OperationalOverview
			if o.FindingState != "insufficient_evidence" || len(o.Findings) != 0 || o.MemoryPressure != "unknown" || o.ProcessorBottleneck != "unknown" {
				t.Fatalf("partial baseline misrepresented: %+v", o)
			}
			zero := map[string]bool{}
			for _, c := range o.FindingCoverage {
				if len(c.Targets) != 1 {
					t.Fatalf("missing per-component coverage: %+v", c)
				}
				zero[string(c.ID)] = c.Targets[0].ZeroDelta != nil
			}
			if !zero["RUN004"] || zero["RUN002"] || zero["RUN003"] != (release == "0.144.0") {
				t.Fatalf("lost distinction between zero and absent: %v", zero)
			}
		})
	}
}

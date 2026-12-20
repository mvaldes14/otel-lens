package report

import (
	"bytes"
	"encoding/json"
	"math"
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

func durationReportFixture(t *testing.T) metrics.Result {
	t.Helper()
	var result metrics.Result
	for i, name := range []string{"1.prom", "2.prom"} {
		body, err := os.ReadFile(filepath.Join("..", "..", "testdata", "runtime", "processor-duration", "contrib-0.166.0", name))
		if err != nil {
			t.Fatal(err)
		}
		parser := expfmt.NewTextParser(model.LegacyValidation)
		families, err := parser.TextToMetricFamilies(bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		slot := time.Date(2026, 1, 1, 0, 0, 5*i, 0, time.UTC)
		result.Samples = append(result.Samples, metrics.Sample{Slot: slot, CapturedAt: slot.Add(time.Duration(i+1) * 250 * time.Millisecond), Families: families})
	}
	return result
}

func TestProcessorDurationProjection(t *testing.T) {
	const family = "otelcol_processor_internal_duration"
	r := durationReportFixture(t)
	for i, sample := range r.Samples {
		for _, m := range sample.Families[family].Metric {
			m.Label = append(m.Label, &dto.LabelPair{Name: proto.String("route"), Value: proto.String("private-route")})
			var processor *dto.LabelPair
			var signal string
			for _, l := range m.Label {
				switch l.GetName() {
				case "processor":
					processor = l
				case "otel_signal":
					signal = l.GetValue()
				}
			}
			if signal == "traces" {
				processor.Value = proto.String("resource/unsafe.private")
			}
			if signal == "logs" {
				// Nine operations in the (0, 5] bucket and one in +Inf.
				for _, b := range m.Histogram.Bucket {
					if b.GetUpperBound() > 0 {
						count := uint64(i * 9)
						if math.IsInf(b.GetUpperBound(), 1) {
							count = uint64(i * 10)
						}
						b.CumulativeCount = proto.Uint64(count)
					}
				}
				m.Histogram.SampleCount = proto.Uint64(uint64(i * 10))
				m.Histogram.SampleSum = proto.Float64(float64(i * 10018))
			}
		}
	}
	plain := NewInspectOverview(r, failureCadence, "99.0.0", false)
	named := NewInspectOverview(r, failureCadence, "99.0.0", true)
	if named.MeetsThreshold("info") || plain.OperationalOverview.StageLatency != "not_measured" || plain.OperationalOverview.ProcessorOperation != "unknown" {
		t.Fatal("evidence changed severity or legacy overview fields")
	}
	data := inspectOverviewJSON(t, plain)
	if !bytes.Equal(data, inspectOverviewJSON(t, named)) {
		t.Fatal("name opt-in affected JSON")
	}
	var decoded struct {
		Overview operationalOverview `json:"operational_overview"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	groups := decoded.Overview.ProcessorDuration
	if len(groups) != 3 || groups[0].Signal != "logs" || groups[0].Unit != "seconds" || groups[0].Scope != "component" || groups[0].Role != "processor" || len(groups[0].Series) != 1 {
		t.Fatalf("unexpected JSON groups: %+v", groups)
	}
	series := groups[0].Series[0]
	interval := series.Interval
	if series.Component != "processor#1" || series.Label != "series#1" || series.Metric != family || interval == nil || interval.EstimatedP95 != nil ||
		interval.EstimatedP50 == nil || *interval.EstimatedP50 != 5*(5.0/9) || interval.Operations != 10 ||
		interval.From != r.Samples[0].CapturedAt || interval.Through != r.Samples[1].CapturedAt {
		t.Fatalf("unexpected individual estimates/window: %+v, %+v", series, interval)
	}
	for _, output := range [][]byte{plain.TerminalText(0, true), plain.TerminalText(80, true), named.TerminalText(0, true), data} {
		for _, secret := range []string{"private-route", "unsafe.private", "fixture-instance"} {
			if bytes.Contains(output, []byte(secret)) {
				t.Fatalf("leaked %q", secret)
			}
		}
	}
	if bytes.Contains(plain.TerminalText(0, true), []byte("resource/fixture")) || bytes.Contains(data, []byte("resource/fixture")) ||
		!bytes.Contains(named.TerminalText(0, true), []byte(`("resource/fixture")`)) {
		t.Fatal("processor name did not obey text opt-in")
	}
	for _, verbose := range []bool{true} {
		text := terminalWords(plain.TerminalText(80, verbose))
		for _, want := range []string{"Processor helper duration (bucket estimates, seconds)", "[logs]: P50 2.77778s; P95 —; 10 operations",
			"2026-01-01T00:00:00.25Z to 2026-01-01T00:00:05.5Z", "p95 unbounded or invalid"} {
			if !strings.Contains(text, want) {
				t.Errorf("verbose=%t missing %q", verbose, want)
			}
		}
	}
	legacy := NewRuntimeDiagnose(Audit{}, r, failureCadence, "")
	legacyJSON, err := legacy.JSON()
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(legacyJSON, []byte(`"processor_duration"`)) || bytes.Contains(legacy.Text(), []byte(processorDurationScope)) {
		t.Fatal("duration leaked into diagnose")
	}
}

func TestProcessorDurationDoesNotUseHTTPOrUninstrumentedProcessors(t *testing.T) {
	r := durationReportFixture(t)
	for _, s := range r.Samples {
		const family = "otelcol_processor_internal_duration"
		// Even matching labels cannot make an HTTP histogram processor evidence.
		http := s.Families[family]
		delete(s.Families, family)
		http.Name = proto.String("http_server_request_duration_seconds")
		http.Help = proto.String("Duration of HTTP server requests.")
		s.Families[http.GetName()] = http
	}
	withHTTP := NewInspectOverview(r, failureCadence, "", true)
	for _, s := range r.Samples {
		delete(s.Families, "http_server_request_duration_seconds")
	}
	for _, g := range withHTTP.OperationalOverview.ProcessorDuration {
		if len(g.Series) != 0 || g.Next == "" {
			t.Fatalf("unavailable evidence incorrectly measured: %+v", g)
		}
	}
	withoutHTTP := NewInspectOverview(r, failureCadence, "", true)
	if !bytes.Equal(inspectOverviewJSON(t, withHTTP), inspectOverviewJSON(t, withoutHTTP)) {
		t.Fatal("HTTP duration affected the standalone report")
	}
	if text := terminalWords(withHTTP.TerminalText(0, true)); !strings.Contains(text, "at detailed telemetry") || strings.Contains(text, "resource/fixture") {
		t.Fatalf("missing guidance or exposed a name without compatible evidence: %s", text)
	}
}

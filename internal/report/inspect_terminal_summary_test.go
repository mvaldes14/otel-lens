package report

import (
	"strings"
	"testing"
	"time"

	"github.com/mvaldes14/otel-lens/internal/metrics"
	dto "github.com/prometheus/client_model/go"
	"google.golang.org/protobuf/proto"
)

func TestInspectSummaryUsesFullWindowAverageAndPeak(t *testing.T) {
	result := overviewFixturePair(t, "0.166.0", "healthy")
	third := metrics.Sample{Slot: result.Samples[1].Slot.Add(5 * time.Second), CapturedAt: result.Samples[1].CapturedAt.Add(5 * time.Second)}
	third.Families = make(map[string]*dto.MetricFamily, len(result.Samples[1].Families))
	for name, family := range result.Samples[1].Families {
		third.Families[name] = proto.CloneOf(family)
	}
	const accepted = "otelcol_receiver_accepted_log_records"
	for _, m := range third.Families[accepted].Metric {
		for _, label := range m.Label {
			if label.GetName() == "receiver" {
				m.Counter.Value = proto.Float64(179)
			}
		}
	}
	result.Samples = append(result.Samples, third)

	r := NewInspectOverview(result, 5*time.Second, "", false)
	text := terminalWords(r.Text())
	// Intervals are 19.8/s then 8/s; the valid-window average is 13.9/s and
	// the peak is the earlier interval, not the latest 8/s sample.
	if !strings.Contains(text, "avg 13.9 log records/s / peak 19.8 log records/s") {
		t.Fatalf("summary did not use the full valid window:\n%s", text)
	}
	if strings.Contains(text, "T00:") {
		t.Fatalf("default summary leaked exact timestamps:\n%s", text)
	}
}

func TestInspectSummaryNamesAvoidOrdinals(t *testing.T) {
	result := overviewFixturePair(t, "0.166.0", "healthy")
	named := NewInspectOverview(result, 5*time.Second, "", true)
	text := terminalWords(named.Text())
	if !strings.Contains(text, `"otlp"`) {
		t.Fatalf("named summary omitted verified component ID:\n%s", text)
	}
	if strings.Contains(text, `receiver#1 series#1 ("otlp")`) {
		t.Fatalf("named summary retained redundant ordinals:\n%s", text)
	}
	if !strings.Contains(text, "zero/inactive observations omitted") {
		t.Fatalf("summary did not report suppressed zero observations:\n%s", text)
	}
}

func TestInspectSummaryKeepsVerboseEvidence(t *testing.T) {
	result := overviewFixtureResult(t)
	plain := NewInspectOverview(result, 5*time.Second, "", false)
	summary := terminalWords(plain.Text())
	verbose := terminalWords(plain.TerminalText(80, true))
	for _, want := range []string{"OTEL LENS / INSPECT", "SUMMARY", "LIMITATIONS", "Use --verbose"} {
		if !strings.Contains(summary, want) {
			t.Errorf("summary missing %q: %s", want, summary)
		}
	}
	for _, want := range []string{"MEASURED OBSERVATIONS", "CHECK COVERAGE DETAILS", "Observed: " + terminalWindow(plain.Window)} {
		if !strings.Contains(verbose, want) {
			t.Errorf("verbose lost %q", want)
		}
	}
	if len(summary) >= len(verbose) {
		t.Fatalf("summary is not shorter than verbose evidence: summary=%d verbose=%d", len(summary), len(verbose))
	}
}

func TestInspectSummaryCombinesProcessorDirections(t *testing.T) {
	r := NewInspectOverview(processorReportFixture(t, "helper"), 5*time.Second, "", false)
	text := terminalWords(r.Text())
	if !strings.Contains(text, "processor#1 series#1 [logs]: in avg 0.8 log records/s / peak 0.8 log records/s / out avg 0.8 log records/s / peak 0.8 log records/s") {
		t.Fatalf("matched processor directions were not combined:\n%s", text)
	}
	if strings.Count(text, "processor#1 series#1 [logs]") != 1 {
		t.Fatalf("processor direction was duplicated:\n%s", text)
	}
}

func TestInspectSummaryCombinesBatchObservations(t *testing.T) {
	r := NewInspectOverview(batchReportFixture(t), batchReportCadence, "", false)
	text := terminalWords(r.Text())
	for _, want := range []string{
		"processor#1: 1 timeout-path send · 1 size-path send · 2 metadata combinations",
		"processor#2: 0 size-path sends · 1 metadata combination",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in batch summary:\n%s", want, text)
		}
	}
}

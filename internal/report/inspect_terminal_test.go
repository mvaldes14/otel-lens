package report

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/mvaldes14/otel-lens/internal/metrics"
	dto "github.com/prometheus/client_model/go"
	"google.golang.org/protobuf/proto"
)

func TestInspectTerminalHealthyAndPartialGoldens(t *testing.T) {
	for _, scenario := range []string{"healthy", "partial"} {
		t.Run(scenario, func(t *testing.T) {
			result := overviewFixturePair(t, "0.144.0", "healthy")
			if scenario == "partial" {
				result = overviewFixtureResult(t)
				// Retain a sustained queue finding and an observed zero enqueue
				// delta. The send delta is unknown, not another zero.
				result.Samples[1].Families[enqueueFamily].Metric[0].Counter.Value = result.Samples[0].Families[enqueueFamily].Metric[0].Counter.Value
				for _, s := range result.Samples {
					delete(s.Families, sendFamily)
					delete(s.Families, "otelcol_receiver_refused_log_records")
				}
				result.Diagnostics = append(result.Diagnostics, metrics.Diagnostic{
					Slot: result.Samples[1].Slot.Add(5 * time.Second), Status: metrics.StatusMalformed,
				})
			}
			r := NewInspectOverview(result, 5*time.Second, "", false)
			text := r.Text()
			if scenario == "healthy" && (r.MeetsThreshold("warning") || !strings.Contains(string(text), "No supported findings")) {
				t.Fatal("no-finding report rendered a finding")
			}
			if scenario == "partial" && (!r.MeetsThreshold("warning") || !strings.Contains(string(text), "WARNING Sustained queue pressure")) {
				t.Fatal("partial report hid a real finding")
			}
			assertInspectTextGolden(t, "inspect-terminal-"+scenario, text)
			if scenario == "healthy" {
				assertInspectTextGolden(t, "inspect-terminal-healthy-verbose-80", r.TerminalText(80, true))
			} else {
				assertInspectTextGolden(t, "inspect-terminal-partial-verbose-120", r.TerminalText(120, true))
			}
			if !bytes.Equal(text, r.TerminalText(80, false)) {
				t.Fatal("piped fallback differs from 80-column default")
			}
			for _, width := range []int{42, 80, 120} {
				compact, verbose := r.TerminalText(width, false), r.TerminalText(width, true)
				assertInspectWidth(t, compact, width)
				assertInspectWidth(t, verbose, width)
				if bytes.Count(compact, []byte("\n")) >= bytes.Count(verbose, []byte("\n")) {
					t.Errorf("compact view has at least as many lines as verbose at %d columns", width)
				}
				if bytes.Contains(compact, []byte("CHECK COVERAGE DETAILS")) ||
					!strings.Contains(terminalWords(verbose), "Observed: "+terminalWindow(r.Window)) {
					t.Errorf("wrong detail mode at %d columns", width)
				}
			}
		})
	}
}

func TestInspectTerminalLinksQueueFindingByEvidenceNotOrdinal(t *testing.T) {
	result := overviewFixtureResult(t)
	for _, sample := range result.Samples {
		// A metrics exporter comes before the logs exporter in the overview.
		// Both have RUN001 target exporter#1 in their own signal.
		for _, family := range []string{metrics.QueueSizeFamily, metrics.QueueCapacityFamily} {
			f := sample.Families[family]
			row := proto.CloneOf(f.Metric[0])
			for _, label := range row.Label {
				switch label.GetName() {
				case "exporter":
					label.Value = proto.String("aaa/private")
				case "data_type":
					label.Value = proto.String("metrics")
				}
			}
			f.Metric = append(f.Metric, row)
		}
	}
	r := NewInspectOverview(result, 5*time.Second, "", false)
	text := string(r.TerminalText(0, true))
	if !strings.Contains(text, "Sustained queue pressure [logs]: exporter#2 series#1 (RUN001)") ||
		!strings.Contains(text, "Sustained queue pressure [metrics]: exporter#1 series#1 (RUN001)") ||
		len(r.Exporters) != 1 || r.Exporters[0].Label != "exporter#1" {
		t.Fatalf("queue finding used the wrong ordinal:\n%s", text)
	}
	if strings.Contains(text, "aaa/private") {
		t.Fatal("queue attribution leaked a component name")
	}
	namedReport := NewInspectOverview(result, 5*time.Second, "", true)
	for _, verbose := range []bool{true} {
		named := string(namedReport.TerminalText(80, verbose))
		if !strings.Contains(named, `Sustained queue pressure [logs]: exporter#2 series#1 ("otlphttp/fixture")`) ||
			!strings.Contains(named, `Sustained queue pressure [metrics]: exporter#1 series#1 ("aaa/private")`) {
			t.Fatalf("opt-in names followed ordinals rather than matched queue evidence (verbose=%t):\n%s", verbose, named)
		}
	}
}

func TestInspectTerminalDoesNotAggregateThroughput(t *testing.T) {
	result := overviewFixtureResult(t)
	const sent = "otelcol_exporter_sent_log_records"
	for i, s := range result.Samples {
		f := s.Families[sent]
		extra := proto.CloneOf(f.Metric[0])
		extra.Label = append(extra.Label, &dto.LabelPair{Name: proto.String("route"), Value: proto.String("private")})
		extra.Counter.Value = proto.Float64(float64(10 * i))
		f.Metric = append(f.Metric, extra)
		if i == 1 {
			late := proto.CloneOf(extra)
			setInvestigationLabel(late, "route", "unmeasured-private")
			f.Metric = append(f.Metric, late)
		}
	}
	r := NewInspectOverview(result, 5*time.Second, "", false)
	text := terminalWords(r.TerminalText(0, true))
	if !strings.Contains(text, "logs sent (exporter#1 series#1): 2 log records/s") ||
		!strings.Contains(text, "logs sent (exporter#1 series#3): 0 log records/s") || strings.Contains(text, "private") {
		t.Fatalf("verbose rendering aggregated series or leaked labels:\n%s", text)
	}

	for _, want := range []string{": 0 log records/s", ": 2 log records/s", "exporter#1 series#2: unknown", "accepted and sent are not paired"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q from terminal throughput:\n%s", want, text)
		}
	}
	if strings.Contains(text, "private") {
		t.Fatal("throughput table exposed a private label")
	}
	assertInspectTextGolden(t, "inspect-terminal-multiseries", r.Text())
	compact := terminalWords(r.Text())
	for _, want := range []string{"exporter#1 series#1", "exporter#1 series#3", "0"} {
		if !strings.Contains(compact, want) {
			t.Errorf("compact throughput lost distinct series or measured zero %q: %s", want, compact)
		}
	}
}

func TestInspectTerminalInsufficientEvidenceGolden(t *testing.T) {
	r := NewInspectOverview(metrics.Result{}, 5*time.Second, "", false)
	text := r.Text()
	assertInspectTextGolden(t, "inspect-terminal-insufficient-evidence", text)
	for _, required := range []string{"No supported findings · Partial coverage", "Queues unavailable", "Refusals       Unavailable"} {
		if !strings.Contains(string(text), required) {
			t.Fatalf("insufficient scope not explicit (%q):\n%s", required, text)
		}
	}
}

func TestInspectTerminalHighComponentCountGolden(t *testing.T) {
	result := overviewFixturePair(t, "0.166.0", "healthy")
	const family = "otelcol_receiver_accepted_log_records"
	for i, sample := range result.Samples {
		base := sample.Families[family].Metric[0]
		for n := 0; n < 12; n++ {
			metric := proto.CloneOf(base)
			setInvestigationLabel(metric, "receiver", fmt.Sprintf("receiver-%02d", n))
			metric.Counter.Value = proto.Float64(float64(10*n + i*5))
			sample.Families[family].Metric = append(sample.Families[family].Metric, metric)
		}
	}
	r := NewInspectOverview(result, 5*time.Second, "", false)
	text := r.Text()
	assertInspectTextGolden(t, "inspect-terminal-many-components", text)
	assertInspectWidth(t, text, 80)
}

func terminalWords(text []byte) string { return strings.Join(strings.Fields(string(text)), " ") }

func TestInspectTerminalNoFindingStillMeasuresGrowthAndZero(t *testing.T) {
	result := overviewFixturePair(t, "0.166.0", "healthy")
	result.Samples[1].Families[metrics.QueueSizeFamily].Metric[0].Gauge.Value = proto.Float64(1)
	r := NewInspectOverview(result, 5*time.Second, "", false)
	summary := terminalWords(r.Text())
	for _, want := range []string{"No supported findings", "BACKPRESSURE", "COVERAGE"} {
		if !strings.Contains(summary, want) {
			t.Errorf("summary missing %q in %s", want, summary)
		}
	}
	verbose := terminalWords(r.TerminalText(80, true))
	for _, want := range []string{"No findings in sampled evidence; this is not a health assessment.",
		"25% (1/4)", "+0.2 queue units/s", "0 requests", "sampled", "Counter checks unknown (missing counter family)"} {
		if !strings.Contains(verbose, want) {
			t.Errorf("verbose missing %q in %s", want, verbose)
		}
	}
	if r.MeetsThreshold("warning") || strings.Contains(summary, "requires attention") {
		t.Fatal("below-threshold growth was promoted to a finding")
	}
}

func TestInspectTerminalLongOptInNamesFitWithoutLeakingPrivateLabels(t *testing.T) {
	result := overviewFixtureResult(t)
	longID := "otlphttp/" + strings.Repeat("Safe_", 23) + "abcd" // max allowed 128 bytes
	invalidID := "otlphttp/" + strings.Repeat("redacted", 15) + "."
	const secretRoute = "PRIVATE_ROUTE"
	for _, s := range result.Samples {
		for _, name := range []string{metrics.QueueSizeFamily, metrics.QueueCapacityFamily} {
			f := s.Families[name]
			setInvestigationLabel(f.Metric[0], "exporter", longID)
			f.Metric[0].Label = append(f.Metric[0].Label, &dto.LabelPair{Name: proto.String("route"), Value: proto.String(secretRoute)})
			f.Metric = append(f.Metric, proto.CloneOf(f.Metric[0]))
			setInvestigationLabel(f.Metric[1], "exporter", invalidID)
		}
	}
	for _, named := range []bool{false, true} {
		r := NewInspectOverview(result, 5*time.Second, "", named)
		for _, width := range []int{0, 42, 80, 120} {
			for _, verbose := range []bool{false, true} {
				t.Run(fmt.Sprintf("named=%t/width=%d/verbose=%t", named, width, verbose), func(t *testing.T) {
					text := r.TerminalText(width, verbose)
					if width == 0 {
						assertInspectWidth(t, text, 80)
					} else {
						assertInspectWidth(t, text, width)
					}
					unwrapped := strings.Join(strings.Fields(string(text)), "")
					if strings.Contains(unwrapped, longID) != named || strings.Contains(unwrapped, invalidID) || strings.Contains(unwrapped, secretRoute) {
						t.Fatalf("name wrapping or redaction failed:\n%s", text)
					}
				})
			}
		}
	}
}

func assertInspectWidth(t *testing.T, text []byte, width int) {
	t.Helper()
	if bytes.ContainsAny(text, "\x1b\t\r") || !utf8.Valid(text) {
		t.Fatalf("expected UTF-8 plain text at width %d: %q", width, text)
	}
	for _, line := range bytes.Split(text, []byte("\n")) {
		if n := utf8.RuneCount(line); n > width {
			t.Errorf("line has %d columns, want at most %d: %q", n, width, line)
		}
	}
}

func assertInspectTextGolden(t *testing.T, name string, text []byte) {
	t.Helper()
	path := filepath.Join("..", "..", "testdata", "runtime", name+".golden.text")
	if *updateOverview {
		if err := os.WriteFile(path, text, 0644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(text, want) {
		t.Errorf("terminal output differs from %s:\n%s", path, text)
	}
}

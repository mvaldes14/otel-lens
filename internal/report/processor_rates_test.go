package report

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mvaldes14/otel-lens/internal/metrics"
	dto "github.com/prometheus/client_model/go"
	"github.com/prometheus/common/expfmt"
	"github.com/prometheus/common/model"
	"google.golang.org/protobuf/proto"
)

func processorReportFixture(t *testing.T, mode string) metrics.Result {
	t.Helper()
	var result metrics.Result
	for i, file := range []string{"1.prom", "2.prom"} {
		path := filepath.Join("..", "..", "testdata", "runtime", "processor-items", "contrib-0.166.0-"+mode, file)
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		p := expfmt.NewTextParser(model.LegacyValidation)
		families, err := p.TextToMetricFamilies(bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		at := time.Date(2026, 1, 1, 0, 0, i*5, 0, time.UTC)
		result.Samples = append(result.Samples, metrics.Sample{Slot: at, CapturedAt: at, Families: families})
	}
	return result
}

func TestProcessorRateProjectionRedactsAndKeepsLegacyFields(t *testing.T) {
	r := processorReportFixture(t, "helper")
	const outgoing = "otelcol_processor_outgoing_items"
	// A measured zero across both slots and a second, unsupported-for-display
	// component ID with only one point. Their rates must not be combined.
	row := r.Samples[1].Families[outgoing].Metric[0]
	row.Counter.Value = proto.Float64(2)
	extra := proto.CloneOf(row)
	for _, l := range extra.Label {
		if l.GetName() == "processor" {
			l.Value = proto.String("resource/unsafe.private")
		}
	}
	extra.Label = append(extra.Label, &dto.LabelPair{Name: proto.String("route"), Value: proto.String("private-route")})
	r.Samples[1].Families[outgoing].Metric = append(r.Samples[1].Families[outgoing].Metric, extra)
	plain := NewInspectOverview(r, 5*time.Second, "99.0.0", false)
	opt := NewInspectOverview(r, 5*time.Second, "99.0.0", true)
	verbose := plain.TerminalText(80, true)
	for _, want := range []string{
		"Processor helper rates", "logs incoming (processor#1 series#1): 0.8 log records/s",
		"logs outgoing (processor#1 series#1): 0 log records/s", "metrics outgoing (processor#1 series#1): 1.2 metric points/s",
		"traces outgoing (processor#1 series#1): 1.6 spans/s", "processor#2 series#2: unknown",
		"Directions are independent. Unlisted processors are unmeasured.", "2026-01-01T00:00:00Z to 2026-01-01T00:00:05Z",
	} {
		if !strings.Contains(terminalWords(verbose), want) {
			t.Errorf("missing %q in verbose text:\n%s", want, verbose)
		}
	}
	for _, forbidden := range []string{"resource/fixture", "unsafe.private", "private-route", "fixture-instance"} {
		if strings.Contains(string(plain.TerminalText(0, true)), forbidden) {
			t.Fatalf("default text leaks %q", forbidden)
		}
	}
	if text := string(opt.TerminalText(0, true)); !strings.Contains(text, `logs incoming (processor#1 series#1 ("resource/fixture")): 0.8 log records/s`) || strings.Contains(text, "private") {
		t.Fatalf("opt-in failed allowlist/redaction:\n%s", text)
	}
	data, err := opt.JSON()
	if err != nil {
		t.Fatal(err)
	}
	var report struct {
		SchemaVersion int                 `json:"schema_version"`
		Overview      operationalOverview `json:"operational_overview"`
	}
	if err := json.Unmarshal(data, &report); err != nil {
		t.Fatal(err)
	}
	if report.SchemaVersion != 1 || report.Overview.ProcessorOperation != "unknown" || report.Overview.PipelineIdentity != "unverified" ||
		len(report.Overview.ProcessorItemRates) != 6 || opt.MeetsThreshold("info") || bytes.Contains(data, []byte("resource/")) ||
		bytes.Contains(data, []byte("private")) || bytes.Contains(data, []byte("fixture-instance")) {
		t.Fatalf("bad v1 contract or JSON redaction:\n%s", data)
	}
	logOut := report.Overview.ProcessorItemRates[1]
	if logOut.Kind != metrics.ProcessorOutgoing || logOut.Scope != "component" || logOut.Role != "processor" ||
		logOut.Signal != "logs" || logOut.Unit != "log_records/s" || len(logOut.Series) != 2 ||
		logOut.Series[0].State != "observed" || logOut.Series[0].Rate == nil || logOut.Series[0].Rate.Value != 0 ||
		logOut.Series[1].State != "unknown" || logOut.Series[1].Rate != nil {
		t.Fatalf("zero and unavailable are not distinct: %+v", logOut)
	}
	for _, g := range report.Overview.Groups {
		if g.Role == "processor" {
			t.Fatal("legacy overview groups changed")
		}
	}
	legacy := NewRuntimeDiagnose(Audit{}, r, 5*time.Second, "")
	legacyJSON, err := legacy.JSON()
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(legacyJSON, []byte("processor_item_rates")) || bytes.Contains(legacy.Text(), []byte("PROCESSORS (helper item rates)")) {
		t.Fatal("standalone projection leaked into diagnose")
	}
}

func TestProcessorRateProjectionKeepsIndependentWindows(t *testing.T) {
	r := processorReportFixture(t, "helper")
	second := r.Samples[1]
	third := metrics.Sample{
		Slot: second.Slot.Add(5 * time.Second), CapturedAt: second.CapturedAt.Add(5 * time.Second),
		Families: make(map[string]*dto.MetricFamily, len(second.Families)),
	}
	for name, family := range second.Families {
		third.Families[name] = proto.CloneOf(family)
	}
	third.Families["otelcol_processor_incoming_items"].Metric[0].Counter.Value = proto.Float64(1)
	third.Families["otelcol_processor_outgoing_items"].Metric[0].Counter.Value = proto.Float64(26)
	r.Samples = append(r.Samples, third)

	report := NewInspectOverview(r, 5*time.Second, "", false)
	groups := report.OperationalOverview.ProcessorItemRates
	in, out := groups[0].Series[0], groups[1].Series[0]
	if in.Rate == nil || in.Rate.Value != 0.8 || !in.Rate.From.Equal(r.Samples[0].CapturedAt) ||
		!in.Rate.Through.Equal(second.CapturedAt) || !in.stale() || !slices.Contains(in.Gaps, "counter_reset") {
		t.Fatalf("expected older incoming rate and reset gap: %+v", in)
	}
	if out.Rate == nil || out.Rate.Value != 4 || !out.Rate.From.Equal(second.CapturedAt) ||
		!out.Rate.Through.Equal(third.CapturedAt) || out.stale() || len(out.Gaps) != 0 {
		t.Fatalf("expected fresh independent outgoing rate: %+v", out)
	}
	text := string(report.TerminalText(0, true))
	if !strings.Contains(text, "logs incoming (processor#1 series#1): 0.8 log records/s*") ||
		!strings.Contains(text, "logs outgoing (processor#1 series#1): 4 log records/s ·") {
		t.Fatalf("text did not distinguish stale from fresh processor evidence:\n%s", text)
	}
}

func TestProcessorRateProjectionShowsNonEmittingCoverage(t *testing.T) {
	r := NewInspectOverview(processorReportFixture(t, "batch"), 5*time.Second, "", true)
	text := string(r.TerminalText(0, true))
	if !strings.Contains(text, "Processor helper rates unknown (missing metric family)") || strings.Contains(text, "Processor helper rates\n") {
		t.Fatalf("expected unavailable coverage, not a batch attribution:\n%s", text)
	}
	for _, g := range r.OperationalOverview.ProcessorItemRates {
		if len(g.Series) != 0 {
			t.Fatalf("non-emitting processor gained a rate: %+v", g)
		}
	}
}

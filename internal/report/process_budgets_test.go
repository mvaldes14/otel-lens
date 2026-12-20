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
	"google.golang.org/protobuf/proto"
)

const (
	budgetCadence = 5 * time.Second
	processCPU    = "otelcol_process_cpu_seconds"
	processRSS    = "otelcol_process_memory_rss"
)

func budgetSeries(r InspectOverview, kind metrics.OverviewKind) []overviewSeries {
	for _, group := range r.OperationalOverview.Groups {
		if group.Kind == kind {
			return group.Series
		}
	}
	return nil
}

func TestInspectProcessBudgetWindowsAndGoldens(t *testing.T) {
	result := overviewProcessFixturePair(t)
	third := overviewProcessFixturePair(t).Samples[1]
	third.Slot = third.Slot.Add(budgetCadence)
	third.CapturedAt = third.Slot.Add(time.Second) // second interval is 6s, not 5s
	result.Samples = append(result.Samples, third)
	for i, s := range result.Samples {
		s.Families[processCPU].Metric[0].Counter.Value = proto.Float64([]float64{0, 10, 11}[i])
		s.Families[processRSS].Metric[0].Gauge.Value = proto.Float64([]float64{512, 4096, 1536}[i])
	}
	r := NewInspectOverviewWithBudgets(result, budgetCadence, "", false, ProcessBudgets{CPUCores: 1, MemoryBytes: 2048})
	cpu, rss := budgetSeries(r, metrics.ProcessCPU)[0], budgetSeries(r, metrics.ProcessRSS)[0]
	t0, t1, t2 := result.Samples[0].CapturedAt, result.Samples[1].CapturedAt, third.CapturedAt
	if cpu.CPUAverage.Value != 1 || cpu.CPUAverage.From != t0 || cpu.CPUAverage.Through != t2 ||
		cpu.CPUPeak.Value != 2 || cpu.CPUPeak.From != t0 || cpu.CPUPeak.Through != t1 ||
		rss.Instant.Value != 1536 || rss.RSSGrowth.Value != 1024 || rss.RSSGrowth.Budget != nil ||
		rss.RSSPeak.Value != 4096 || rss.RSSPeak.At != t1 || rss.RSSPeak.From != t0 || rss.RSSPeak.Through != t2 {
		t.Fatalf("incorrect process windows: CPU %+v RSS %+v", cpu, rss)
	}
	for _, tc := range []struct {
		name string
		got  *budgetComparison
		used float64
		left json.Number
	}{
		{"average", cpu.CPUAverage.Budget, 100, "0"},
		{"interval peak", cpu.CPUPeak.Budget, 200, "-1"},
		{"sampled RSS peak", rss.RSSPeak.Budget, 200, "-2048"},
	} {
		if tc.got == nil || tc.got.UsedPercent == nil || *tc.got.UsedPercent != tc.used || tc.got.Headroom != tc.left {
			t.Errorf("%s: incorrect budget comparison %+v", tc.name, tc.got)
		}
	}
	if r.MeetsThreshold("info") || r.OperationalOverview.ResourceLimits != "unknown" {
		t.Fatal("comparison changed runtime finding gate or inferred enforced limits")
	}
	var jsonProjection struct {
		Budgets *overviewProcessBudgets `json:"process_budgets"`
		Process []overviewGroup         `json:"process_groups"`
	}
	// Golden only the budget and relevant process groups; all legacy fields
	// and the no-budget projection have their own whole-report goldens.
	jsonProjection.Budgets = r.OperationalOverview.ProcessBudgets
	for _, g := range r.OperationalOverview.Groups {
		if g.Kind == metrics.ProcessCPU || g.Kind == metrics.ProcessRSS {
			jsonProjection.Process = append(jsonProjection.Process, g)
		}
	}
	data, err := json.MarshalIndent(jsonProjection, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	text := r.TerminalText(80, true)
	start := bytes.Index(text, []byte("Process (instance scope)"))
	end := bytes.Index(text, []byte("\nCOVERAGE LIMITATIONS"))
	if start < 0 || end <= start {
		t.Fatalf("missing terminal sections: %s", text)
	}
	for _, out := range []struct {
		ext  string
		body []byte
	}{{"text", text[start:end]}, {"json", append(data, '\n')}} {
		for _, private := range []string{"fixture-instance", "fixture-node", "fixture-cluster", "signoz-otel-collector", "service_instance_id"} {
			if bytes.Contains(out.body, []byte(private)) {
				t.Errorf("budget report exposed %q", private)
			}
		}
		path := filepath.Join("..", "..", "testdata", "runtime", "inspect-process-budgets.golden."+out.ext)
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
			t.Errorf("process budget %s differs from golden:\n%s", out.ext, out.body)
		}
	}
}

func TestInspectProcessBudgetUnavailable(t *testing.T) {
	for _, tc := range []struct {
		name             string
		mutate           func(*metrics.Result)
		wantCPU, wantRSS string
	}{
		{"missing CPU and RSS", func(r *metrics.Result) {
			for _, s := range r.Samples {
				delete(s.Families, processCPU)
				delete(s.Families, processRSS)
			}
		}, "no_fresh_process_observation", "no_fresh_process_observation"},
		{"stale after failed scrape", func(r *metrics.Result) {
			r.Diagnostics = []metrics.Diagnostic{{Slot: r.Samples[1].Slot.Add(budgetCadence), Status: metrics.StatusMalformed}}
		}, "no_fresh_process_observation", "no_fresh_process_observation"},
		{"CPU counter reset", func(r *metrics.Result) {
			r.Samples[1].Families[processCPU].Metric[0].Counter.Value = proto.Float64(0)
		}, "no_fresh_process_observation", ""},
		{"competing CPU series", func(r *metrics.Result) {
			f := r.Samples[1].Families[processCPU]
			other := proto.CloneOf(f.Metric[0])
			for _, label := range other.Label {
				if label.GetName() == "service_instance_id" {
					label.Value = proto.String("private-other-process")
				}
			}
			f.Metric = append(f.Metric, other)
		}, "ambiguous_process_source", ""},
		{"observed source switch without target_info", func(r *metrics.Result) {
			for _, s := range r.Samples {
				delete(s.Families, "target_info")
			}
			s := r.Samples[1]
			for _, f := range s.Families {
				for _, m := range f.Metric {
					for _, label := range m.Label {
						if label.GetName() == "service_instance_id" {
							label.Value = proto.String("private-other-process")
						}
					}
				}
			}
		}, "ambiguous_process_source", "ambiguous_process_source"},
		{"ambiguous target_info with scalar measurements", func(r *metrics.Result) {
			s := r.Samples[1]
			s.Families["target_info"].Metric = append(s.Families["target_info"].Metric, proto.CloneOf(s.Families["target_info"].Metric[0]))
			for _, s := range r.Samples {
				s.Families[processCPU].Metric[0].Label = nil
				s.Families[processRSS].Metric[0].Label = nil
			}
		}, "ambiguous_process_source", "ambiguous_process_source"},
		{"incompatible CPU units", func(r *metrics.Result) {
			r.Samples[1].Families[processCPU].Help = proto.String("Process CPU milliseconds")
		}, "no_fresh_process_observation", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := overviewProcessFixturePair(t)
			tc.mutate(&result)
			r := NewInspectOverviewWithBudgets(result, budgetCadence, "", false, ProcessBudgets{CPUCores: 1, MemoryBytes: 2048})
			b := r.OperationalOverview.ProcessBudgets
			if b.CPUGap != tc.wantCPU || b.MemoryGap != tc.wantRSS {
				t.Fatalf("budget gaps = %+v, want %q, %q", b, tc.wantCPU, tc.wantRSS)
			}
			for _, s := range budgetSeries(r, metrics.ProcessCPU) {
				if s.CPUAverage != nil && s.CPUAverage.Budget != nil || s.CPUPeak != nil && s.CPUPeak.Budget != nil {
					t.Fatal("CPU gap produced budget comparison")
				}
			}
			var compared bool
			for _, s := range budgetSeries(r, metrics.ProcessRSS) {
				compared = compared || (s.RSSPeak != nil && s.RSSPeak.Budget != nil)
			}
			if compared != (tc.wantRSS == "") {
				t.Fatal("RSS budget comparison did not follow independent evidence")
			}
			if text := string(r.TerminalText(0, true)); strings.Contains(text, "private-other-process") || !strings.Contains(text, "comparison unavailable") {
				t.Fatalf("missing redacted unavailable comparison: %s", text)
			}
		})
	}
}

func TestInspectProcessWindowsDoNotBridgeGapOrRestart(t *testing.T) {
	for _, interruption := range []string{"skipped slot", "missing metric", "uptime reset"} {
		t.Run(interruption, func(t *testing.T) {
			result := overviewProcessFixturePair(t)
			before := result.Samples[1].CapturedAt
			for i := 0; i < 3; i++ {
				s := overviewProcessFixturePair(t).Samples[1]
				s.Slot = before.Add(time.Duration(i+1) * budgetCadence)
				s.CapturedAt = s.Slot
				s.Families[processCPU].Metric[0].Counter.Value = proto.Float64(float64(i + 2))
				s.Families[processRSS].Metric[0].Gauge.Value = proto.Float64(float64(1024 * (i + 1)))
				if interruption == "uptime reset" {
					// Restart before the two samples used for the new run.
					s.Families["otelcol_process_uptime"].Metric[0].Counter.Value = proto.Float64([]float64{10, 0.1, 5.1}[i])
				} else if i == 0 {
					if interruption == "skipped slot" {
						result.Diagnostics = []metrics.Diagnostic{{Slot: s.Slot, Status: metrics.StatusMalformed}}
						continue
					}
					delete(s.Families, processCPU)
					delete(s.Families, processRSS)
				}
				result.Samples = append(result.Samples, s)
			}
			r := NewInspectOverviewWithBudgets(result, budgetCadence, "", false, ProcessBudgets{CPUCores: 1, MemoryBytes: 4096})
			from, through := before.Add(2*budgetCadence), before.Add(3*budgetCadence)
			for _, kind := range []metrics.OverviewKind{metrics.ProcessCPU, metrics.ProcessRSS} {
				var found bool
				for _, s := range budgetSeries(r, kind) {
					var observation *overviewInterval
					if kind == metrics.ProcessCPU {
						observation = s.CPUAverage
					} else if s.RSSPeak != nil {
						observation = &s.RSSPeak.overviewInterval
					}
					if observation != nil && observation.Budget != nil {
						if found || observation.From != from || observation.Through != through ||
							(kind == metrics.ProcessRSS && observation.Value != 3072) {
							t.Fatalf("%s budget used a point outside the recovered run: %+v", kind, observation)
						}
						found = true
					}
				}
				if !found {
					t.Errorf("missing recovered comparison: %s (%+v)", kind, r.OperationalOverview.ProcessBudgets)
				}
			}
		})
	}
}

func TestInspectRSSBudgetWithOneZeroSample(t *testing.T) {
	result := overviewProcessFixturePair(t)
	result.Samples = result.Samples[:1]
	sample := result.Samples[0]
	sample.Families[processRSS].Metric[0].Gauge.Value = proto.Float64(0)
	r := NewInspectOverviewWithBudgets(result, budgetCadence, "", false, ProcessBudgets{MemoryBytes: 1024})
	rss := budgetSeries(r, metrics.ProcessRSS)[0]
	peak := rss.RSSPeak
	if peak == nil || peak.At != sample.CapturedAt || peak.From != peak.At || peak.Through != peak.At || peak.Value != 0 ||
		rss.RSSGrowth != nil || peak.Budget == nil || peak.Budget.UsedPercent == nil || *peak.Budget.UsedPercent != 0 || peak.Budget.Headroom != "1024" {
		t.Fatalf("one observed zero is a point sample, not a trend: %+v", rss)
	}
	if text := terminalWords(r.TerminalText(80, true)); !strings.Contains(text, "Sampled peak: 0 B · at 2026-01-01T00:00:00Z 0% of budget · +1 KiB headroom") {
		t.Fatalf("terminal did not distinguish zero observation from unavailable trend: %s", text)
	}
}

func TestInspectProcessBudgetNumericBounds(t *testing.T) {
	result := overviewProcessFixturePair(t)
	for _, s := range result.Samples {
		s.Families[processRSS].Metric[0].Gauge.Value = proto.Float64(1)
	}
	r := NewInspectOverviewWithBudgets(result, budgetCadence, "", false, ProcessBudgets{CPUCores: math.SmallestNonzeroFloat64, MemoryBytes: math.MaxUint64})
	data, err := r.JSON()
	if err != nil {
		t.Fatal(err)
	}
	cpu := budgetSeries(r, metrics.ProcessCPU)[0]
	rss := budgetSeries(r, metrics.ProcessRSS)[0]
	if cpu.CPUAverage.Budget == nil || cpu.CPUAverage.Budget.UsedPercent != nil || cpu.CPUAverage.Budget.Headroom == "0" {
		t.Fatalf("expected unrepresentable percentage with finite CPU headroom: %+v", cpu.CPUAverage.Budget)
	}
	if rss.RSSPeak.Budget == nil || rss.RSSPeak.Budget.Headroom != "18446744073709551614" || !bytes.Contains(data, []byte(`"memory_bytes": 18446744073709551615`)) {
		t.Fatalf("lost exact byte budget or headroom at uint64 boundary: %s", data)
	}
	for _, observed := range []float64{0.5, 1 << 53} {
		for _, s := range result.Samples {
			s.Families[processRSS].Metric[0].Gauge.Value = proto.Float64(observed)
		}
		r := NewInspectOverviewWithBudgets(result, budgetCadence, "", false, ProcessBudgets{MemoryBytes: 1})
		peak := budgetSeries(r, metrics.ProcessRSS)[0].RSSPeak
		if peak == nil || peak.Value != observed || peak.Budget != nil || r.OperationalOverview.ProcessBudgets.MemoryGap != "rss_not_exact_whole_bytes" {
			t.Fatalf("inexact count changed measurement or gained exact headroom: %+v", peak)
		}
	}
	if p := budgetPercent(math.SmallestNonzeroFloat64, math.MaxFloat64); p != nil {
		t.Fatalf("unrepresentable nonzero percentage should be omitted, got %g", *p)
	}
}

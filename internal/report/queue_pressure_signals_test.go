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
	"github.com/mvaldes14/otel-lens/internal/rules"
	dto "github.com/prometheus/client_model/go"
	"github.com/prometheus/common/expfmt"
	"github.com/prometheus/common/model"
	"google.golang.org/protobuf/proto"
)

const queueTestCadence = 5 * time.Second

func signalQueueFixture(t *testing.T, release string, result metrics.Result, sizes map[string]float64) metrics.Result {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("..", "..", "testdata", "runtime", "signals", "contrib-"+release+".prom"))
	if err != nil {
		t.Fatal(err)
	}
	for _, sample := range result.Samples {
		p := expfmt.NewTextParser(model.LegacyValidation)
		families, err := p.TextToMetricFamilies(bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{metrics.QueueSizeFamily, metrics.QueueCapacityFamily} {
			family := families[name]
			family.Metric = slices.DeleteFunc(family.Metric, func(m *dto.Metric) bool {
				size, ok := sizes[queueLabel(m, "data_type")]
				if ok {
					m.Label = append(m.Label, &dto.LabelPair{Name: proto.String("route"), Value: proto.String("route-private")})
					if name == metrics.QueueSizeFamily {
						m.Gauge.Value = proto.Float64(size)
					}
				}
				return !ok
			})
			if old := sample.Families[name]; old != nil {
				old.Metric = append(old.Metric, family.Metric...)
			} else {
				sample.Families[name] = family
			}
		}
	}
	return result
}

func queueLabel(m *dto.Metric, name string) string {
	for _, l := range m.GetLabel() {
		if l.GetName() == name {
			return l.GetValue()
		}
	}
	return ""
}

func emptyQueueSamples(n int) metrics.Result {
	r := metrics.Result{Samples: make([]metrics.Sample, n)}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range r.Samples {
		at := start.Add(time.Duration(i) * queueTestCadence)
		r.Samples[i] = metrics.Sample{Slot: at, CapturedAt: at, Families: make(map[string]*dto.MetricFamily)}
	}
	return r
}

func TestInspectNonLogQueuePressure(t *testing.T) {
	for _, release := range []string{"0.144.0", "0.166.0"} {
		for _, signal := range []string{"metrics", "traces"} {
			for _, tc := range []struct {
				name string
				size float64
				want rules.Outcome
			}{
				{"at threshold", 3.2, rules.Finding},
				{"observed zero", 0, rules.Pass},
				{"unmatched capacity", 4, rules.Unknown},
			} {
				t.Run(release+"/"+signal+"/"+tc.name, func(t *testing.T) {
					result := signalQueueFixture(t, release, emptyQueueSamples(2), map[string]float64{signal: tc.size})
					if tc.want == rules.Unknown {
						delete(result.Samples[1].Families, metrics.QueueCapacityFamily)
					}
					r := NewInspectOverview(result, queueTestCadence, "0.999.0", false)
					if r.Rule.Outcome != rules.Unknown || len(r.Exporters) != 0 || r.Inspect.MeetsThreshold("warning") {
						t.Fatal("legacy logs result changed on a non-log-only endpoint")
					}
					if len(r.QueuePressureBySignal) != 1 {
						t.Fatalf("expected evidence only for %s: %+v", signal, r.QueuePressureBySignal)
					}
					check := r.QueuePressureBySignal[0]
					if check.Signal != signal || check.Rule.ID != rules.QueuePressureID || check.Rule.Outcome != tc.want || len(check.Exporters) != 1 {
						t.Fatalf("want %s %s, got %+v", signal, tc.want, check)
					}
					e := check.Exporters[0]
					if e.Signal != signal || e.Label != "exporter#1" || e.Scope != "exporter" || e.Outcome != tc.want || e.Latest == nil || e.Latest.Size != tc.size {
						t.Fatalf("unexpected queue evidence: %+v", e)
					}
					if tc.want == rules.Unknown {
						if e.Window != nil || e.Valid != 1 || !slices.Contains(e.Gaps, "missing_queue_pair") {
							t.Fatalf("unmatched evidence created a window: %+v", e)
						}
					} else if w := e.Window; w == nil || w.Capacity != 4 || w.MinSize != tc.size || w.Observations != 2 || !w.From.Equal(result.Samples[0].CapturedAt) || !w.Through.Equal(result.Samples[1].CapturedAt) {
						t.Fatalf("unexpected evaluated window: %+v", w)
					}
					finding := tc.want == rules.Finding
					if r.MeetsThreshold("warning") != finding || r.MeetsThreshold("info") != finding || r.MeetsThreshold("") || r.MeetsThreshold("critical") {
						t.Fatal("incorrect severity gate for signal evidence")
					}
					text := string(r.TerminalText(0, true))
					detail := string(r.TerminalText(80, true))
					if !strings.Contains(detail, "Queue pressure [logs] (RUN001): unknown") ||
						!strings.Contains(detail, "Queue pressure ["+signal+"] (RUN001): "+string(tc.want)) {
						t.Fatalf("coverage did not distinguish logs and %s:\n%s", signal, text)
					}
					if strings.Contains(text, "\nFINDINGS\n") != finding {
						t.Fatalf("incorrect findings section:\n%s", text)
					}
					if finding {
						for _, want := range []string{"Sustained queue pressure [" + signal + "]: exporter#1 series#1 (RUN001)", "80% occupied (3.2/4 queue units)", "over 5s (threshold ≥80% for ≥5s)", "Next: " + queueRecommendation} {
							if !strings.Contains(terminalWords([]byte(text)), want) {
								t.Errorf("finding missing %q:\n%s", want, text)
							}
						}
					}
					data, err := r.JSON()
					if err != nil {
						t.Fatal(err)
					}
					var decoded struct {
						Signals []inspectSignalQueuePressure `json:"queue_pressure_by_signal"`
					}
					if err := json.Unmarshal(data, &decoded); err != nil {
						t.Fatal(err)
					}
					if len(decoded.Signals) != 1 || decoded.Signals[0].Signal != signal || decoded.Signals[0].Rule.Outcome != tc.want {
						t.Fatalf("missing signal-qualified JSON evidence: %s", data)
					}
					for _, private := range []string{"route-private", "otlphttp/fixture"} {
						if strings.Contains(text, private) || bytes.Contains(data, []byte(private)) {
							t.Errorf("report exposed %q", private)
						}
					}
				})
			}
		}
	}
}

func TestInspectNonLogQueuePressureWindowBreaks(t *testing.T) {
	for _, signal := range []string{"metrics", "traces"} {
		for _, tc := range []struct {
			name        string
			samples     int
			mutate      func(t *testing.T, result *metrics.Result)
			gap         string
			findingFrom int // -1 means no finding
		}{
			{"capacity changed", 2, func(t *testing.T, r *metrics.Result) {
				r.Samples[1].Families[metrics.QueueCapacityFamily].Metric[0].Gauge.Value = proto.Float64(5)
			}, "queue_capacity_changed", -1},
			{"recovers after capacity change", 3, func(t *testing.T, r *metrics.Result) {
				for _, s := range r.Samples[1:] {
					s.Families[metrics.QueueCapacityFamily].Metric[0].Gauge.Value = proto.Float64(5)
				}
			}, "queue_capacity_changed", 1},
			{"skipped scrape", 2, func(t *testing.T, r *metrics.Result) {
				r.Diagnostics = []metrics.Diagnostic{{Slot: r.Samples[1].Slot, Status: metrics.StatusMalformed}}
				r.Samples[1].Slot = r.Samples[1].Slot.Add(queueTestCadence)
				r.Samples[1].CapturedAt = r.Samples[1].CapturedAt.Add(queueTestCadence)
			}, "discontinuous_queue_samples", -1},
			{"missing observation", 3, func(t *testing.T, r *metrics.Result) {
				delete(r.Samples[1].Families, metrics.QueueSizeFamily)
				delete(r.Samples[1].Families, metrics.QueueCapacityFamily)
			}, "discontinuous_queue_samples", -1},
			{"changed full label identity", 2, func(t *testing.T, r *metrics.Result) {
				for _, name := range []string{metrics.QueueSizeFamily, metrics.QueueCapacityFamily} {
					r.Samples[1].Families[name].Metric[0].Label = append(r.Samples[1].Families[name].Metric[0].Label,
						&dto.LabelPair{Name: proto.String("partition"), Value: proto.String("other-private")})
				}
			}, "incomplete_queue_observations", -1},
			{"process restart", 2, func(t *testing.T, r *metrics.Result) {
				process := overviewFixtureResult(t)
				for i, s := range process.Samples {
					r.Samples[i].Families["otelcol_process_uptime"] = s.Families["otelcol_process_uptime"]
				}
				r.Samples[1].Families["otelcol_process_uptime"].Metric[0].Counter.Value = proto.Float64(0)
			}, "process_restart_observed", -1},
			{"source identity changed", 2, func(t *testing.T, r *metrics.Result) {
				process := overviewFixtureResult(t)
				for i, s := range process.Samples {
					r.Samples[i].Families["target_info"] = s.Families["target_info"]
				}
				for _, label := range r.Samples[1].Families["target_info"].Metric[0].Label {
					if label.GetName() == "service_instance_id" {
						label.Value = proto.String("other-private")
					}
				}
			}, "mapping_conflicting", -1},
			{"stale finding retains original interval", 3, func(t *testing.T, r *metrics.Result) {
				delete(r.Samples[2].Families, metrics.QueueSizeFamily)
				delete(r.Samples[2].Families, metrics.QueueCapacityFamily)
			}, "missing_queue_pair", 0},
		} {
			t.Run(signal+"/"+tc.name, func(t *testing.T) {
				result := signalQueueFixture(t, "0.166.0", emptyQueueSamples(tc.samples), map[string]float64{signal: 4})
				tc.mutate(t, &result)
				r := NewInspectOverview(result, queueTestCadence, "", false)
				if len(r.QueuePressureBySignal) != 1 {
					t.Fatalf("want only %s coverage, got %+v", signal, r.QueuePressureBySignal)
				}
				check := r.QueuePressureBySignal[0]
				gotGap := slices.Contains(check.Gaps, tc.gap)
				for _, e := range check.Exporters {
					gotGap = gotGap || slices.Contains(e.Gaps, tc.gap)
					if tc.findingFrom < 0 && e.Window != nil {
						t.Fatalf("window bridged %s: %+v", tc.gap, e.Window)
					}
				}
				if !gotGap {
					t.Fatalf("missing gap %q in %+v", tc.gap, check)
				}
				if tc.findingFrom < 0 {
					if check.Rule.Outcome != rules.Unknown || r.MeetsThreshold("warning") {
						t.Fatalf("gap created a false finding or pass: %+v", check)
					}
					return
				}
				w := check.Exporters[0].Window
				if check.Rule.Outcome != rules.Finding || w == nil || !w.From.Equal(result.Samples[tc.findingFrom].CapturedAt) || !w.Through.Equal(result.Samples[tc.findingFrom+1].CapturedAt) {
					t.Fatalf("finding not limited to valid interval: %+v", check)
				}
			})
		}
	}
}

func TestInspectQueuePressureIsolatesSignalsAndSeries(t *testing.T) {
	for _, tc := range []struct {
		name    string
		mutate  func(*dto.MetricFamily, *dto.Metric)
		want    rules.Outcome
		wantGap string
	}{
		{"unattributed trace exporter", func(f *dto.MetricFamily, row *dto.Metric) {
			f.Metric = append(f.Metric, &dto.Metric{Label: []*dto.LabelPair{{Name: proto.String("data_type"), Value: proto.String("traces")}}, Gauge: row.Gauge})
		}, rules.Unknown, "ambiguous_queue_pair"},
		{"contradictory trace signal label", func(f *dto.MetricFamily, row *dto.Metric) {
			row.Label = append(row.Label, &dto.LabelPair{Name: proto.String("otel_signal"), Value: proto.String("metrics")})
		}, rules.Unknown, "incompatible_queue_sample"},
		{"duplicate trace series", func(f *dto.MetricFamily, row *dto.Metric) {
			duplicate := proto.CloneOf(row)
			duplicate.Label = append(duplicate.Label, &dto.LabelPair{Name: proto.String("partition"), Value: proto.String("other-private")})
			f.Metric = append(f.Metric, duplicate, proto.CloneOf(duplicate))
		}, rules.Finding, "ambiguous_queue_pair"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			logsOnly := overviewFixtureResult(t)
			mixed := signalQueueFixture(t, "0.166.0", overviewFixtureResult(t), map[string]float64{"metrics": 4, "traces": 4})
			f := mixed.Samples[1].Families[metrics.QueueSizeFamily]
			for _, row := range f.Metric {
				if queueLabel(row, "data_type") == "traces" {
					tc.mutate(f, row)
				}
			}
			r := NewInspectOverview(mixed, queueTestCadence, "", false)
			if len(r.QueuePressureBySignal) != 2 || r.Rule.Outcome != rules.Finding || len(r.Exporters) != 1 || r.Exporters[0].Label != "exporter#1" {
				t.Fatalf("mixed evidence changed logs or omitted signal checks: %+v", r.QueuePressureBySignal)
			}
			metricCheck, traceCheck := r.QueuePressureBySignal[0], r.QueuePressureBySignal[1]
			if metricCheck.Signal != "metrics" || metricCheck.Rule.Outcome != rules.Finding || len(metricCheck.Exporters[0].Gaps) != 0 ||
				traceCheck.Signal != "traces" || traceCheck.Rule.Outcome != tc.want || !slices.ContainsFunc(traceCheck.Exporters, func(e inspectExporter) bool { return slices.Contains(e.Gaps, tc.wantGap) }) {
				t.Fatalf("evidence was not isolated: %+v", r.QueuePressureBySignal)
			}
			for _, group := range r.OperationalOverview.Groups {
				if group.Kind.IsQueue() && group.Signal != "logs" {
					for _, s := range group.Series {
						if s.Queue != nil && s.Queue.Failures != nil {
							t.Fatal("logs failure deltas attached to non-log queue")
						}
					}
				}
			}
			audit := NewAudit(nil)
			baseline := NewRuntimeDiagnose(audit, logsOnly, queueTestCadence, "")
			diagnose := NewRuntimeDiagnose(audit, mixed, queueTestCadence, "")
			if !bytes.Equal(diagnoseJSON(t, baseline), diagnoseJSON(t, diagnose)) || !bytes.Equal(baseline.Text(), diagnose.Text()) {
				t.Fatal("non-log evidence changed diagnose/MIX001")
			}
		})
	}
}

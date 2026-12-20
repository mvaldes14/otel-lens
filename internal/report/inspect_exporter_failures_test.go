package report

import (
	"bytes"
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

const failureCadence = 5 * time.Second

func exporterFailurePair(t *testing.T, signal, release, phase string) metrics.Result {
	t.Helper()
	return counterFixturePair(t, "exporter-failures", signal, release, phase)
}

func counterFixturePair(t *testing.T, profile, signal, release, phase string) metrics.Result {
	t.Helper()
	var result metrics.Result
	for i, n := range []string{"1", "2"} {
		file := filepath.Join("..", "..", "testdata", "runtime", profile, signal, "contrib-"+release, phase+"-"+n+".prom")
		body, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		p := expfmt.NewTextParser(model.LegacyValidation)
		families, err := p.TextToMetricFamilies(bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(i) * failureCadence)
		result.Samples = append(result.Samples, metrics.Sample{Slot: at, CapturedAt: at.Add(time.Millisecond), Families: families})
	}
	return result
}

func failureRule(t *testing.T, r InspectOverview, id rules.ID, signal string) inspectCounterRule {
	t.Helper()
	for _, rule := range r.ExporterFailureRules {
		if rule.ID == id && rule.Signal == signal {
			return rule
		}
	}
	t.Fatalf("missing %s [%s]", id, signal)
	return inspectCounterRule{}
}

func TestInspectKeepsNonLogQueuePressureAndExporterFailures(t *testing.T) {
	result := signalQueueFixture(t, "0.166.0", exporterFailurePair(t, "metrics", "0.166.0", "failed"), map[string]float64{"metrics": 4})
	r := NewInspectOverview(result, failureCadence, "", false)
	if len(r.QueuePressureBySignal) != 1 || r.QueuePressureBySignal[0].Rule.Outcome != rules.Finding ||
		failureRule(t, r, "RUN002", "metrics").Outcome != rules.Finding ||
		failureRule(t, r, "RUN003", "metrics").Outcome != rules.Finding {
		t.Fatal("expected independent metric-point queue pressure and exporter failures")
	}
	if r.Inspect.MeetsThreshold("warning") || !r.MeetsThreshold("warning") || r.MeetsThreshold("critical") {
		t.Fatal("non-log evidence changed the legacy gate or failed to reach the standalone gate")
	}
	data, err := r.JSON()
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"queue_pressure_by_signal"`, `"exporter_failure_rules"`} {
		if !bytes.Contains(data, []byte(key)) {
			t.Errorf("missing standalone report field %s", key)
		}
	}
}

func TestInspectPinnedExporterFailures(t *testing.T) {
	for _, signal := range []string{"metrics", "traces"} {
		for _, release := range []string{"0.144.0", "0.166.0"} {
			for _, phase := range []string{"failed", "healthy"} {
				t.Run(signal+"/"+release+"/"+phase, func(t *testing.T) {
					data := exporterFailurePair(t, signal, release, phase)
					r := NewInspectOverview(data, failureCadence, "", false)
					if len(r.CounterRules) != 3 || len(r.ExporterFailureRules) != 4 || r.Rule.Outcome != rules.Unknown {
						t.Fatalf("unexpected rule projection: %+v %+v", r.CounterRules, r.ExporterFailureRules)
					}
					for _, c := range r.CounterRules {
						if c.Outcome != rules.Unknown || len(c.Series) != 0 || c.Signal != "" || c.Units != "log_records" {
							t.Fatalf("non-log observations affected legacy counters: %+v", c)
						}
					}
					text := string(r.TerminalText(0, true))
					for _, c := range r.ExporterFailureRules {
						want, delta := rules.Unknown, float64(0)
						if c.Signal == signal {
							switch {
							case phase == "failed":
								want = rules.Finding
								if c.ID == "RUN002" {
									delta = 92
								} else {
									delta = 7
								}
							case release == "0.144.0" && c.ID == "RUN003":
								want = rules.Pass
							}
						}
						if c.Outcome != want || c.Scope != "exporter" || (want == rules.Finding) != (c.Severity == "warning") {
							t.Fatalf("want %s [%s] = %s, got %+v", c.ID, c.Signal, want, c)
						}
						if want == rules.Unknown {
							if len(c.Series) != 0 || !slices.Contains(c.Gaps, "missing_counter_family") {
								t.Fatalf("absent series became known: %+v", c)
							}
							continue
						}
						if len(c.Series) != 1 || c.Series[0].Component != "exporter#1" || c.Series[0].Outcome != want || c.Series[0].ValidIntervals != 1 {
							t.Fatalf("missing independent component evidence: %+v", c)
						}
						d := c.Series[0].Evidence
						if d == nil || d.Delta != delta || !d.From.Equal(data.Samples[0].CapturedAt) || !d.Through.Equal(data.Samples[1].CapturedAt) {
							t.Fatalf("want measured delta %g with exact window: %+v", delta, d)
						}
					}
					units := "metric points"
					if signal == "traces" {
						units = "spans"
					}
					if phase == "failed" {
						for _, expected := range []string{"[" + signal + "]: exporter#1 series#1 (rule-local)",
							"92 " + units + " failed to enqueue", "7 " + units + " in failed send attempts"} {
							if !strings.Contains(text, expected) {
								t.Fatalf("missing %q:\n%s", expected, text)
							}
						}
					} else if release == "0.144.0" && !strings.Contains(string(r.TerminalText(80, true)), "observed zero change in "+units) {
						t.Fatal("terminal coverage did not distinguish observed zero from missing evidence")
					}
				})
			}
		}
	}
}

func TestInspectExporterFailureGaps(t *testing.T) {
	for _, s := range []struct{ signal, item string }{{"metrics", "metric_points"}, {"traces", "spans"}} {
		name := "otelcol_exporter_send_failed_" + s.item
		for _, tc := range []struct {
			name, gap string
			mutate    func(*metrics.Sample)
		}{
			{"alias collision", "ambiguous_counter_aliases", func(s *metrics.Sample) {
				f := proto.CloneOf(s.Families[name])
				f.Name = proto.String(name + "_total")
				s.Families[f.GetName()] = f
			}},
			{"spelling changed", "counter_spelling_changed", func(s *metrics.Sample) {
				f := s.Families[name]
				f.Name = proto.String(name + "_total")
				s.Families[f.GetName()] = f
				delete(s.Families, name)
			}},
			{"wrong type", "incompatible_counter_type_or_unit", func(s *metrics.Sample) {
				s.Families[name].Type = dto.MetricType_GAUGE.Enum()
			}},
			{"wrong unit", "incompatible_counter_type_or_unit", func(s *metrics.Sample) {
				s.Families[name].Unit = proto.String("bytes")
			}},
			{"wrong HELP", "incompatible_counter_type_or_unit", func(s *metrics.Sample) {
				s.Families[name].Help = proto.String("Number of failed requests.")
			}},
			{"wrong signal", "incompatible_counter_labels", func(s *metrics.Sample) {
				m := s.Families[name].Metric[0]
				m.Label = append(m.Label, &dto.LabelPair{Name: proto.String("data_type"), Value: proto.String("logs")})
			}},
			{"empty explicit signal", "incompatible_counter_labels", func(s *metrics.Sample) {
				m := s.Families[name].Metric[0]
				m.Label = append(m.Label, &dto.LabelPair{Name: proto.String("otel_signal"), Value: proto.String("")})
			}},
			{"wrong role", "incompatible_counter_labels", func(s *metrics.Sample) {
				for _, l := range s.Families[name].Metric[0].Label {
					if l.GetName() == "exporter" {
						l.Name = proto.String("receiver")
					}
				}
			}},
			{"labels changed", "missing_counter_series", func(s *metrics.Sample) {
				for _, l := range s.Families[name].Metric[0].Label {
					if l.GetName() == "server_address" {
						l.Value = proto.String("different-destination")
					}
				}
			}},
			{"source changed", "mapping_conflicting", func(s *metrics.Sample) {
				for _, l := range s.Families["target_info"].Metric[0].Label {
					if l.GetName() == "service_instance_id" {
						l.Value = proto.String("different-source")
					}
				}
			}},
			{"reset", "counter_reset", func(s *metrics.Sample) {
				s.Families[name].Metric[0].Counter.Value = proto.Float64(1)
			}},
			{"skipped slot", "discontinuous_counter_samples", func(s *metrics.Sample) {
				s.Slot = s.Slot.Add(failureCadence)
				s.CapturedAt = s.CapturedAt.Add(failureCadence)
			}},
		} {
			t.Run(s.signal+"/"+tc.name, func(t *testing.T) {
				data := exporterFailurePair(t, s.signal, "0.166.0", "failed")
				tc.mutate(&data.Samples[1])
				r := NewInspectOverview(data, failureCadence, "", false)
				c := failureRule(t, r, "RUN003", s.signal)
				hasGap := slices.Contains(c.Gaps, tc.gap)
				for _, series := range c.Series {
					hasGap = hasGap || slices.Contains(series.Gaps, tc.gap)
					if series.Outcome != rules.Unknown || series.Evidence != nil || series.ValidIntervals != 0 {
						t.Fatalf("invalid interval became evidence: %+v", series)
					}
				}
				if c.Outcome != rules.Unknown || !hasGap {
					t.Fatalf("want unknown with %s: %+v", tc.gap, c)
				}
				if tc.gap != "mapping_conflicting" && tc.gap != "discontinuous_counter_samples" && failureRule(t, r, "RUN002", s.signal).Outcome != rules.Finding {
					t.Fatal("send failure gap affected independent enqueue finding")
				}
			})
		}
	}
}

func TestInspectExporterFailureEvidenceNotCombined(t *testing.T) {
	data := exporterFailurePair(t, "metrics", "0.166.0", "failed")
	traces := exporterFailurePair(t, "traces", "0.166.0", "failed")
	for i, sample := range data.Samples {
		const metric = "otelcol_exporter_send_failed_metric_points"
		const span = "otelcol_exporter_send_failed_spans"
		// Both signals share an exporter. The two metrics series differ only
		// in one destination label and have different deltas. Compatible
		// measurements do not need version metadata.
		delete(sample.Families, "target_info")
		f := sample.Families[metric]
		additional := proto.CloneOf(f.Metric[0])
		for _, l := range additional.Label {
			if l.GetName() == "server_address" {
				l.Value = proto.String("other-destination")
			}
		}
		additional.Counter.Value = proto.Float64(float64(30 + 3*i))
		f.Metric = append(f.Metric, additional)
		f = traces.Samples[i].Families[span]
		f.Metric[0].Counter.Value = proto.Float64(float64(15 + 4*i))
		sample.Families[span] = f
	}
	r := NewInspectOverview(data, failureCadence, "99.1.2", false)
	for _, tc := range []struct {
		signal string
		deltas []float64
	}{{"metrics", []float64{7, 3}}, {"traces", []float64{4}}} {
		c := failureRule(t, r, "RUN003", tc.signal)
		if len(c.Series) != len(tc.deltas) {
			t.Fatalf("series combined: %+v", c)
		}
		for i, s := range c.Series {
			if s.Component != "exporter#1" || s.Evidence == nil || s.Evidence.Delta != tc.deltas[i] {
				t.Fatalf("wrong independent %s evidence: %+v", tc.signal, s)
			}
		}
	}
}

func TestDiagnoseIgnoresNonLogExporterFailures(t *testing.T) {
	data := exporterFailurePair(t, "metrics", "0.166.0", "failed")
	before := NewRuntimeDiagnose(Audit{}, data, failureCadence, "")
	for _, sample := range data.Samples {
		delete(sample.Families, "otelcol_exporter_enqueue_failed_metric_points")
		delete(sample.Families, "otelcol_exporter_send_failed_metric_points")
	}
	after := NewRuntimeDiagnose(Audit{}, data, failureCadence, "")
	got, err := before.JSON()
	if err != nil {
		t.Fatal(err)
	}
	want, err := after.JSON()
	if err != nil {
		t.Fatal(err)
	}
	if before.MeetsThreshold("warning") || !bytes.Equal(got, want) || !bytes.Equal(before.Text(), after.Text()) {
		t.Fatalf("non-log failures changed diagnose or MIX001:\n%s", got)
	}
}

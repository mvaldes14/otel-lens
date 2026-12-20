package report

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mvaldes14/otel-lens/internal/metrics"
	"github.com/mvaldes14/otel-lens/internal/rules"
	dto "github.com/prometheus/client_model/go"
	"google.golang.org/protobuf/proto"
)

func TestExporterInvestigationPinnedLogs(t *testing.T) {
	for _, release := range []string{"0.144.0", "0.166.0"} {
		t.Run(release, func(t *testing.T) {
			result := overviewFixturePair(t, release, "failed")
			r := NewInspectOverview(result, failureCadence, "99.1.2", false)
			g := oneInvestigation(t, r)
			if g.Scope != "exporter" || g.Signal != "logs" || g.Component != "exporter#1" || g.Pressure == nil || g.Growth != nil ||
				g.Pressure.MinSize != 4 || g.Pressure.Capacity != 4 || len(g.Failures) != 2 {
				t.Fatalf("expected saturated but flat logs queue with two independent deltas: %+v", g)
			}
			assertInvestigationCounter(t, g.Failures[0], "RUN002", "log_records", result, 92)
			assertInvestigationCounter(t, g.Failures[1], "RUN003", "log_records", result, 7)
			if !r.MeetsThreshold("warning") || !r.MeetsThreshold("info") || r.MeetsThreshold("critical") || r.MeetsThreshold("") {
				t.Fatal("group changed the finding gate")
			}
			text := string(r.TerminalText(0, true))
			for _, want := range []string{"4 findings require attention", "EXPORTER INVESTIGATIONS", "[logs] (exporter scope)",
				"92 log records failed to enqueue", "7 log records in failed send attempts", "Receiver refusals [logs]: receiver series#1 (rule-local) (RUN004)", "do not establish cause or final delivery"} {
				if !strings.Contains(text, want) {
					t.Errorf("missing %q in terminal output:\n%s", want, text)
				}
			}
			findings, _, _ := strings.Cut(text, "\nCO-TEMPORAL QUEUE CONTEXT")
			if strings.Count(findings, "Next check: See exporter investigation 1 below.") != 3 {
				t.Errorf("aggregated findings did not point to their shared next check: %s", findings)
			}
			if strings.Count(findings, "Next:") != 2 {
				t.Errorf("want one group recommendation and independent RUN004 recommendation:\n%s", text)
			}
			assertInvestigationRedaction(t, r)

			healthy := NewInspectOverview(overviewFixturePair(t, release, "healthy"), failureCadence, "", false)
			assertNoInvestigation(t, healthy)
		})
	}
}

func TestExporterInvestigationPinnedNonLogShapes(t *testing.T) {
	for _, release := range []string{"0.144.0", "0.166.0"} {
		for _, tc := range []struct{ signal, unit string }{{"metrics", "metric_points"}, {"traces", "spans"}} {
			t.Run(release+"/"+tc.signal, func(t *testing.T) {
				// Separate pinned queue and failure captures; only the combined
				// timeline and queue values are synthetic. Use original labels.
				result := exporterFailurePair(t, tc.signal, release, "failed")
				result = signalQueueFixture(t, release, result, map[string]float64{tc.signal: 4})
				for i, sample := range result.Samples {
					for _, family := range []string{metrics.QueueSizeFamily, metrics.QueueCapacityFamily} {
						f := sample.Families[family]
						f.Metric[0].Label = slices.DeleteFunc(f.Metric[0].Label, func(l *dto.LabelPair) bool { return l.GetName() == "route" })
						other := proto.CloneOf(f.Metric[0])
						setInvestigationLabel(other, "exporter", "aaa/private")
						f.Metric = append(f.Metric, other)
						if i == 0 && family == metrics.QueueSizeFamily {
							f.Metric[0].Gauge.Value = proto.Float64(3.2)
						}
					}
				}
				r := NewInspectOverview(result, failureCadence, "", false)
				g := oneInvestigation(t, r)
				if g.Signal != tc.signal || g.Component != "exporter#2" || g.Pressure == nil || g.Growth == nil || len(g.Failures) != 2 {
					t.Fatalf("wrong signal, ordinal, or grouping: %+v", g)
				}
				assertInvestigationCounter(t, g.Failures[0], "RUN002", tc.unit, result, 92)
				assertInvestigationCounter(t, g.Failures[1], "RUN003", tc.unit, result, 7)
				if r.Inspect.MeetsThreshold("warning") || !r.MeetsThreshold("warning") || failureRule(t, r, "RUN003", tc.signal).Series[0].Component != "exporter#1" {
					t.Fatal("group changed the legacy gate or rule-local component label")
				}
				assertInvestigationRedaction(t, r)
				named := NewInspectOverview(result, failureCadence, "", true)
				text := string(named.TerminalText(0, true))
				for _, want := range []string{
					`exporter#2 series#2 ("otlphttp/fixture") [` + tc.signal + `] (exporter scope)`,
					`Exporter enqueue failures [` + tc.signal + `]: exporter#2 series#2 ("otlphttp/fixture") (rule-local) (RUN002)`,
					`Exporter send failures [` + tc.signal + `]: exporter#2 series#2 ("otlphttp/fixture") (rule-local) (RUN003)`,
				} {
					if !strings.Contains(strings.Join(strings.Fields(text), " "), want) {
						t.Errorf("missing %q in opted-in text:\n%s", want, text)
					}
				}
			})
		}
	}
}

func TestExporterInvestigationGrowthOrPressureNotFlatOrDraining(t *testing.T) {
	for _, tc := range []struct {
		name     string
		from, to float64
		growth   bool
	}{
		{"net growth below pressure threshold", 1, 2, true},
		{"unreachable shape: flat empty queue", 0, 0, false},
		{"draining queue", 2, 1, false},
		{"pressure with only send evidence", 4, 4, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := overviewFixtureResult(t)
			result.Samples[0].Families[metrics.QueueSizeFamily].Metric[0].Gauge.Value = proto.Float64(tc.from)
			result.Samples[1].Families[metrics.QueueSizeFamily].Metric[0].Gauge.Value = proto.Float64(tc.to)
			for _, sample := range result.Samples {
				delete(sample.Families, enqueueFamily)
				delete(sample.Families, "otelcol_receiver_refused_log_records")
			}
			r := NewInspectOverview(result, failureCadence, "", false)
			if r.CounterRules[1].Outcome != rules.Finding || !r.MeetsThreshold("warning") {
				t.Fatal("grouping changed the independent send finding or gate")
			}
			if !tc.growth {
				assertNoInvestigation(t, r)
				if !strings.Contains(terminalWords(r.TerminalText(0, true)), r.CounterRules[1].Recommendation) {
					t.Fatal("unmatched recommendation got consolidated")
				}
				return
			}
			g := oneInvestigation(t, r)
			if g.Pressure != nil || g.Growth == nil || g.Growth.Value != 0.2 || len(g.Failures) != 1 || r.Rule.Outcome != rules.Pass {
				t.Fatalf("net growth was not kept distinct from pressure: %+v", g)
			}
			assertInvestigationCounter(t, g.Failures[0], "RUN003", "log_records", result, 7)
		})
	}
}

func TestExporterInvestigationRejectsIncompatibleEvidence(t *testing.T) {
	queueEdit := func(r metrics.Result, f func(*dto.Metric, *dto.MetricFamily)) {
		for _, sample := range r.Samples {
			for _, family := range []string{metrics.QueueSizeFamily, metrics.QueueCapacityFamily} {
				mf := sample.Families[family]
				f(mf.Metric[0], mf)
			}
		}
	}
	for _, tc := range []struct {
		name     string
		edit     func(metrics.Result)
		wantSend rules.Outcome
	}{
		{"exporter ordinal collision", func(r metrics.Result) {
			queueEdit(r, func(m *dto.Metric, _ *dto.MetricFamily) { setInvestigationLabel(m, "exporter", "otlp/other-private") })
		}, rules.Finding},
		{"other signal on same exporter", func(r metrics.Result) {
			queueEdit(r, func(m *dto.Metric, _ *dto.MetricFamily) { setInvestigationLabel(m, "data_type", "traces") })
		}, rules.Finding},
		{"queue lacks emitter dimension", func(r metrics.Result) {
			for _, s := range r.Samples {
				setInvestigationLabel(s.Families[enqueueFamily].Metric[0], "service_instance_id", "instance-private")
			}
		}, rules.Finding},
		{"counter lacks emitter dimension", func(r metrics.Result) {
			queueEdit(r, func(m *dto.Metric, _ *dto.MetricFamily) {
				setInvestigationLabel(m, "service_instance_id", "instance-private")
			})
		}, rules.Finding},
		{"equal emitter labels conflict with observed instance", func(r metrics.Result) {
			queueEdit(r, func(m *dto.Metric, _ *dto.MetricFamily) {
				setInvestigationLabel(m, "service_instance_id", "other-private")
			})
			for _, s := range r.Samples {
				for _, family := range []string{enqueueFamily, sendFamily} {
					setInvestigationLabel(s.Families[family].Metric[0], "service_instance_id", "other-private")
				}
			}
		}, rules.Finding},
		{"shared emitter dimension conflicts", func(r metrics.Result) {
			queueEdit(r, func(m *dto.Metric, _ *dto.MetricFamily) { setInvestigationLabel(m, "otel_scope_name", "queue-private") })
			for _, s := range r.Samples {
				setInvestigationLabel(s.Families[enqueueFamily].Metric[0], "otel_scope_name", "counter-private")
			}
		}, rules.Finding},
		{"competing queues on one exporter and signal", func(r metrics.Result) {
			queueEdit(r, func(m *dto.Metric, f *dto.MetricFamily) {
				other := proto.CloneOf(m)
				setInvestigationLabel(other, "route", "other-private")
				f.Metric = append(f.Metric, other)
			})
		}, rules.Finding},
		{"competing enqueue series", func(r metrics.Result) {
			for _, s := range r.Samples {
				f := s.Families[enqueueFamily]
				other := proto.CloneOf(f.Metric[0])
				setInvestigationLabel(other, "route", "other-private")
				f.Metric = append(f.Metric, other)
			}
		}, rules.Finding},
		{"enqueue aliases collide", func(r metrics.Result) {
			addInvestigationEnqueueAlias(r.Samples[1])
		}, rules.Finding},
		{"enqueue alias changes between scrapes", func(r metrics.Result) {
			addInvestigationEnqueueAlias(r.Samples[1])
			delete(r.Samples[1].Families, enqueueFamily)
		}, rules.Finding},
		{"capacity change despite increasing size", func(r metrics.Result) {
			r.Samples[1].Families[metrics.QueueCapacityFamily].Metric[0].Gauge.Value = proto.Float64(5)
			r.Samples[1].Families[metrics.QueueSizeFamily].Metric[0].Gauge.Value = proto.Float64(5)
		}, rules.Finding},
		{"zero capacity", func(r metrics.Result) {
			r.Samples[1].Families[metrics.QueueCapacityFamily].Metric[0].Gauge.Value = proto.Float64(0)
		}, rules.Finding},
		{"missing capacity", func(r metrics.Result) {
			delete(r.Samples[1].Families, metrics.QueueCapacityFamily)
		}, rules.Finding},
		{"scrape gap", func(r metrics.Result) {
			r.Samples[1].Slot = r.Samples[1].Slot.Add(failureCadence)
			r.Samples[1].CapturedAt = r.Samples[1].CapturedAt.Add(failureCadence)
		}, rules.Unknown},
		{"observed uptime restart", func(r metrics.Result) {
			r.Samples[1].Families["otelcol_process_uptime"].Metric[0].Counter.Value = proto.Float64(0)
		}, rules.Unknown},
		{"source marker conflict", func(r metrics.Result) {
			setInvestigationLabel(r.Samples[1].Families["target_info"].Metric[0], "service_instance_id", "other-private")
		}, rules.Unknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := overviewFixtureResult(t)
			tc.edit(result)
			r := NewInspectOverview(result, failureCadence, "", false)
			assertNoInvestigation(t, r)
			if got := r.CounterRules[1].Outcome; got != tc.wantSend {
				t.Fatalf("standalone send finding changed: got %s, want %s", got, tc.wantSend)
			}
			assertInvestigationRedaction(t, r)
		})
	}
}

func TestExporterInvestigationRequiresExactCounterCoverage(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(metrics.Result)
	}{
		{"absent first counter sample", func(r metrics.Result) { delete(r.Samples[0].Families, enqueueFamily) }},
		{"counter resets inside pressure window", func(r metrics.Result) {
			r.Samples[1].Families[enqueueFamily].Metric[0].Counter.Value = proto.Float64(0)
		}},
		{"counter increases only after pressure window", func(r metrics.Result) {
			for _, s := range r.Samples[:3] {
				s.Families[enqueueFamily].Metric[0].Counter.Value = proto.Float64(33)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := investigationPressureSamples(t, 4)
			result.Samples[3].Families[metrics.QueueSizeFamily].Metric[0].Gauge.Value = proto.Float64(1)
			tc.edit(result)
			r := NewInspectOverview(result, 3*time.Second, "", false)
			assertNoInvestigation(t, r)
			if r.Rule.Outcome != rules.Finding || r.CounterRules[0].Outcome != rules.Finding || !r.MeetsThreshold("warning") {
				t.Fatal("unjoinable evidence did not retain independent findings")
			}
		})
	}
}

func TestExporterInvestigationKeepsAdjacentDeltasWithinPressure(t *testing.T) {
	result := investigationPressureSamples(t, 4)
	// Like DO-994 saturation: pressure spans two pairs, with independently
	// measured deltas in each. The fourth sample is outside pressure; its
	// larger failure delta remains the independent rule evidence.
	last := result.Samples[3]
	last.Families[metrics.QueueSizeFamily].Metric[0].Gauge.Value = proto.Float64(1)
	last.Families[enqueueFamily].Metric[0].Counter.Value = proto.Float64(200)
	r := NewInspectOverview(result, 3*time.Second, "", false)
	g := oneInvestigation(t, r)
	if g.Pressure == nil || g.Pressure.Observations != 3 || g.Growth != nil || len(g.Failures) != 2 {
		t.Fatalf("missing qualified pressure span: %+v", g)
	}
	assertInvestigationCounter(t, g.Failures[0], "RUN002", "log_records", result, 5, 5)
	// An independently measured zero for one pair is not a missing sample.
	assertInvestigationCounter(t, g.Failures[1], "RUN003", "log_records", result, 0, 0)
	if r.CounterRules[0].Series[0].Evidence.Delta != 157 || !strings.Contains(terminalWords(r.TerminalText(0, true)), r.CounterRules[0].Recommendation) {
		t.Fatal("a larger independent delta outside the group was lost")
	}
}

func TestExporterInvestigationUsesOnlyPostRestartEvidence(t *testing.T) {
	result := investigationPressureSamples(t, 5)
	for i, s := range result.Samples[2:] {
		s.Families["otelcol_process_uptime"].Metric[0].Counter.Value = proto.Float64(float64(i))
		s.Families[enqueueFamily].Metric[0].Counter.Value = proto.Float64(float64(i * 5))
		s.Families[sendFamily].Metric[0].Counter.Value = proto.Float64(float64(i * 2))
	}
	r := NewInspectOverview(result, 3*time.Second, "", false)
	g := oneInvestigation(t, r)
	if g.Pressure == nil || g.Component != "exporter#2" || len(g.Failures) != 2 ||
		!g.From.Equal(result.Samples[2].CapturedAt) || !g.Through.Equal(result.Samples[4].CapturedAt) {
		t.Fatalf("expected a separate post-restart investigation: %+v", g)
	}
	recovered := metrics.Result{Samples: result.Samples[2:]}
	assertInvestigationCounter(t, g.Failures[0], "RUN002", "log_records", recovered, 5, 5)
	assertInvestigationCounter(t, g.Failures[1], "RUN003", "log_records", recovered, 2, 2)
}

func TestExporterInvestigationLeavesAmbiguousSendIndependent(t *testing.T) {
	result := overviewFixtureResult(t)
	for _, s := range result.Samples {
		f := s.Families[sendFamily]
		other := proto.CloneOf(f.Metric[0])
		setInvestigationLabel(other, "error_type", "different-private")
		f.Metric = append(f.Metric, other)
	}
	r := NewInspectOverview(result, failureCadence, "", false)
	g := oneInvestigation(t, r)
	if len(g.Failures) != 1 || g.Failures[0].Rule != "RUN002" || len(r.CounterRules[1].Series) != 2 ||
		!strings.Contains(terminalWords(r.TerminalText(0, true)), r.CounterRules[1].Recommendation) {
		t.Fatalf("ambiguous sends were combined or no longer reported independently: %+v", g)
	}
}

func TestExporterInvestigationIsolatesAmbiguityToOtherExporter(t *testing.T) {
	result := overviewFixtureResult(t)
	for _, sample := range result.Samples {
		for _, family := range []string{metrics.QueueSizeFamily, metrics.QueueCapacityFamily, enqueueFamily} {
			f := sample.Families[family]
			other := proto.CloneOf(f.Metric[0])
			setInvestigationLabel(other, "exporter", "aaa/private")
			conflict := proto.CloneOf(other)
			if family != enqueueFamily {
				setInvestigationLabel(conflict, "route", "queue-private")
			}
			f.Metric = append(f.Metric, other, conflict)
		}
	}
	r := NewInspectOverview(result, failureCadence, "", false)
	g := oneInvestigation(t, r)
	if g.Component != "exporter#2" || g.Pressure == nil || len(g.Failures) != 2 {
		t.Fatalf("other exporter's conflicting rows suppressed or joined valid evidence: %+v", g)
	}
	assertInvestigationCounter(t, g.Failures[0], "RUN002", "log_records", result, 92)
	assertInvestigationCounter(t, g.Failures[1], "RUN003", "log_records", result, 7)
	if !slices.Contains(r.CounterRules[0].Gaps, "ambiguous_counter_series") {
		t.Fatal("grouping altered standalone counter coverage")
	}
	for _, group := range r.OperationalOverview.Groups {
		if group.Kind != metrics.ExporterQueue {
			continue
		}
		for _, s := range group.Series {
			if s.Label == g.QueueSeries && (s.Queue.Failures == nil || s.Queue.Failures.Enqueue != nil) {
				t.Fatal("grouping altered the legacy logs trend join")
			}
		}
	}
	assertInvestigationRedaction(t, r)
}

func TestExporterInvestigationRecoversInsidePressureAfterBreak(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(metrics.Result)
	}{
		{"missing enqueue", func(r metrics.Result) { delete(r.Samples[1].Families, enqueueFamily) }},
		{"colliding aliases", func(r metrics.Result) { addInvestigationEnqueueAlias(r.Samples[1]) }},
		{"competing queue", func(r metrics.Result) {
			for _, family := range []string{metrics.QueueSizeFamily, metrics.QueueCapacityFamily} {
				f := r.Samples[1].Families[family]
				other := proto.CloneOf(f.Metric[0])
				setInvestigationLabel(other, "route", "queue-private")
				f.Metric = append(f.Metric, other)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := investigationPressureSamples(t, 5)
			tc.edit(result)
			// No complete send coverage in the recovered window. It is missing,
			// unlike the measured zero intervals from the intact fixture.
			delete(result.Samples[3].Families, sendFamily)
			r := NewInspectOverview(result, 3*time.Second, "", false)
			g := oneInvestigation(t, r)
			if g.Pressure == nil || g.Pressure.Observations != 3 || len(g.Failures) != 1 ||
				!g.From.Equal(result.Samples[2].CapturedAt) || !g.Through.Equal(result.Samples[4].CapturedAt) {
				t.Fatalf("expected independently qualified suffix, not bridged/missing evidence: %+v", g)
			}
			assertInvestigationCounter(t, g.Failures[0], "RUN002", "log_records", metrics.Result{Samples: result.Samples[2:]}, 5, 5)
			if !r.Exporters[0].Window.From.Equal(result.Samples[0].CapturedAt) || !strings.Contains(terminalWords(r.TerminalText(0, true)), queueRecommendation) {
				t.Fatal("original independent pressure window or recommendation was lost")
			}
		})
	}
}

func addInvestigationEnqueueAlias(sample metrics.Sample) {
	alias := proto.CloneOf(sample.Families[enqueueFamily])
	alias.Name = proto.String(enqueueFamily + "_total")
	sample.Families[alias.GetName()] = alias
}

func investigationPressureSamples(t *testing.T, n int) metrics.Result {
	t.Helper()
	var result metrics.Result
	for i := range n {
		s := overviewFixtureResult(t).Samples[0]
		s.Slot = s.Slot.Add(time.Duration(i) * 3 * time.Second)
		s.CapturedAt = s.CapturedAt.Add(time.Duration(i) * 3 * time.Second)
		s.Families[enqueueFamily].Metric[0].Counter.Value = proto.Float64(float64(33 + i*5))
		result.Samples = append(result.Samples, s)
	}
	return result
}

func setInvestigationLabel(m *dto.Metric, name, value string) {
	for _, l := range m.Label {
		if l.GetName() == name {
			l.Value = proto.String(value)
			return
		}
	}
	m.Label = append(m.Label, &dto.LabelPair{Name: proto.String(name), Value: proto.String(value)})
}

func oneInvestigation(t *testing.T, r InspectOverview) exporterInvestigation {
	t.Helper()
	if len(r.ExporterInvestigations) != 1 {
		t.Fatalf("expected one investigation: %+v", r.ExporterInvestigations)
	}
	return r.ExporterInvestigations[0]
}

func assertNoInvestigation(t *testing.T, r InspectOverview) {
	t.Helper()
	data, err := r.JSON()
	if err != nil {
		t.Fatal(err)
	}
	if len(r.ExporterInvestigations) != 0 || bytes.Contains(r.TerminalText(0, true), []byte("EXPORTER INVESTIGATIONS")) || bytes.Contains(data, []byte(`"exporter_investigations"`)) {
		t.Fatalf("unexpected investigation: %+v", r.ExporterInvestigations)
	}
}

func assertInvestigationCounter(t *testing.T, f investigationFailure, rule rules.ID, unit string, result metrics.Result, deltas ...float64) {
	t.Helper()
	if f.Rule != rule || f.Unit != unit || len(f.Intervals) != len(deltas) {
		t.Fatalf("unexpected counter series: %+v", f)
	}
	for i, value := range deltas {
		d := f.Intervals[i]
		if d.Delta != value || !d.From.Equal(result.Samples[i].CapturedAt) || !d.Through.Equal(result.Samples[i+1].CapturedAt) {
			t.Errorf("%s interval %d does not carry exact evidence: %+v", rule, i, d)
		}
	}
}

func assertInvestigationRedaction(t *testing.T, r InspectOverview) {
	t.Helper()
	body, err := r.JSON()
	if err != nil {
		t.Fatal(err)
	}
	for _, report := range [][]byte{body, r.TerminalText(0, true)} {
		for _, private := range []string{"otlphttp/fixture", "aaa/private", "fixture-instance", "127.0.0.1", "/v1/logs", "/v1/metrics", "/v1/traces", "InvalidArgument", "-private"} {
			if bytes.Contains(report, []byte(private)) {
				t.Errorf("output leaked %q", private)
			}
		}
	}
}

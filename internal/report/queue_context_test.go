package report

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/mvaldes14/otel-lens/internal/metrics"
	"github.com/mvaldes14/otel-lens/internal/rules"
	"google.golang.org/protobuf/proto"
)

const (
	contextRefusedLogs = "otelcol_receiver_refused_log_records"
	contextUptime      = "otelcol_process_uptime"
)

func TestQueueContextMultipleIndependentComponents(t *testing.T) {
	for _, tc := range []struct{ signal, family, unit string }{
		{"metrics", refusedPoints, "metric_points"}, {"traces", refusedSpans, "spans"},
	} {
		t.Run(tc.signal, func(t *testing.T) {
			result := queueContextSamples(t, []float64{1, 2}, []float64{1024, 3072}, []float64{33, 125})
			result = signalQueueFixture(t, "0.166.0", result, map[string]float64{tc.signal: 4})
			refusals := receiverFixturePair(t, tc.signal, "0.166.0", "failed")
			for i, sample := range result.Samples {
				f := refusals.Samples[i].Families[tc.family]
				setRefusalLabel(f.Metric[0], "receiver", "otlp/receiver-private")
				other := proto.CloneOf(f.Metric[0])
				setRefusalLabel(other, "receiver", "otlp/other-receiver-private")
				other.Counter.Value = proto.Float64(float64(i * 11))
				f.Metric = append(f.Metric, other)
				sample.Families[tc.family] = f
				for _, name := range []string{metrics.QueueSizeFamily, metrics.QueueCapacityFamily} {
					f := sample.Families[name]
					other := proto.CloneOf(f.Metric[1])
					setInvestigationLabel(other, "exporter", "otlphttp/other-exporter-private")
					if name == metrics.QueueSizeFamily && i == 0 {
						f.Metric[1].Gauge.Value = proto.Float64(3.5)
					}
					f.Metric = append(f.Metric, other)
				}
			}
			r := NewInspectOverviewWithBudgets(result, failureCadence, "99.9.9", false, ProcessBudgets{MemoryBytes: 4096})
			c := assertQueueContextCounts(t, r, 1, 1)
			p := inspectWindow{result.Samples[0].CapturedAt, result.Samples[1].CapturedAt}
			receiver, rss := c.ReceiverRefusals[0], c.ProcessRSS[0]
			if c.Relationship != "co_temporal_only" || c.CollectorContinuity != "observed_target_info" || receiver.inspectWindow != p || rss.inspectWindow != p || receiver.Signal != tc.signal ||
				len(receiver.Refusals) != 2 || len(receiver.Pressure) != 2 || len(rss.Growth) != 2 {
				t.Fatalf("want separate signal-local observations and one shared instance measurement: %+v", c)
			}
			for i, want := range []float64{11, 92} {
				if d := receiver.Refusals[i]; d.Scope != "receiver" || d.Unit != tc.unit || d.Delta != want || d.Component == "" {
					t.Fatalf("lost rule-local refusal evidence: %+v", d)
				}
			}
			if receiver.Pressure[0].Scope != "exporter" || receiver.Pressure[0].Component == receiver.Pressure[1].Component ||
				rss.RSS.Scope != "instance" || rss.RSS.ChangeBytes != 2048 || rss.Growth[0].Signal != "logs" || rss.Growth[0].NetRate != 0.2 ||
				rss.Growth[1].Signal != tc.signal || rss.Growth[1].NetRate != 0.1 {
				t.Fatalf("queue identity or RSS context changed: %+v", c)
			}
			// The standalone RUN004 [logs] still warns, without a logs pressure context.
			if checks := r.terminalFindings(); len(checks) != 5 || !r.MeetsThreshold("warning") || r.MeetsThreshold("critical") {
				t.Fatalf("independent findings changed: %+v", checks)
			}
			text := string(r.TerminalText(0, true))
			for _, want := range []string{"Next: Check receiver errors and downstream pipeline backpressure", "Next: Check whether RSS keeps rising", terminalWindow(p)} {
				if !strings.Contains(terminalWords([]byte(text)), want) {
					t.Errorf("missing %q in text:\n%s", want, text)
				}
			}
			data := inspectOverviewJSON(t, r)
			if bytes.Count(data, []byte(`"change_bytes"`)) != 1 || r.OperationalOverview.ResourceLimits != "unknown" ||
				budgetSeries(r, metrics.ProcessRSS)[0].RSSPeak.Budget == nil {
				t.Fatal("context duplicated RSS, inferred a limit, or altered explicit budget comparison")
			}
			assertInvestigationRedaction(t, r)
		})
	}
}

func TestQueueContextUnrelatedAndUnequalWindows(t *testing.T) {
	t.Run("positive queue and RSS changes on different pairs", func(t *testing.T) {
		result := queueContextSamples(t, []float64{1, 1, 2}, []float64{1024, 2048, 2048}, []float64{0, 0, 0})
		r := NewInspectOverview(result, failureCadence, "", false)
		assertQueueContextCounts(t, r, 0, 0)
		if budgetSeries(r, metrics.ProcessRSS)[0].RSSGrowth.Value != 1024 || budgetSeries(r, metrics.ExporterQueue)[0].Queue.NetRate.Value != 0.2 {
			t.Fatal("unrelated growth should remain observable independently")
		}

		result.Samples[2].Families[processRSS].Metric[0].Gauge.Value = proto.Float64(3072)
		r = NewInspectOverview(result, failureCadence, "", false)
		c := assertQueueContextCounts(t, r, 0, 1).ProcessRSS[0]
		if c.From != result.Samples[1].CapturedAt || c.Through != result.Samples[2].CapturedAt || c.RSS.ChangeBytes != 1024 ||
			budgetSeries(r, metrics.ProcessRSS)[0].RSSGrowth.Value != 2048 || r.MeetsThreshold("warning") {
			t.Fatalf("expected the exact RSS subinterval, not the broader run or a finding: %+v", c)
		}
		if text := r.TerminalText(0, true); !bytes.Contains(text, []byte("No findings in sampled evidence")) || !bytes.Contains(text, []byte("Process RSS and queues grew")) {
			t.Fatalf("RSS context should display without findings: %s", text)
		}
	})
	t.Run("refusals only during established multi-pair pressure", func(t *testing.T) {
		result := queueContextSamples(t, []float64{1, 4, 4, 4}, []float64{1024, 1024, 1024, 1024}, []float64{0, 92, 92, 97})
		const cadence = 3 * time.Second
		for i, s := range result.Samples {
			result.Samples[i].Slot, result.Samples[i].CapturedAt = s.Slot.Add(-2*time.Second*time.Duration(i)), s.CapturedAt.Add(-2*time.Second*time.Duration(i))
		}
		r := NewInspectOverview(result, cadence, "", false)
		c := assertQueueContextCounts(t, r, 1, 0).ReceiverRefusals[0]
		w := c.Pressure[0].Window
		if c.Refusals[0].Delta != 5 || c.From != result.Samples[2].CapturedAt || w.From != result.Samples[1].CapturedAt || w.Observations != 3 ||
			r.CounterRules[2].Series[0].Evidence.Delta != 92 || !r.MeetsThreshold("warning") {
			t.Fatalf("context used a non-overlapping primary refusal or truncated measured pressure: %+v", c)
		}
		delete(result.Samples[1].Families, "target_info")
		r = NewInspectOverview(result, cadence, "", false)
		assertQueueContextCounts(t, r, 0, 0)
		if r.Rule.Outcome != rules.Finding || r.CounterRules[2].Outcome != rules.Finding {
			t.Fatal("unverified pressure context suppressed independent findings")
		}
	})
}

func TestQueueContextRejectsInvalidEvidence(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		edit                  func(metrics.Result)
		wantReceiver, wantRSS int
		wantRefusal           rules.Outcome
	}{
		{"missing identity", func(r metrics.Result) { delete(r.Samples[1].Families, "target_info") }, 0, 0, rules.Finding},
		{"incompatible identity metadata", func(r metrics.Result) { r.Samples[1].Families["target_info"].Help = proto.String("Unrelated identity") }, 0, 0, rules.Finding},
		{"source switched", func(r metrics.Result) {
			setRefusalLabel(r.Samples[1].Families["target_info"].Metric[0], "service_instance_id", "other-private")
		}, 0, 0, rules.Unknown},
		{"ambiguous source", func(r metrics.Result) {
			f := r.Samples[1].Families["target_info"]
			f.Metric = append(f.Metric, proto.CloneOf(f.Metric[0]))
		}, 0, 0, rules.Unknown},
		{"restart same identity", func(r metrics.Result) {
			r.Samples[1].Families[contextUptime].Metric[0].Counter.Value = proto.Float64(1)
		}, 0, 0, rules.Unknown},
		{"skipped slot", func(r metrics.Result) {
			r.Samples[1].Slot = r.Samples[1].Slot.Add(failureCadence)
			r.Samples[1].CapturedAt = r.Samples[1].CapturedAt.Add(failureCadence)
		}, 0, 0, rules.Unknown},
		{"changed capacity", func(r metrics.Result) {
			r.Samples[1].Families[metrics.QueueCapacityFamily].Metric[0].Gauge.Value = proto.Float64(5)
		}, 0, 0, rules.Finding},
		{"incompatible queue counterpart", func(r metrics.Result) { delete(r.Samples[1].Families, metrics.QueueCapacityFamily) }, 0, 0, rules.Finding},
		{"ambiguous queues on one exporter", func(r metrics.Result) {
			for _, s := range r.Samples {
				for _, name := range []string{metrics.QueueSizeFamily, metrics.QueueCapacityFamily} {
					f := s.Families[name]
					other := proto.CloneOf(f.Metric[0])
					setInvestigationLabel(other, "route", "other-private")
					f.Metric = append(f.Metric, other)
				}
			}
		}, 0, 0, rules.Finding},
		{"counter reset", func(r metrics.Result) {
			r.Samples[1].Families[contextRefusedLogs].Metric[0].Counter.Value = proto.Float64(1)
		}, 0, 1, rules.Unknown},
		{"observed zero refusals", func(r metrics.Result) {
			r.Samples[1].Families[contextRefusedLogs].Metric[0].Counter.Value = proto.Float64(33)
		}, 0, 1, rules.Pass},
		{"missing refusals", func(r metrics.Result) { delete(r.Samples[1].Families, contextRefusedLogs) }, 0, 1, rules.Unknown},
		{"ambiguous refusal series", func(r metrics.Result) {
			f := r.Samples[1].Families[contextRefusedLogs]
			f.Metric = append(f.Metric, proto.CloneOf(f.Metric[0]))
		}, 0, 1, rules.Unknown},
		{"ambiguous RSS", func(r metrics.Result) {
			f := r.Samples[1].Families[processRSS]
			f.Metric = append(f.Metric, proto.CloneOf(f.Metric[0]))
		}, 1, 0, rules.Finding},
		{"missing RSS", func(r metrics.Result) { delete(r.Samples[1].Families, processRSS) }, 1, 0, rules.Finding},
		{"refusal host conflicts with target metadata", func(r metrics.Result) {
			for _, s := range r.Samples {
				setRefusalLabel(s.Families["target_info"].Metric[0], "host_name", "target-private")
				setRefusalLabel(s.Families[contextRefusedLogs].Metric[0], "host_name", "other-private")
			}
		}, 0, 1, rules.Finding},
		{"queue from another source", func(r metrics.Result) {
			for _, s := range r.Samples {
				for _, f := range []string{metrics.QueueSizeFamily, metrics.QueueCapacityFamily} {
					setInvestigationLabel(s.Families[f].Metric[0], "service_instance_id", "other-private")
				}
			}
		}, 0, 0, rules.Finding},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := queueContextSamples(t, []float64{3.5, 4}, []float64{1024, 2048}, []float64{33, 125})
			tc.edit(result)
			r := NewInspectOverview(result, failureCadence, "", false)
			assertQueueContextCounts(t, r, tc.wantReceiver, tc.wantRSS)
			if r.CounterRules[2].Outcome != tc.wantRefusal || r.MeetsThreshold("warning") != r.Inspect.MeetsThreshold("warning") {
				t.Fatalf("unexpected independent refusal outcome or gate: %+v", r.CounterRules[2])
			}
		})
	}
}

func TestQueueContextResourceLabeledRSSAndRestart(t *testing.T) {
	result := queueContextSamples(t, []float64{3.5, 4}, []float64{1024, 2048}, []float64{33, 125})
	for i, s := range overviewProcessFixturePair(t).Samples {
		for _, f := range []string{"target_info", processRSS, processCPU, contextUptime} {
			result.Samples[i].Families[f] = s.Families[f]
		}
	}
	r := NewInspectOverview(result, failureCadence, "", false)
	c := assertQueueContextCounts(t, r, 1, 1).ProcessRSS[0]
	if c.RSS.ChangeBytes != 5656576 || c.RSS.Scope != "instance" {
		t.Fatalf("wrong resource-labeled instance measurement: %+v", c)
	}
	for _, output := range [][]byte{r.TerminalText(0, true), inspectOverviewJSON(t, r)} {
		for _, private := range []string{"fixture-node", "fixture-cluster", "fixture-agent", "fixture-instance", "service_instance_id"} {
			if bytes.Contains(output, []byte(private)) {
				t.Errorf("resource identity leaked: %q", private)
			}
		}
	}
	result.Samples[1].Families[contextUptime].Metric[0].Counter.Value = proto.Float64(0.1)
	r = NewInspectOverview(result, failureCadence, "", false)
	assertQueueContextCounts(t, r, 0, 0)
	if r.CounterRules[2].Outcome != rules.Finding || r.Rule.Outcome != rules.Finding {
		t.Fatal("stricter context continuity should leave legacy findings intact")
	}
}

func queueContextSamples(t *testing.T, queue, rss, refusals []float64) metrics.Result {
	t.Helper()
	var result metrics.Result
	for i, size := range queue {
		s := overviewFixtureResult(t).Samples[0]
		s.Slot = s.Slot.Add(time.Duration(i) * failureCadence)
		s.CapturedAt = s.CapturedAt.Add(time.Duration(i) * failureCadence)
		s.Families[metrics.QueueSizeFamily].Metric[0].Gauge.Value = proto.Float64(size)
		s.Families[processRSS].Metric[0].Gauge.Value = proto.Float64(rss[i])
		s.Families[contextRefusedLogs].Metric[0].Counter.Value = proto.Float64(refusals[i])
		delete(s.Families, enqueueFamily)
		delete(s.Families, "otelcol_exporter_send_failed_log_records")
		result.Samples = append(result.Samples, s)
	}
	return result
}

func assertQueueContextCounts(t *testing.T, r InspectOverview, refusals, rss int) *queueContext {
	t.Helper()
	c := r.QueueContext
	if refusals+rss == 0 {
		if c != nil || bytes.Contains(r.TerminalText(0, true), []byte("CO-TEMPORAL QUEUE CONTEXT")) || bytes.Contains(inspectOverviewJSON(t, r), []byte(`"queue_context"`)) {
			t.Fatalf("unexpected context: %+v", c)
		}
	} else if c == nil || len(c.ReceiverRefusals) != refusals || len(c.ProcessRSS) != rss {
		t.Fatalf("want %d receiver and %d RSS contexts, got %+v", refusals, rss, c)
	}
	return c
}

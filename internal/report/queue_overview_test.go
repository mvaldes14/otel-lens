package report

import (
	"slices"
	"testing"
	"time"

	"github.com/mvaldes14/otel-lens/internal/metrics"
	"github.com/mvaldes14/otel-lens/internal/rules"
	dto "github.com/prometheus/client_model/go"
	"google.golang.org/protobuf/proto"
)

const enqueueFamily = "otelcol_exporter_enqueue_failed_log_records"
const sendFamily = "otelcol_exporter_send_failed_log_records"

func queueOverviewOf(t *testing.T, r InspectOverview) *overviewQueue {
	t.Helper()
	for _, g := range r.OperationalOverview.Groups {
		if g.Kind == metrics.ExporterQueue && len(g.Series) == 1 && g.Series[0].Queue != nil {
			return g.Series[0].Queue
		}
	}
	t.Fatal("expected a single observed logs queue")
	return nil
}

func TestSharedQueueMeasurementAndRule(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(metrics.Sample)
		want   rules.Outcome
	}{
		{"different exporter type", func(s metrics.Sample) {
			for _, name := range []string{metrics.QueueSizeFamily, metrics.QueueCapacityFamily, enqueueFamily, sendFamily} {
				for _, label := range s.Families[name].Metric[0].Label {
					if label.GetName() == "exporter" {
						label.Value = proto.String("otlp/custom-private")
					}
				}
			}
		}, rules.Finding},
		{"incompatible HELP", func(s metrics.Sample) {
			s.Families[metrics.QueueCapacityFamily].Help = proto.String("Not the queue capacity (bytes).")
		}, rules.Unknown},
		{"missing queue counterpart", func(s metrics.Sample) {
			delete(s.Families, metrics.QueueCapacityFamily)
		}, rules.Unknown},
		{"observed restart", func(s metrics.Sample) {
			s.Families["otelcol_process_uptime"].Metric[0].Counter.Value = proto.Float64(0)
		}, rules.Unknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := overviewFixtureResult(t)
			if tc.want == rules.Finding {
				tc.change(result.Samples[0])
			}
			tc.change(result.Samples[1])
			r := NewInspectOverview(result, 5*time.Second, "", false)
			if r.Rule.Outcome != tc.want {
				t.Fatalf("RUN001 got %s, want %s", r.Rule.Outcome, tc.want)
			}
			for _, g := range r.OperationalOverview.Groups {
				if g.Kind != metrics.ExporterQueue {
					continue
				}
				for _, s := range g.Series {
					if got := s.Queue != nil && s.Queue.NetRate != nil; got != (tc.want == rules.Finding) {
						t.Fatalf("queue rate and RUN001 disagreed on interval validity: %+v", s)
					}
				}
			}
		})
	}
}

func TestQueueFailureEvidenceUsesExactWindow(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		change                func(metrics.Result)
		wantEnqueue, wantSend *float64
	}{
		{"observed", func(metrics.Result) {}, proto.Float64(92), proto.Float64(7)},
		{"zero distinct from missing", func(r metrics.Result) {
			a, b := r.Samples[0].Families, r.Samples[1].Families
			b[enqueueFamily].Metric[0].Counter.Value = a[enqueueFamily].Metric[0].Counter.Value
			delete(b, sendFamily)
		}, proto.Float64(0), nil},
		{"conflicting common label and counter reset", func(r metrics.Result) {
			for _, sample := range r.Samples {
				for _, name := range []string{metrics.QueueSizeFamily, metrics.QueueCapacityFamily} {
					sample.Families[name].Metric[0].Label = append(sample.Families[name].Metric[0].Label,
						&dto.LabelPair{Name: proto.String("route"), Value: proto.String("queue-private")})
				}
				row := sample.Families[enqueueFamily].Metric[0]
				row.Label = append(row.Label, &dto.LabelPair{Name: proto.String("route"), Value: proto.String("counter-private")})
			}
			r.Samples[1].Families[sendFamily].Metric[0].Counter.Value = proto.Float64(0)
		}, nil, nil},
		{"send alias changed", func(r metrics.Result) {
			f := r.Samples[1].Families
			f[sendFamily].Name = proto.String(sendFamily + "_total")
			f[sendFamily+"_total"] = f[sendFamily]
			delete(f, sendFamily)
		}, proto.Float64(92), nil},
		{"competing send series", func(r metrics.Result) {
			for _, sample := range r.Samples {
				f := sample.Families[sendFamily]
				row := proto.Clone(f.Metric[0]).(*dto.Metric)
				row.Label = append(row.Label, &dto.LabelPair{Name: proto.String("route"), Value: proto.String("send-other-private")})
				f.Metric = append(f.Metric, row)
			}
		}, proto.Float64(92), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := overviewFixtureResult(t)
			tc.change(result)
			q := queueOverviewOf(t, NewInspectOverview(result, 5*time.Second, "", false))
			if q.NetRate == nil || q.Failures == nil {
				t.Fatal("missing queue interval")
			}
			check := func(got *rules.CounterDelta, want *float64) {
				if want == nil && got == nil {
					return
				}
				if want == nil || got == nil || got.Delta != *want || !got.From.Equal(q.NetRate.From) || !got.Through.Equal(q.NetRate.Through) {
					t.Errorf("counter evidence outside expected window or delta: %+v", got)
				}
			}
			check(q.Failures.Enqueue, tc.wantEnqueue)
			check(q.Failures.Send, tc.wantSend)
		})
	}
}

func TestQueueFailureEvidenceUsesLatestDeltaNotRuleMaximum(t *testing.T) {
	result := overviewFixtureResult(t)
	third := overviewFixtureResult(t).Samples[1]
	third.Slot = third.Slot.Add(5 * time.Second)
	third.CapturedAt = third.CapturedAt.Add(5 * time.Second)
	third.Families[enqueueFamily].Metric[0].Counter.Value = proto.Float64(130)
	third.Families[metrics.QueueSizeFamily].Metric[0].Gauge.Value = proto.Float64(3)
	result.Samples = append(result.Samples, third)
	r := NewInspectOverview(result, 5*time.Second, "", false)
	q := queueOverviewOf(t, r)
	if q.NetRate == nil || q.NetRate.Value != -0.2 || q.Failures == nil || q.Failures.Enqueue == nil || q.Failures.Enqueue.Delta != 5 {
		t.Fatalf("expected five enqueue-failed log records during the shrinking queue interval: %+v", q)
	}
	if got := r.CounterRules[0].Series[0].Evidence.Delta; got != 92 {
		t.Fatalf("legacy rule no longer shows largest delta: %v", got)
	}
}

func TestNonLogQueueIsMeasuredWithoutChangingRUN001Scope(t *testing.T) {
	result := overviewFixtureResult(t)
	for _, sample := range result.Samples {
		for _, name := range []string{metrics.QueueSizeFamily, metrics.QueueCapacityFamily} {
			for _, label := range sample.Families[name].Metric[0].Label {
				if label.GetName() == "data_type" {
					label.Value = proto.String("metrics")
				}
			}
		}
	}
	r := NewInspectOverview(result, 5*time.Second, "", false)
	if r.Rule.Outcome != rules.Unknown || len(r.Exporters) != 0 {
		t.Fatal("RUN001 logs scope expanded to metrics")
	}
	for _, g := range r.OperationalOverview.Groups {
		if g.Kind == metrics.ExporterMetricsQueue && len(g.Series) == 1 {
			q := g.Series[0].Queue
			if q != nil && q.NetRate != nil && q.OccupancyPercent == 100 && q.Failures == nil {
				return
			}
		}
	}
	t.Fatal("missing metrics queue or incorrectly attributed logs failure counters")
}

func TestQueueFailureCorrelationRejectsCounterAliasCollision(t *testing.T) {
	result := overviewFixtureResult(t)
	third := overviewFixtureResult(t).Samples[1]
	third.Slot = third.Slot.Add(5 * time.Second)
	third.CapturedAt = third.CapturedAt.Add(5 * time.Second)
	alias := proto.CloneOf(third.Families[enqueueFamily])
	alias.Name = proto.String(enqueueFamily + "_total")
	third.Families[alias.GetName()] = alias
	// Preserve the earlier valid positive delta and keep that pair as the
	// latest usable queue trend. The subsequent alias collision remains visible.
	delete(third.Families, metrics.QueueSizeFamily)
	result.Samples = append(result.Samples, third)

	r := NewInspectOverview(result, 5*time.Second, "", false)
	if r.CounterRules[0].Outcome != rules.Finding {
		t.Fatal("independently observed enqueue failure was lost")
	}
	q := queueOverviewOf(t, r)
	if q.Failures == nil || q.Failures.Enqueue != nil || q.Failures.Send == nil {
		t.Fatalf("queue correlation did not isolate the enqueue alias collision: %+v", q.Failures)
	}
	checks := evaluateRuntime(result, 5*time.Second, "")
	mixed := rules.EvaluateMixedQueueEnqueue(checks.pressure, checks.counters[0])
	if mixed.Outcome != rules.Unknown || !slices.Contains(mixed.Gaps, "ambiguous_counter_aliases") || !slices.Contains(mixed.Gaps, "ambiguous_correlation_identity") {
		t.Fatalf("MIX001 correlated ambiguous enqueue evidence: %+v", mixed)
	}
}

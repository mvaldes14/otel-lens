package rules

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mvaldes14/otel-lens/internal/metrics"
	"github.com/prometheus/common/expfmt"
	"github.com/prometheus/common/model"
)

func TestEvaluateMixedQueueEnqueue(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	window := func(from, through int) *QueueWindow {
		return &QueueWindow{From: start.Add(time.Duration(from) * time.Second), Through: start.Add(time.Duration(through) * time.Second), Observations: through - from + 1, Capacity: 100, MinSize: 90, MaxSize: 100}
	}
	interval := func(from, through int, delta float64) CounterDelta {
		return CounterDelta{From: start.Add(time.Duration(from) * time.Second), Through: start.Add(time.Duration(through) * time.Second), Delta: delta}
	}
	labels := map[string]string{"exporter": "otlphttp/private", "service.name": "collector-a"}
	queueTarget := func(outcome Outcome, high, valid *QueueWindow, gaps ...string) QueuePressureTarget {
		return QueuePressureTarget{Exporter: "exporter#1", Outcome: outcome, Window: high, validWindow: valid,
			exporterID: "otlphttp/private", signal: "logs", labels: labels, Gaps: gaps}
	}
	counterTarget := func(outcome Outcome, intervals []CounterDelta, labels map[string]string, gaps ...string) CounterTarget {
		return CounterTarget{Label: "series#1", Outcome: outcome, exporterID: "otlphttp/private", labels: labels,
			intervals: intervals, ValidIntervals: len(intervals), Gaps: gaps}
	}
	qFinding := queueTarget(Finding, window(0, 5), window(0, 5))
	qFindingLong := qFinding
	qFindingLong.pressureWindows = []QueueWindow{*window(0, 25)}
	qFindingEarly := qFinding
	qFindingEarly.pressureWindows = []QueueWindow{*window(0, 5), *window(15, 20)}
	cFinding := counterTarget(Finding, []CounterDelta{interval(0, 5, 2)}, labels)
	qPass := queueTarget(Pass, nil, window(0, 10))
	cPass := counterTarget(Pass, []CounterDelta{interval(0, 5, 0), interval(5, 10, 0)}, labels)

	for _, tc := range []struct {
		name    string
		queue   QueuePressureReport
		enqueue CounterReport
		want    Outcome
		wantGap string
	}{
		{"correlated finding", QueuePressureReport{Targets: []QueuePressureTarget{qFinding}}, CounterReport{ID: "RUN002", Targets: []CounterTarget{cFinding}}, Finding, ""},
		{"correlated finding in earlier pressure window", QueuePressureReport{Targets: []QueuePressureTarget{qFindingEarly}}, CounterReport{ID: "RUN002", Targets: []CounterTarget{cFinding}}, Finding, ""},
		{"correlated finding late in sustained pressure", QueuePressureReport{Targets: []QueuePressureTarget{qFindingLong}}, CounterReport{ID: "RUN002", Targets: []CounterTarget{counterTarget(Finding, []CounterDelta{interval(10, 15, 2)}, labels)}}, Finding, ""},
		{"healthy overlap", QueuePressureReport{Targets: []QueuePressureTarget{qPass}}, CounterReport{ID: "RUN002", Targets: []CounterTarget{cPass}}, Pass, ""},
		{"queue pressure without enqueue increase", QueuePressureReport{Targets: []QueuePressureTarget{qFinding}}, CounterReport{ID: "RUN002", Targets: []CounterTarget{counterTarget(Pass, []CounterDelta{interval(0, 5, 0)}, labels)}}, Pass, ""},
		{"enqueue increase without queue pressure", QueuePressureReport{Targets: []QueuePressureTarget{qPass}}, CounterReport{ID: "RUN002", Targets: []CounterTarget{counterTarget(Finding, []CounterDelta{interval(0, 5, 2), interval(5, 10, 0)}, labels)}}, Pass, ""},
		{"missing enqueue series", QueuePressureReport{Targets: []QueuePressureTarget{qFinding}}, CounterReport{ID: "RUN002"}, Unknown, "missing_enqueue_evidence"},
		{"mismatched exporter identity", QueuePressureReport{Targets: []QueuePressureTarget{qFinding}}, CounterReport{ID: "RUN002", Targets: []CounterTarget{{Outcome: Finding, exporterID: "otlphttp/other", labels: map[string]string{"exporter": "otlphttp/other"}, intervals: []CounterDelta{interval(0, 5, 2)}}}}, Unknown, "missing_queue_evidence"},
		{"ambiguous queue series", QueuePressureReport{Targets: []QueuePressureTarget{qFinding, qFinding}}, CounterReport{ID: "RUN002", Targets: []CounterTarget{cFinding}}, Unknown, "ambiguous_queue_identity"},
		{"ambiguous counter series", QueuePressureReport{Targets: []QueuePressureTarget{qFinding}}, CounterReport{ID: "RUN002", Targets: []CounterTarget{cFinding, cFinding}}, Unknown, "ambiguous_enqueue_identity"},
		{"positive counter outside pressure interval", QueuePressureReport{Targets: []QueuePressureTarget{queueTarget(Finding, window(10, 15), window(10, 15))}}, CounterReport{ID: "RUN002", Targets: []CounterTarget{counterTarget(Finding, []CounterDelta{interval(0, 5, 2)}, labels)}}, Unknown, "non_overlapping_valid_intervals"},
		{"partial counter evidence", QueuePressureReport{Targets: []QueuePressureTarget{qPass}}, CounterReport{ID: "RUN002", Targets: []CounterTarget{counterTarget(Unknown, []CounterDelta{interval(0, 5, 0)}, labels, "counter_reset")}}, Unknown, "incomplete_source_evidence"},
		{"reset gap", QueuePressureReport{Targets: []QueuePressureTarget{qFinding}}, CounterReport{ID: "RUN002", Targets: []CounterTarget{counterTarget(Unknown, nil, labels, "counter_reset")}}, Unknown, "incomplete_source_evidence"},
		{"capacity discontinuity", QueuePressureReport{Targets: []QueuePressureTarget{queueTarget(Unknown, nil, nil, "queue_capacity_changed")}}, CounterReport{ID: "RUN002", Targets: []CounterTarget{cFinding}}, Unknown, "insufficient_queue_window"},
		{"shared label mismatch", QueuePressureReport{Targets: []QueuePressureTarget{qFinding}}, CounterReport{ID: "RUN002", Targets: []CounterTarget{counterTarget(Finding, []CounterDelta{interval(0, 5, 2), interval(5, 10, 0)}, map[string]string{"exporter": "otlphttp/private", "service.name": "other"})}}, Unknown, "incompatible_exporter_labels"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := EvaluateMixedQueueEnqueue(tc.queue, tc.enqueue)
			if got.Outcome != tc.want {
				t.Fatalf("outcome = %s, want %s: %+v", got.Outcome, tc.want, got)
			}
			if len(got.Targets) == 0 {
				t.Fatalf("expected target gap evidence: %+v", got)
			}
			if tc.wantGap != "" && !contains(got.Targets[0].Gaps, tc.wantGap) {
				t.Fatalf("missing gap %q: %+v", tc.wantGap, got.Targets[0])
			}
			if tc.want == Finding && got.Targets[0].EnqueueDelta == nil {
				t.Fatalf("finding lacks overlapping counter evidence: %+v", got.Targets[0])
			}
		})
	}
}

func TestMixedQueueEnqueueRuntimeFixtures(t *testing.T) {
	const root = "../../testdata/runtime/snapshots"
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	const cadence = 5 * time.Second
	for _, release := range []string{"0.144.0", "0.166.0"} {
		for _, scenario := range []string{"healthy", "failed"} {
			t.Run(release+"/"+scenario, func(t *testing.T) {
				var samples []metrics.Sample
				for i, suffix := range []string{"-1.prom", "-2.prom"} {
					body, err := os.ReadFile(filepath.Join(root, "contrib-"+release, scenario+suffix))
					if err != nil {
						t.Fatal(err)
					}
					parser := expfmt.NewTextParser(model.LegacyValidation)
					families, err := parser.TextToMetricFamilies(bytes.NewReader(body))
					if err != nil {
						t.Fatal(err)
					}
					at := start.Add(time.Duration(i) * cadence)
					samples = append(samples, metrics.Sample{Slot: at, CapturedAt: at.Add(time.Millisecond), Families: families})
				}
				queueData := metrics.NormalizeQueues(samples, "")
				queues := EvaluateQueuePressure(queueData, cadence)
				var enqueue CounterReport
				for _, data := range metrics.NormalizeCountersWithQueues(queueData) {
					if data.Kind == metrics.EnqueueFailures {
						enqueue = EvaluateCounterChange(data, cadence)
					}
				}
				mixed := EvaluateMixedQueueEnqueue(queues, enqueue)
				want := Unknown // absent healthy enqueue series is not zero
				if scenario == "failed" {
					want = Finding
				}
				if mixed.Outcome != want {
					t.Fatalf("MIX001 = %s, want %s: %+v", mixed.Outcome, want, mixed)
				}
			})
		}
	}
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

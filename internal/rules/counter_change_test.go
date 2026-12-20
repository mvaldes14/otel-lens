package rules

import (
	"slices"
	"testing"
	"time"

	"github.com/mvaldes14/otel-lens/internal/metrics"
)

func TestNonLogCounterKeepsZeroWithoutPassingInterruptedSeries(t *testing.T) {
	const cadence = time.Second
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	data := metrics.CounterData{Kind: metrics.EnqueueFailures, Signal: "metrics"}
	for i, v := range []float64{9, 9, 2} {
		at := start.Add(time.Duration(i) * cadence)
		data.Frames = append(data.Frames, metrics.CounterFrame{Slot: at, CapturedAt: at, Series: map[string]float64{"series": v}})
	}
	r := EvaluateCounterChange(data, cadence)
	if r.Outcome != Unknown || len(r.Targets) != 1 {
		t.Fatalf("zero interval masked a later reset: %+v", r)
	}
	s := r.Targets[0]
	if s.Outcome != Unknown || !slices.Contains(s.Gaps, "counter_reset") || s.Evidence == nil || s.Evidence.Delta != 0 {
		t.Fatalf("want reset gap and retained observed zero: %+v", s)
	}
	at := start.Add(3 * cadence)
	data.Frames = append(data.Frames, metrics.CounterFrame{Slot: at, CapturedAt: at, Series: map[string]float64{"series": 5}})
	r = EvaluateCounterChange(data, cadence)
	if r.Outcome != Finding || r.Targets[0].Evidence == nil || r.Targets[0].Evidence.Delta != 3 {
		t.Fatalf("positive interval after reset no longer independently qualifies: %+v", r)
	}
}

func TestCounterIntervals(t *testing.T) {
	const cadence = time.Second
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	point := func(v float64) map[string]float64 { return map[string]float64{"private-labels": v} }
	for _, kind := range []metrics.CounterKind{metrics.EnqueueFailures, metrics.SendFailures, metrics.ReceiverRefusals} {
		for _, tc := range []struct {
			name, gap string
			series    []map[string]float64
			slots     []int
			outcome   Outcome
			delta     float64
		}{
			{"positive under five seconds", "", []map[string]float64{point(1), point(2)}, nil, Finding, 1},
			{"observed zero change", "", []map[string]float64{point(3), point(3)}, nil, Pass, 0},
			{"reset", "counter_reset", []map[string]float64{point(33), point(1)}, nil, Unknown, 0},
			{"recovers after reset", "counter_reset", []map[string]float64{point(33), point(1), point(2)}, nil, Finding, 1},
			{"missing sample", "missing_counter_series", []map[string]float64{point(3), nil, point(9)}, nil, Unknown, 0},
			{"failed scrape", "discontinuous_counter_samples", []map[string]float64{point(3), point(5)}, []int{0, 2}, Unknown, 0},
			{"resume after failed scrape", "discontinuous_counter_samples", []map[string]float64{point(3), point(5), point(7)}, []int{0, 2, 3}, Finding, 2},
			{"no reuse across identity change", "missing_counter_series", []map[string]float64{point(3), {"other-private-labels": 9}}, nil, Unknown, 0},
			{"positive interval is not sum", "", []map[string]float64{point(1), point(2), point(5)}, nil, Finding, 3},
		} {
			t.Run(string(kind)+"/"+tc.name, func(t *testing.T) {
				data := metrics.CounterData{Kind: kind}
				for i, s := range tc.series {
					j := i
					if tc.slots != nil {
						j = tc.slots[i]
					}
					at := start.Add(time.Duration(j) * cadence)
					data.Frames = append(data.Frames, metrics.CounterFrame{Slot: at, CapturedAt: at, Series: s})
				}
				r := EvaluateCounterChange(data, cadence)
				if r.Outcome != tc.outcome {
					t.Fatalf("want %s: %+v", tc.outcome, r)
				}
				var evidence *CounterDelta
				var gap bool
				for _, target := range r.Targets {
					gap = gap || slices.Contains(target.Gaps, tc.gap)
					if target.Evidence != nil {
						evidence = target.Evidence
					}
				}
				if (tc.gap != "" && !gap) || (evidence == nil) != (tc.outcome == Unknown) || (evidence != nil && evidence.Delta != tc.delta) {
					t.Fatalf("want gap %q and eligible delta %g: %+v", tc.gap, tc.delta, r)
				}
			})
		}
	}
}

func TestCounterTargetObservedIncrease(t *testing.T) {
	target := CounterTarget{intervals: []CounterDelta{{Delta: 2}, {Delta: 0}, {Delta: 3.5}}}
	total, ok := target.ObservedIncrease()
	if !ok || total != 5.5 {
		t.Fatalf("total=%v ok=%v", total, ok)
	}
	zero, ok := (CounterTarget{intervals: []CounterDelta{{Delta: 0}}}).ObservedIncrease()
	if !ok || zero != 0 {
		t.Fatalf("zero total=%v ok=%v", zero, ok)
	}
	if _, ok := (CounterTarget{}).ObservedIncrease(); ok {
		t.Fatal("missing intervals must not look like observed zero")
	}
}

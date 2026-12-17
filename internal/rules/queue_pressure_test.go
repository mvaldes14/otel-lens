package rules

import (
	"slices"
	"testing"
	"time"

	"github.com/mvaldes14/otel-lens/internal/metrics"
)

func TestQueuePressureWindows(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	point := func(size, capacity float64) metrics.QueuePoint {
		return metrics.QueuePoint{Size: size, Capacity: capacity}
	}
	for _, tc := range []struct {
		name     string
		points   []metrics.QueuePoint
		interval time.Duration
		skipSlot int
		want     Outcome
		gap      string
	}{
		{"at threshold", []metrics.QueuePoint{point(80, 100), point(80, 100)}, 5, -1, Finding, ""},
		{"below threshold", []metrics.QueuePoint{point(79, 100), point(85, 100)}, 5, -1, Pass, ""},
		{"dip breaks streak", []metrics.QueuePoint{point(95, 100), point(70, 100), point(95, 100)}, 3, -1, Pass, ""},
		{"zero observed", []metrics.QueuePoint{point(0, 100), point(0, 100)}, 5, -1, Pass, ""},
		{"short unchanged window", []metrics.QueuePoint{point(100, 100), point(100, 100)}, 4, -1, Unknown, "insufficient_window"},
		{"capacity changed", []metrics.QueuePoint{point(100, 100), point(200, 200)}, 5, -1, Unknown, "queue_capacity_changed"},
		{"restart after capacity change", []metrics.QueuePoint{point(100, 100), point(200, 200), point(200, 200)}, 5, -1, Finding, "queue_capacity_changed"},
		{"missing pair", []metrics.QueuePoint{point(100, 100), {Gap: "missing_queue_pair"}, point(100, 100)}, 5, -1, Unknown, "missing_queue_pair"},
		{"missed scrape", []metrics.QueuePoint{point(100, 100), point(100, 100)}, 5, 1, Unknown, "discontinuous_queue_samples"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var data metrics.QueueData
			interval := tc.interval * time.Second
			for i, point := range tc.points {
				slot := i
				if tc.skipSlot >= 0 && i >= tc.skipSlot {
					slot++
				}
				at := start.Add(time.Duration(slot) * interval)
				data.Frames = append(data.Frames, metrics.QueueFrame{Slot: at, CapturedAt: at,
					Queues: map[string]metrics.QueuePoint{"otlphttp/private": point}})
			}
			r := EvaluateQueuePressure(data, interval)
			if r.Outcome != tc.want || len(r.Targets) != 1 || r.Targets[0].Exporter != "exporter#1" ||
				(tc.gap != "" && !slices.Contains(r.Targets[0].Gaps, tc.gap)) {
				t.Fatalf("want %s, gap %s; got %+v", tc.want, tc.gap, r)
			}
			if w := r.Targets[0].Window; (w == nil) != (tc.want == Unknown) {
				t.Fatalf("unexpected window for %s: %+v", tc.want, w)
			}
		})
	}
}

func TestQueuePressureDoesNotJoinExporters(t *testing.T) {
	t0 := time.Now()
	t1 := t0.Add(5 * time.Second)
	data := metrics.QueueData{Frames: []metrics.QueueFrame{
		{Slot: t0, CapturedAt: t0, Queues: map[string]metrics.QueuePoint{"otlphttp/z-secret": {Size: 10, Capacity: 10}}},
		{Slot: t1, CapturedAt: t1, Queues: map[string]metrics.QueuePoint{"otlphttp/a-secret": {Size: 10, Capacity: 10}}},
	}}
	r := EvaluateQueuePressure(data, 5*time.Second)
	if r.Outcome != Unknown || len(r.Targets) != 2 || r.Targets[0].Exporter != "exporter#1" || !r.Targets[0].Latest.At.Equal(t1) {
		t.Fatalf("unexpected target join or ordering: %+v", r)
	}
}

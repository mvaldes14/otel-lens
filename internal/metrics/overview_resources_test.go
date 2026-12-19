package metrics

import (
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
)

const (
	heapFamily   = "otelcol_process_runtime_heap_alloc_bytes"
	allocFamily  = "otelcol_process_runtime_total_alloc_bytes"
	uptimeFamily = "otelcol_process_uptime"
)

func TestOverviewResourceFixtures(t *testing.T) {
	for _, tc := range []struct {
		release   string
		heap      float64
		allocated float64
		uptime    float64
	}{
		{"0.144.0", 37825696, 64261504, 7.411465372},
		{"0.166.0", 43722992, 59438384, 7.389251976},
	} {
		t.Run(tc.release, func(t *testing.T) {
			r := Result{Samples: []Sample{overviewFixture(t, tc.release, "healthy-1", 0), overviewFixture(t, tc.release, "healthy-2", 1)}}
			for _, want := range []struct {
				kind  OverviewKind
				value float64
			}{{ProcessHeap, tc.heap}, {ProcessUptime, tc.uptime}, {ProcessAllocRate, tc.allocated / 5.5}} {
				g := overviewGroupOf(t, r, want.kind)
				s := oneOverviewSeries(t, g)
				if g.Role != "instance" || g.Signal != "" || len(g.Gaps) != 0 || len(s.Gaps) != 0 {
					t.Fatalf("unexpected %s scope or gaps: %+v", want.kind, g)
				}
				if want.kind == ProcessAllocRate {
					if len(s.Windows) != 1 || s.Windows[0].Value != want.value {
						t.Fatalf("allocation rate: got %+v, want %g bytes/s", s.Windows, want.value)
					}
				} else if len(s.Windows) != 0 || s.Latest == nil || s.Latest.Value != want.value || !s.Latest.At.Equal(r.Samples[1].CapturedAt) {
					t.Fatalf("%s instant: got %+v, want %g", want.kind, s.Latest, want.value)
				}
			}
		})
	}
}

func TestOverviewResourceSummariesUseLatestContiguousWindow(t *testing.T) {
	// Two usable but separated runs. The older one has a much higher CPU
	// reading; neither that run nor the missed slot belongs in the summary.
	var r Result
	for i, slot := range []int{0, 1, 3, 4, 5} {
		s := overviewFixture(t, "0.166.0", "healthy-1", slot)
		s.CapturedAt = s.Slot.Add(time.Duration([]int{1, 1, 2, 1, 3}[i]) * time.Second)
		s.Families[cpuFamily].Metric[0].Counter.Value = proto.Float64([]float64{10, 35, 40, 42, 49}[i])
		s.Families[rssFamily].Metric[0].Gauge.Value = proto.Float64([]float64{100, 900, 800, 500, 700}[i])
		r.Samples = append(r.Samples, s)
	}
	cpu := oneOverviewSeries(t, overviewGroupOf(t, r, ProcessCPU))
	average, peak := cpu.CPUConsumption()
	if average == nil || average.Value != 9.0/11 || !average.From.At.Equal(r.Samples[2].CapturedAt) || !average.Through.At.Equal(r.Samples[4].CapturedAt) {
		t.Fatalf("expected elapsed-weighted 9 CPU-seconds / 11 seconds, got %+v", average)
	}
	if peak == nil || peak.Value != 1 || !peak.From.At.Equal(r.Samples[3].CapturedAt) || !peak.Through.At.Equal(r.Samples[4].CapturedAt) {
		t.Fatalf("expected one core over the peak seven-second sample interval, got %+v", peak)
	}
	rss := oneOverviewSeries(t, overviewGroupOf(t, r, ProcessRSS))
	growth := rss.RSSGrowth()
	if growth == nil || growth.Value != -100 || !growth.From.At.Equal(r.Samples[2].CapturedAt) || !growth.Through.At.Equal(r.Samples[4].CapturedAt) {
		t.Fatalf("expected signed RSS shrinkage of 100 bytes, got %+v", growth)
	}

	// A newer point after another gap cannot borrow an older growth window.
	last := overviewFixture(t, "0.166.0", "healthy-2", 7)
	r.Samples = append(r.Samples, last)
	rss = oneOverviewSeries(t, overviewGroupOf(t, r, ProcessRSS))
	if rss.RSSGrowth() != nil || !rss.Latest.At.Equal(last.CapturedAt) || !slices.Contains(rss.Gaps, "insufficient_interval") {
		t.Fatalf("expected latest RSS but no bridging growth: %+v", rss)
	}
}

func TestOverviewAllocationResetIsNotZero(t *testing.T) {
	r := fixturePair(t)
	r.Samples[1].Families[allocFamily].Metric[0].Counter.Value = proto.Float64(0)
	g := overviewGroupOf(t, r, ProcessAllocRate)
	s := oneOverviewSeries(t, g)
	if len(s.Windows) != 0 || !slices.Contains(s.Gaps, "counter_reset") {
		t.Fatalf("reset must not produce a rate: %+v", s)
	}
	last := overviewFixture(t, "0.166.0", "healthy-2", 2)
	last.Families[allocFamily].Metric[0].Counter.Value = proto.Float64(0)
	r.Samples = append(r.Samples, last)
	s = oneOverviewSeries(t, overviewGroupOf(t, r, ProcessAllocRate))
	if len(s.Windows) != 1 || s.Windows[0].Value != 0 || !s.Windows[0].From.At.Equal(r.Samples[1].CapturedAt) {
		t.Fatalf("unchanged counter after reset is an observed zero: %+v", s)
	}
}

func TestOverviewUptimeAfterRestartIsInstant(t *testing.T) {
	r := fixturePair(t)
	r.Samples[1].Families[uptimeFamily].Metric[0].Counter.Value = proto.Float64(.5)
	g := overviewGroupOf(t, r, ProcessUptime)
	if len(g.Series) != 2 || g.Series[1].Latest == nil || g.Series[1].Latest.Value != .5 || len(g.Series[1].Windows) != 0 || !slices.Contains(g.Gaps, "process_restart_observed") {
		t.Fatalf("new uptime should be reported without crossing observed restart: %+v", g)
	}
}

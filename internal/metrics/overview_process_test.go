package metrics

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	dto "github.com/prometheus/client_model/go"
	"google.golang.org/protobuf/proto"
)

func resourceProcessFixture(t *testing.T, capture, slot int) Sample {
	t.Helper()
	path := filepath.Join("..", "..", "testdata", "runtime", "process-identity", "signoz-0.144.5-"+strconv.Itoa(capture)+".prom")
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	families, status := parse(body)
	if status != "" {
		t.Fatalf("fixture status: %s", status)
	}
	at := time.Date(2026, 1, 1, 0, 0, slot*5, 0, time.UTC)
	// Unequal scrape latency: calculate CPU rate from capture, not cadence.
	return Sample{Slot: at, CapturedAt: at.Add(time.Duration(slot+1) * 500 * time.Millisecond), Families: families}
}

func resourceProcessPair(t *testing.T) Result {
	t.Helper()
	return Result{Samples: []Sample{resourceProcessFixture(t, 1, 0), resourceProcessFixture(t, 2, 1)}}
}

func TestOverviewResourceLabeledProcess(t *testing.T) {
	for _, withTarget := range []bool{true, false} {
		t.Run("target_info="+strconv.FormatBool(withTarget), func(t *testing.T) {
			r := resourceProcessPair(t)
			if !withTarget {
				for _, sample := range r.Samples {
					delete(sample.Families, "target_info")
				}
			}
			for _, want := range []struct {
				kind  OverviewKind
				value float64
			}{{ProcessCPU, 0.04 / 5.5}, {ProcessRSS, 5656576}} {
				g := overviewGroupOf(t, r, want.kind)
				s := oneOverviewSeries(t, g)
				if g.Role != "instance" || g.Signal != "" || len(g.Gaps) != 0 || len(s.Gaps) != 0 ||
					len(s.Windows) != 1 || math.Abs(s.Windows[0].Value-want.value) > 1e-12 ||
					!s.Windows[0].From.At.Equal(r.Samples[0].CapturedAt) || !s.Windows[0].Through.At.Equal(r.Samples[1].CapturedAt) {
					t.Fatalf("%s: incorrect scope, value or continuity: %+v", want.kind, g)
				}
				if want.kind == ProcessRSS && (s.Latest == nil || s.Latest.Value != 171593728 || s.RSSGrowth() == nil) {
					t.Fatalf("expected instantaneous RSS and growth, got %+v", s)
				}
			}
			for _, kind := range []OverviewKind{ProcessHeap, ProcessAllocRate, ProcessUptime} {
				if g := overviewGroupOf(t, r, kind); len(g.Series) != 0 {
					t.Fatalf("CPU/RSS eligibility must not widen %s: %+v", kind, g)
				}
			}
		})
	}
}

func TestOverviewResourceLabeledProcessRejectsAmbiguousOrInvalidEvidence(t *testing.T) {
	for _, tc := range []struct {
		name, gap string
		change    func(Sample)
		blocksRSS bool
	}{
		{"competing CPU replicas", "ambiguous_instance_series", func(s Sample) {
			f := s.Families[cpuFamily]
			other := proto.CloneOf(f.Metric[0])
			changeOverviewLabel(other, "service_instance_id", "fixture-other")
			f.Metric = append(f.Metric, other)
		}, false},
		{"CPU and RSS disagree", "conflicting_instance_identity", func(s Sample) {
			delete(s.Families, "target_info")
			changeOverviewLabel(s.Families[cpuFamily].Metric[0], "service_instance_id", "fixture-other")
		}, true},
		{"target and CPU disagree on host", "conflicting_instance_identity", func(s Sample) {
			delete(s.Families, rssFamily)
			changeOverviewLabel(s.Families[cpuFamily].Metric[0], "host_name", "fixture-other")
		}, true},
		{"ambiguous target", "ambiguous_instance_series", func(s Sample) {
			f := s.Families["target_info"]
			other := proto.CloneOf(f.Metric[0])
			changeOverviewLabel(other, "service_instance_id", "fixture-other")
			f.Metric = append(f.Metric, other)
		}, true},
		{"no usable instance marker", "unsupported_or_unattributed_series", func(s Sample) {
			changeOverviewLabel(s.Families[cpuFamily].Metric[0], "service_instance_id", " ")
		}, false},
		{"unknown resource even if present on target", "unsupported_or_unattributed_series", func(s Sample) {
			for _, family := range []string{cpuFamily, "target_info"} {
				changeOverviewLabel(s.Families[family].Metric[0], "process_slice", "fixture-slice")
			}
		}, false},
		{"unknown instrumentation scope", "unsupported_or_unattributed_series", func(s Sample) {
			changeOverviewLabel(s.Families[cpuFamily].Metric[0], "otel_scope_name", "not/collector/service")
		}, false},
		{"wrong HELP", "incompatible_metric_type_or_semantics", func(s Sample) {
			s.Families[cpuFamily].Help = proto.String("Total CPU user and system time in milliseconds")
		}, false},
		{"wrong type", "incompatible_metric_type_or_semantics", func(s Sample) {
			s.Families[cpuFamily].Type = dto.MetricType_GAUGE.Enum()
		}, false},
		{"wrong explicit unit", "incompatible_metric_type_or_semantics", func(s Sample) {
			s.Families[cpuFamily].Unit = proto.String("ms")
		}, false},
		{"competing aliases", "ambiguous_metric_aliases", func(s Sample) {
			// Keep both spellings in one scrape; never select a preferred row.
			other := proto.CloneOf(s.Families[cpuFamily])
			alias := cpuFamily + "_total"
			other.Name = proto.String(alias)
			s.Families[alias] = other
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := resourceProcessPair(t)
			contrib := fixturePair(t)
			for i := range r.Samples {
				r.Samples[i].Families[acceptedFamily] = contrib.Samples[i].Families[acceptedFamily]
			}
			tc.change(r.Samples[1])
			cpu := overviewGroupOf(t, r, ProcessCPU)
			if !slices.Contains(cpu.Gaps, tc.gap) || len(oneOverviewSeries(t, cpu).Windows) != 0 {
				t.Fatalf("incompatible CPU evidence accepted: %+v", cpu)
			}
			rss := oneOverviewSeries(t, overviewGroupOf(t, r, ProcessRSS))
			if rss.Latest.At.Equal(r.Samples[1].CapturedAt) == tc.blocksRSS || (rss.RSSGrowth() == nil) != tc.blocksRSS {
				t.Fatalf("RSS did not preserve independent evidence: %+v", rss)
			}
			accepted := oneOverviewSeries(t, overviewGroupOf(t, r, ReceiverAccepted))
			if len(accepted.Windows) != 1 || accepted.Windows[0].Value != 18 {
				t.Fatalf("process incompatibility affected an independent signal: %+v", accepted)
			}
		})
	}
}

func TestOverviewResourceLabeledProcessRecoversAfterRestart(t *testing.T) {
	r := resourceProcessPair(t)
	for slot, uptime := range []float64{0.2, 5.7} {
		s := resourceProcessFixture(t, slot+1, slot+2)
		s.Families[uptimeFamily].Metric[0].Counter.Value = proto.Float64(uptime)
		// Keep CPU monotonic so only compatible process uptime detects the restart.
		s.Families[cpuFamily].Metric[0].Counter.Value = proto.Float64(0.2 + 0.11*float64(slot))
		r.Samples = append(r.Samples, s)
	}
	for _, kind := range []OverviewKind{ProcessCPU, ProcessRSS} {
		g := overviewGroupOf(t, r, kind)
		if len(g.Series) != 2 || !slices.Contains(g.Gaps, "process_restart_observed") {
			t.Fatalf("expected distinct runs around restart: %+v", g)
		}
		for i, s := range g.Series {
			if len(s.Windows) != 1 || !s.Windows[0].From.At.Equal(r.Samples[2*i].CapturedAt) ||
				!s.Windows[0].Through.At.Equal(r.Samples[2*i+1].CapturedAt) {
				t.Fatalf("%s: window crossed the restart or did not recover: %+v", kind, g)
			}
		}
		latest := g.Series[1]
		if kind == ProcessCPU {
			average, peak := latest.CPUConsumption()
			if average == nil || peak == nil || math.Abs(average.Value-0.11/5.5) > 1e-12 || peak.Value != average.Value {
				t.Fatalf("CPU summary must use only the new run: %+v / %+v", average, peak)
			}
		} else if growth := latest.RSSGrowth(); growth == nil || growth.Value != 5656576 {
			t.Fatalf("RSS growth must use only the new run: %+v", growth)
		}
	}
}

func TestOverviewResourceLabeledProcessContinuity(t *testing.T) {
	for _, tc := range []struct {
		name, groupGap, seriesGap string
		mutate                    func(Sample)
		wantCPU, wantRSS          int
	}{
		{"new process without target metadata", "source_identity_changed", "", func(s Sample) {
			for _, family := range []string{cpuFamily, rssFamily, uptimeFamily} {
				changeOverviewLabel(s.Families[family].Metric[0], "service_instance_id", "fixture-other")
			}
		}, 0, 0},
		{"same ID with a changed resource label", "", "incomplete_series_observations", func(s Sample) {
			for _, family := range []string{cpuFamily, rssFamily, uptimeFamily} {
				changeOverviewLabel(s.Families[family].Metric[0], "k8s_cluster_name", "fixture-other")
			}
		}, 0, 0},
		{"same ID with a changed scope label", "", "incomplete_series_observations", func(s Sample) {
			for _, family := range []string{cpuFamily, rssFamily, uptimeFamily} {
				changeOverviewLabel(s.Families[family].Metric[0], "otel_scope_version", "fixture-other")
			}
		}, 0, 0},
		{"restart with same resource labels", "process_restart_observed", "", func(s Sample) {
			s.Families[uptimeFamily].Metric[0].Counter.Value = proto.Float64(0.2)
		}, 0, 0},
		{"decreasing uptime from an unrelated instance", "", "", func(s Sample) {
			m := s.Families[uptimeFamily].Metric[0]
			m.Counter.Value = proto.Float64(0.2)
			changeOverviewLabel(m, "service_instance_id", "fixture-other")
		}, 1, 1},
		{"CPU reset", "", "counter_reset", func(s Sample) {
			s.Families[cpuFamily].Metric[0].Counter.Value = proto.Float64(0.01)
		}, 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := resourceProcessPair(t)
			for _, s := range r.Samples {
				delete(s.Families, "target_info")
			}
			tc.mutate(r.Samples[1])
			for _, want := range []struct {
				kind    OverviewKind
				windows int
			}{{ProcessCPU, tc.wantCPU}, {ProcessRSS, tc.wantRSS}} {
				g := overviewGroupOf(t, r, want.kind)
				var windows int
				var latest bool
				var gaps []string
				for _, s := range g.Series {
					windows += len(s.Windows)
					gaps = append(gaps, s.Gaps...)
					latest = latest || s.Latest.At.Equal(r.Samples[1].CapturedAt)
				}
				if !latest || windows != want.windows || (tc.groupGap != "" && !slices.Contains(g.Gaps, tc.groupGap)) ||
					(want.windows == 0 && tc.seriesGap != "" && !slices.Contains(gaps, tc.seriesGap)) {
					t.Fatalf("incorrect process continuity after %s: %+v", tc.name, g)
				}
			}
		})
	}
}

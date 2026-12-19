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

const (
	overviewCadence = 5 * time.Second
	acceptedFamily  = "otelcol_receiver_accepted_log_records"
	sentFamily      = "otelcol_exporter_sent_log_records"
	cpuFamily       = "otelcol_process_cpu_seconds"
	rssFamily       = "otelcol_process_memory_rss"
)

func overviewFixture(t *testing.T, release, snapshot string, slot int) Sample {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "runtime", "snapshots", "contrib-"+release, snapshot+".prom"))
	if err != nil {
		t.Fatal(err)
	}
	families, status := parse(b)
	if status != "" {
		t.Fatalf("fixture status: %s", status)
	}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.FixedZone("fixture", 3600))
	at := start.Add(time.Duration(slot) * overviewCadence)
	return Sample{Slot: at, CapturedAt: at.Add(time.Duration(slot+1) * 500 * time.Millisecond), Families: families}
}

func fixturePair(t *testing.T) Result {
	t.Helper()
	return Result{Samples: []Sample{
		overviewFixture(t, "0.166.0", "healthy-1", 0),
		overviewFixture(t, "0.166.0", "healthy-2", 1),
	}}
}

func overviewGroupOf(t *testing.T, result Result, kind OverviewKind) OverviewGroup {
	t.Helper()
	for _, group := range ObserveOverview(result, overviewCadence) {
		if group.Kind == kind {
			return group
		}
	}
	t.Fatalf("missing group %s", kind)
	return OverviewGroup{}
}

func oneOverviewSeries(t *testing.T, group OverviewGroup) OverviewSeries {
	t.Helper()
	if len(group.Series) != 1 {
		t.Fatalf("%s: expected one series; got %d (%v)", group.Kind, len(group.Series), group.Gaps)
	}
	return group.Series[0]
}

func TestOverviewPinnedFixtures(t *testing.T) {
	for _, release := range []string{"0.144.0", "0.166.0"} {
		for _, scenario := range []string{"healthy", "failed"} {
			t.Run(release+"/"+scenario, func(t *testing.T) {
				first := overviewFixture(t, release, scenario+"-1", 0)
				second := overviewFixture(t, release, scenario+"-2", 1)
				r := Result{Samples: []Sample{first, second}}
				accepted, sent, size := 99.0, 99.0, 0.0
				cpuDelta, rss := 0.14, 201170944.0
				if release == "0.166.0" {
					cpuDelta, rss = 0.14, 242556928
				}
				if scenario == "failed" {
					accepted, sent, size = 7, 0, 4 // stalled exporter is an observed zero
					cpuDelta, rss = 0.05, 202219520
					if release == "0.166.0" {
						cpuDelta, rss = 0.06, 243593216
					}
				}
				for _, tc := range []struct {
					kind         OverviewKind
					role, signal string
					value        float64
				}{
					{ReceiverAccepted, "receiver", "logs", accepted / 5.5},
					{ExporterSent, "exporter", "logs", sent / 5.5},
					{ExporterQueue, "exporter", "logs", 0},
					{ProcessCPU, "instance", "", cpuDelta / 5.5},
					{ProcessRSS, "instance", "", rss},
				} {
					g := overviewGroupOf(t, r, tc.kind)
					s := oneOverviewSeries(t, g)
					if g.Role != tc.role || g.Signal != tc.signal || len(g.Gaps) != 0 || len(s.Gaps) != 0 {
						t.Fatalf("unexpected coverage for %s: %v / %v", tc.kind, g.Gaps, s.Gaps)
					}
					switch tc.kind {
					case ProcessRSS:
						if len(s.Windows) != 0 || s.Latest == nil || s.Latest.Value != rss || s.Latest.At != second.CapturedAt.UTC() {
							t.Fatalf("expected instantaneous %g bytes: %+v", rss, s.Latest)
						}
					case ExporterQueue:
						if s.Latest == nil || s.Latest.Value != size || s.Latest.Capacity != 4 {
							t.Fatalf("expected matched %g/4: %+v", size, s.Latest)
						}
						fallthrough
					default:
						if len(s.Windows) != 1 || math.Abs(s.Windows[0].Value-tc.value) > 1e-12 ||
							s.Windows[0].From.At != first.CapturedAt.UTC() || s.Windows[0].Through.At != second.CapturedAt.UTC() {
							t.Fatalf("%s: wanted %g over 5.5s; got %+v", tc.kind, tc.value, s.Windows)
						}
					}
				}
			})
		}
	}
}

func TestOverviewCounterBreaks(t *testing.T) {
	for _, tc := range []struct {
		name   string
		gap    string
		change func(*Sample)
	}{
		{"missing family", "missing_metric_family", func(s *Sample) { delete(s.Families, acceptedFamily) }},
		{"reset", "counter_reset", func(s *Sample) { s.Families[acceptedFamily].Metric[0].Counter.Value = proto.Float64(1) }},
		{"changed transport", "unsupported_or_unattributed_series", func(s *Sample) { changeOverviewLabel(s.Families[acceptedFamily].Metric[0], "transport", "grpc") }},
		{"wrong help", "incompatible_metric_type_or_semantics", func(s *Sample) { s.Families[acceptedFamily].Help = proto.String("unchecked help") }},
		{"wrong type", "incompatible_metric_type_or_semantics", func(s *Sample) { s.Families[acceptedFamily].Type = dto.MetricType_GAUGE.Enum() }},
		{"unexpected unit", "incompatible_metric_type_or_semantics", func(s *Sample) { s.Families[acceptedFamily].Unit = proto.String("bytes") }},
		{"conflicting signal", "unsupported_or_unattributed_series", func(s *Sample) { changeOverviewLabel(s.Families[acceptedFamily].Metric[0], "otel_signal", "traces") }},
		{"both aliases", "ambiguous_metric_aliases", func(s *Sample) { s.Families[acceptedFamily+"_total"] = s.Families[acceptedFamily] }},
		{"mismatched alias", "incompatible_metric_alias", func(s *Sample) {
			s.Families[acceptedFamily+"_total"] = s.Families[acceptedFamily]
			delete(s.Families, acceptedFamily)
		}},
		{"source timestamp", "invalid_metric_sample", func(s *Sample) { s.Families[acceptedFamily].Metric[0].TimestampMs = proto.Int64(0) }},
		{"fractional", "invalid_metric_sample", func(s *Sample) { s.Families[acceptedFamily].Metric[0].Counter.Value = proto.Float64(100.5) }},
		{"infinite", "invalid_metric_sample", func(s *Sample) { s.Families[acceptedFamily].Metric[0].Counter.Value = proto.Float64(math.Inf(1)) }},
		{"duplicate", "ambiguous_metric_series", func(s *Sample) { f := s.Families[acceptedFamily]; f.Metric = append(f.Metric, f.Metric[0]) }},
		{"missing source", "missing_source_metadata", func(s *Sample) { delete(s.Families, "target_info") }},
		{"ambiguous source", "ambiguous_source_metadata", func(s *Sample) { f := s.Families["target_info"]; f.Metric = append(f.Metric, f.Metric[0]) }},
		{"unsupported release", "unsupported_source_profile", func(s *Sample) { changeOverviewLabel(s.Families["target_info"].Metric[0], "service_version", "dev") }},
		{"unsupported distribution", "unsupported_source_profile", func(s *Sample) {
			changeOverviewLabel(s.Families["target_info"].Metric[0], "service_name", "otelcol-other")
		}},
		{"changed instance", "source_identity_changed", func(s *Sample) {
			changeOverviewLabel(s.Families["target_info"].Metric[0], "service_instance_id", "other")
		}},
		{"uptime restart", "process_restart_observed", func(s *Sample) { s.Families["otelcol_process_uptime"].Metric[0].Counter.Value = proto.Float64(0.1) }},
		{"invalid chronology", "non_monotonic_capture_time", func(s *Sample) {
			s.CapturedAt = s.CapturedAt.Add(-10 * time.Second)
			s.Slot = s.Slot.Add(-10 * time.Second)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := fixturePair(t)
			tc.change(&r.Samples[1])
			g := overviewGroupOf(t, r, ReceiverAccepted)
			gaps := slices.Clone(g.Gaps)
			for _, s := range g.Series {
				if len(s.Windows) != 0 {
					t.Fatalf("fabricated window: %+v", s.Windows)
				}
				gaps = append(gaps, s.Gaps...)
			}
			if !slices.Contains(gaps, tc.gap) {
				t.Fatalf("want gap %q, got %v", tc.gap, gaps)
			}
			// Later adjacent samples can recover without interpolating the break.
			r.Samples = append(r.Samples, overviewFixture(t, "0.166.0", "healthy-1", 3), overviewFixture(t, "0.166.0", "healthy-2", 4))
			g = overviewGroupOf(t, r, ReceiverAccepted)
			for _, s := range g.Series {
				if len(s.Windows) == 1 && s.Windows[0].From.At.Equal(r.Samples[2].CapturedAt) && s.Windows[0].Value == 18 {
					return
				}
			}
			t.Fatal("did not recover on valid adjacent samples")
		})
	}
}

func changeOverviewLabel(m *dto.Metric, key, value string) {
	for _, label := range m.GetLabel() {
		if label.GetName() == key {
			label.Value = proto.String(value)
			return
		}
	}
	m.Label = append(m.Label, &dto.LabelPair{Name: proto.String(key), Value: proto.String(value)})
}

func TestOverviewDoesNotJoinReleaseProfiles(t *testing.T) {
	r := Result{Samples: []Sample{
		overviewFixture(t, "0.144.0", "healthy-1", 0),
		overviewFixture(t, "0.166.0", "healthy-2", 1),
	}}
	for _, kind := range []OverviewKind{ReceiverAccepted, ExporterSent, ExporterQueue, ProcessCPU} {
		g := overviewGroupOf(t, r, kind)
		if len(g.Series) != 2 || len(g.Series[0].Windows) != 0 || len(g.Series[1].Windows) != 0 ||
			!slices.Contains(g.Gaps, "source_identity_changed") {
			t.Fatalf("%s: release change with unchanged instance label did not break continuity", kind)
		}
	}
}

func TestOverviewDoesNotMergeSeries(t *testing.T) {
	r := fixturePair(t)
	for i, sample := range r.Samples {
		f := sample.Families[sentFamily]
		clone := proto.CloneOf(f.Metric[0])
		changeOverviewLabel(clone, "server_address", "private-destination")
		clone.Counter.Value = proto.Float64(float64(10 + 11*i))
		f.Metric = append(f.Metric, clone)
	}
	g := overviewGroupOf(t, r, ExporterSent)
	if len(g.Series) != 2 || g.Series[0].Identity == g.Series[1].Identity || g.Series[0].Identity.Component() != g.Series[1].Identity.Component() ||
		len(g.Series[0].Windows) != 1 || len(g.Series[1].Windows) != 1 || g.Series[0].Windows[0].Value != 18 || g.Series[1].Windows[0].Value != 2 {
		t.Fatal("destination series were not independently retained")
	}
	changeOverviewLabel(r.Samples[1].Families[sentFamily].Metric[0], "url_path", "different")
	g = overviewGroupOf(t, r, ExporterSent)
	valid := 0
	for _, s := range g.Series {
		valid += len(s.Windows)
	}
	if len(g.Series) != 3 || valid != 1 {
		t.Fatal("series labels changed without breaking the affected interval")
	}
}

func TestOverviewQueuePairsAndCapacity(t *testing.T) {
	for _, tc := range []struct {
		name, gap string
		change    func(*Sample)
		wantPoint bool
	}{
		{"stable", "", func(s *Sample) {}, true},
		{"capacity changed", "queue_capacity_changed", func(s *Sample) { s.Families[QueueCapacityFamily].Metric[0].Gauge.Value = proto.Float64(10) }, true},
		{"different full labels", "missing_queue_counterpart", func(s *Sample) { changeOverviewLabel(s.Families[QueueCapacityFamily].Metric[0], "extra", "different") }, false},
		{"capacity missing", "missing_queue_counterpart", func(s *Sample) { delete(s.Families, QueueCapacityFamily) }, false},
		{"nonpositive capacity", "invalid_queue_values", func(s *Sample) { s.Families[QueueCapacityFamily].Metric[0].Gauge.Value = proto.Float64(0) }, false},
		{"duplicate pair", "ambiguous_metric_series", func(s *Sample) { f := s.Families[QueueCapacityFamily]; f.Metric = append(f.Metric, f.Metric[0]) }, false},
		{"other signal", "unsupported_or_unattributed_series", func(s *Sample) {
			for _, family := range []string{QueueSizeFamily, QueueCapacityFamily} {
				changeOverviewLabel(s.Families[family].Metric[0], "data_type", "traces")
			}
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := fixturePair(t)
			r.Samples[1].Families[QueueSizeFamily].Metric[0].Gauge.Value = proto.Float64(2)
			tc.change(&r.Samples[1])
			g := overviewGroupOf(t, r, ExporterQueue)
			gaps := slices.Clone(g.Gaps)
			var trend *OverviewWindow
			point := false
			for _, s := range g.Series {
				gaps = append(gaps, s.Gaps...)
				for _, w := range s.Windows {
					trend = &w
				}
				point = point || (s.Latest != nil && s.Latest.At.Equal(r.Samples[1].CapturedAt))
			}
			if tc.gap == "" {
				if trend == nil || trend.Value != 50 || len(gaps) != 0 {
					t.Fatalf("want +50 percentage points, got %+v / %v", trend, gaps)
				}
			} else if trend != nil || !slices.Contains(gaps, tc.gap) {
				t.Fatalf("want no trend and %s, got %+v / %v", tc.gap, trend, gaps)
			}
			if point != tc.wantPoint {
				t.Fatalf("latest slot point: got %t, want %t", point, tc.wantPoint)
			}
		})
	}
}

func TestOverviewPartialScrapesAndResourceIdentity(t *testing.T) {
	r := fixturePair(t)
	third := overviewFixture(t, "0.166.0", "failed-1", 3)
	r.Samples = append(r.Samples, third)
	r.Diagnostics = []Diagnostic{{Slot: third.Slot.Add(-overviewCadence), Status: StatusSkipped}, {Slot: third.Slot.Add(overviewCadence), Status: StatusTimeout}}
	for _, kind := range []OverviewKind{ReceiverAccepted, ExporterQueue, ProcessCPU, ProcessRSS} {
		g := overviewGroupOf(t, r, kind)
		s := oneOverviewSeries(t, g)
		if len(s.Windows) > 1 || !slices.Contains(g.Gaps, "incomplete_collection") || !slices.Contains(s.Gaps, "newer_evidence_unavailable") {
			t.Fatalf("lost partial evidence for %s: %v / %v", kind, g.Gaps, s.Gaps)
		}
		if kind != ProcessRSS && (len(s.Windows) != 1 || !s.Windows[0].Through.At.Equal(r.Samples[1].CapturedAt) || !slices.Contains(g.Gaps, "discontinuous_scrape_slots")) {
			t.Fatalf("crossed scrape gap for %s: %+v", kind, s.Windows)
		}
	}
	for i, family := range []string{cpuFamily, rssFamily} {
		f := r.Samples[i].Families[family]
		m := proto.CloneOf(f.Metric[0])
		changeOverviewLabel(m, "replica", strconv.Itoa(i))
		f.Metric = append(f.Metric, m)
	}
	for _, kind := range []OverviewKind{ProcessCPU, ProcessRSS} {
		g := overviewGroupOf(t, r, kind)
		s := oneOverviewSeries(t, g)
		if len(s.Windows) != 0 || !slices.Contains(g.Gaps, "ambiguous_instance_series") {
			t.Fatalf("%s: ambiguous process samples used: %+v / %v", kind, s.Windows, g.Gaps)
		}
	}
}

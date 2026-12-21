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
	for _, group := range ObserveOverviewWithQueues(result, overviewCadence, NormalizeQueues(result.Samples, "")) {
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
						if len(s.Windows) != 1 || s.Latest == nil || s.Latest.Value != rss || s.Latest.At != second.CapturedAt.UTC() {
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
		{"changed transport", "incomplete_series_observations", func(s *Sample) { changeOverviewLabel(s.Families[acceptedFamily].Metric[0], "transport", "grpc") }},
		{"missing transport", "unsupported_or_unattributed_series", func(s *Sample) {
			m := s.Families[acceptedFamily].Metric[0]
			m.Label = slices.DeleteFunc(m.Label, func(l *dto.LabelPair) bool { return l.GetName() == "transport" })
		}},
		{"missing receiver", "unsupported_or_unattributed_series", func(s *Sample) { changeOverviewLabel(s.Families[acceptedFamily].Metric[0], "receiver", "") }},
		{"invalid receiver ID", "unsupported_or_unattributed_series", func(s *Sample) {
			changeOverviewLabel(s.Families[acceptedFamily].Metric[0], "receiver", "otlp/response\nbody")
		}},
		{"wrong help", "incompatible_metric_type_or_semantics", func(s *Sample) {
			s.Families[acceptedFamily].Help = proto.String("Number of log records that could not be pushed into the pipeline. [Beta]")
		}},
		{"missing help", "incompatible_metric_type_or_semantics", func(s *Sample) { s.Families[acceptedFamily].Help = nil }},
		{"wrong type", "incompatible_metric_type_or_semantics", func(s *Sample) { s.Families[acceptedFamily].Type = dto.MetricType_GAUGE.Enum() }},
		{"no declared type", "incompatible_metric_type_or_semantics", func(s *Sample) { s.Families[acceptedFamily].Type = nil }},
		{"unexpected unit", "incompatible_metric_type_or_semantics", func(s *Sample) { s.Families[acceptedFamily].Unit = proto.String("bytes") }},
		{"conflicting signal", "unsupported_or_unattributed_series", func(s *Sample) { changeOverviewLabel(s.Families[acceptedFamily].Metric[0], "otel_signal", "traces") }},
		{"both aliases", "ambiguous_metric_aliases", func(s *Sample) { s.Families[acceptedFamily+"_total"] = s.Families[acceptedFamily] }},
		{"changed family spelling", "incomplete_series_observations", func(s *Sample) { renameOverviewFamily(s, acceptedFamily, acceptedFamily+"_total") }},
		{"source timestamp", "invalid_metric_sample", func(s *Sample) { s.Families[acceptedFamily].Metric[0].TimestampMs = proto.Int64(0) }},
		{"fractional", "invalid_metric_sample", func(s *Sample) { s.Families[acceptedFamily].Metric[0].Counter.Value = proto.Float64(100.5) }},
		{"infinite", "invalid_metric_sample", func(s *Sample) { s.Families[acceptedFamily].Metric[0].Counter.Value = proto.Float64(math.Inf(1)) }},
		{"duplicate", "ambiguous_metric_series", func(s *Sample) { f := s.Families[acceptedFamily]; f.Metric = append(f.Metric, f.Metric[0]) }},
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

func TestOverviewAcceptsEditorialHelpChanges(t *testing.T) {
	r := fixturePair(t)
	for _, s := range r.Samples {
		s.Families["target_info"].Help = proto.String("Target  metadata.")
	}
	second := r.Samples[1].Families
	second[acceptedFamily].Help = proto.String(" Number of log records successfully  pushed into the pipeline [Stable]. ")
	second[sentFamily].Help = proto.String("Number of log records successfully sent to destination.")
	second[QueueSizeFamily].Help = proto.String("Current size of the retry queue (in batches) [Development]")
	second[QueueCapacityFamily].Help = proto.String("Fixed capacity of the retry queue (in batches).")
	second[cpuFamily].Help = proto.String("TOTAL CPU user and system time in seconds.")
	second[rssFamily].Help = proto.String("Total physical memory (resident set size) [Beta]")
	for _, g := range ObserveOverviewWithQueues(r, overviewCadence, NormalizeQueues(r.Samples, "")) {
		if g.Signal == "metrics" || g.Signal == "traces" {
			continue // this test uses the logs-only captures
		}
		s := oneOverviewSeries(t, g)
		if len(g.Gaps) != 0 || len(s.Gaps) != 0 || s.Latest == nil || (g.Kind != ProcessUptime && g.Kind != ProcessHeap && g.Kind != ExporterInFlight && len(s.Windows) != 1) {
			t.Errorf("%s: editorial HELP change suppressed an observation: %+v / %+v", g.Kind, g.Gaps, s)
		}
	}
}

func TestOverviewRejectsSemanticHelpChanges(t *testing.T) {
	for _, tc := range []struct{ family, help string }{
		{sentFamily, "Number of log records unsuccessfully sent to destination. [Stable]"},
		{cpuFamily, "Total CPU user and system time in milliseconds. [Stable]"},
		{rssFamily, "Total virtual memory (virtual memory size). [Beta]"},
		{QueueSizeFamily, "Maximum size of the retry queue (in batches)."},
	} {
		t.Run(tc.family, func(t *testing.T) {
			for _, p := range overviewProfiles {
				if !slices.Contains(p.names, tc.family) {
					continue
				}
				r := fixturePair(t)
				r.Samples[1].Families[tc.family].Help = proto.String(tc.help)
				g := overviewGroupOf(t, r, p.kind)
				s := oneOverviewSeries(t, g)
				if !slices.Contains(g.Gaps, "incompatible_metric_type_or_semantics") || len(s.Windows) != 0 || s.Latest == nil || !s.Latest.At.Equal(r.Samples[0].CapturedAt) {
					t.Fatalf("semantic HELP change went undetected: %+v / %+v", g.Gaps, s)
				}
				return
			}
			t.Fatal("no mapping for test family")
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

func renameOverviewFamily(s *Sample, from, to string) {
	f := s.Families[from]
	delete(s.Families, from)
	f.Name = proto.String(to)
	s.Families[to] = f
}

func TestOverviewAliasesIndependentOfSource(t *testing.T) {
	for _, tc := range []struct{ release, counterSuffix, rssSuffix string }{
		{"0.166.0", "_total", "_bytes"},
		{"0.144.0", "", ""},
	} {
		for _, metadata := range []struct {
			name       string
			unverified bool
			change     func(int, *Sample)
		}{
			{"pinned", false, func(int, *Sample) {}},
			{"missing", true, func(_ int, s *Sample) { delete(s.Families, "target_info") }},
			{"intermittent", true, func(i int, s *Sample) {
				if i == 1 {
					delete(s.Families, "target_info")
				}
			}},
			{"unsupported", false, func(_ int, s *Sample) {
				m := s.Families["target_info"].Metric[0]
				changeOverviewLabel(m, "service_name", "signoz-otel-collector")
				changeOverviewLabel(m, "service_version", "dev")
			}},
			{"misleading or changing version", false, func(i int, s *Sample) {
				m := s.Families["target_info"].Metric[0]
				changeOverviewLabel(m, "service_name", []string{"otelcol-contrib", "unknown"}[i])
				changeOverviewLabel(m, "service_version", []string{"0.166.0", "9.9.9"}[i])
			}},
			{"ambiguous", true, func(_ int, s *Sample) {
				f := s.Families["target_info"]
				m := proto.CloneOf(f.Metric[0])
				changeOverviewLabel(m, "service_instance_id", "unassociated")
				f.Metric = append(f.Metric, m)
			}},
			{"untrusted", true, func(i int, s *Sample) {
				f := s.Families["target_info"]
				f.Help = proto.String("Unknown metadata semantics")
				changeOverviewLabel(f.Metric[0], "service_instance_id", strconv.Itoa(i))
			}},
		} {
			t.Run(tc.release+"/"+metadata.name, func(t *testing.T) {
				r := Result{Samples: []Sample{
					overviewFixture(t, tc.release, "healthy-1", 0), overviewFixture(t, tc.release, "healthy-2", 1),
				}}
				oldCounter, oldRSS := "", ""
				if tc.release == "0.144.0" {
					oldCounter, oldRSS = "_total", "_bytes"
				}
				for i := range r.Samples {
					s := &r.Samples[i]
					metadata.change(i, s)
					for _, family := range []string{acceptedFamily, sentFamily, cpuFamily} {
						renameOverviewFamily(s, family+oldCounter, family+tc.counterSuffix)
					}
					renameOverviewFamily(s, rssFamily+oldRSS, rssFamily+tc.rssSuffix)
				}
				for _, want := range []struct {
					kind   OverviewKind
					family string
					value  float64
				}{
					{ReceiverAccepted, acceptedFamily + tc.counterSuffix, 18},
					{ExporterSent, sentFamily + tc.counterSuffix, 18},
					{ProcessCPU, cpuFamily + tc.counterSuffix, 0.14 / 5.5},
					{ProcessRSS, rssFamily + tc.rssSuffix, map[string]float64{"0.144.0": 201170944, "0.166.0": 242556928}[tc.release]},
					{ExporterQueue, QueueSizeFamily, 0},
				} {
					g := overviewGroupOf(t, r, want.kind)
					s := oneOverviewSeries(t, g)
					var gaps []string
					if metadata.unverified {
						gaps = []string{"source_continuity_unverified"}
					}
					if s.Metric != want.family || !slices.Equal(g.Gaps, gaps) || len(s.Gaps) > 0 {
						t.Fatalf("%s: metric=%q, group gaps=%v, series gaps=%v", want.kind, s.Metric, g.Gaps, s.Gaps)
					}
					if want.kind == ProcessRSS {
						if s.Latest == nil || s.Latest.Value != want.value {
							t.Fatalf("RSS: got %+v, want %g", s.Latest, want.value)
						}
					} else if len(s.Windows) != 1 || math.Abs(s.Windows[0].Value-want.value) > 1e-12 {
						t.Fatalf("%s: got %+v, want %g", want.kind, s.Windows, want.value)
					}
				}
			})
		}
	}
}

func TestOverviewIdentityChangeWithIntermittentMetadata(t *testing.T) {
	r := fixturePair(t)
	third := overviewFixture(t, "0.166.0", "healthy-2", 2)
	r.Samples = append(r.Samples, third)
	delete(r.Samples[1].Families, "target_info")
	changeOverviewLabel(third.Families["target_info"].Metric[0], "service_instance_id", "replacement")
	for _, kind := range []OverviewKind{ReceiverAccepted, ExporterSent, ExporterQueue, ProcessCPU} {
		g := overviewGroupOf(t, r, kind)
		if len(g.Series) != 2 || len(g.Series[0].Windows) != 0 || len(g.Series[1].Windows) != 0 ||
			!slices.Contains(g.Gaps, "source_identity_changed") || !slices.Contains(g.Gaps, "source_continuity_unverified") {
			t.Fatalf("%s: either side of identity change has an invalid window: %+v", kind, g)
		}
	}
}

func TestOverviewHelperLabelsAreTransportIndependent(t *testing.T) {
	for _, transport := range []string{"grpc", "tcp", ""} {
		t.Run(transport, func(t *testing.T) {
			r := fixturePair(t)
			for _, s := range r.Samples {
				changeOverviewLabel(s.Families[acceptedFamily].Metric[0], "receiver", "syslog/logs")
				changeOverviewLabel(s.Families[acceptedFamily].Metric[0], "transport", transport)
				for _, family := range []string{sentFamily, QueueSizeFamily, QueueCapacityFamily} {
					changeOverviewLabel(s.Families[family].Metric[0], "exporter", "otlp/logs")
				}
			}
			for _, want := range []struct {
				kind OverviewKind
				id   string
				rate float64
			}{{ReceiverAccepted, "syslog/logs", 18}, {ExporterSent, "otlp/logs", 18}, {ExporterQueue, "otlp/logs", 0}} {
				g := overviewGroupOf(t, r, want.kind)
				s := oneOverviewSeries(t, g)
				if len(g.Gaps) > 0 || s.Identity.Component().ID() != want.id || len(s.Windows) != 1 || s.Windows[0].Value != want.rate {
					t.Fatalf("%s: wrong identity, gap, or rate", want.kind)
				}
			}
		})
	}
}

func TestOverviewUptimeSuffixCombinations(t *testing.T) {
	for _, suffix := range []string{"", "_total", "_seconds", "_seconds_total"} {
		t.Run("uptime"+suffix, func(t *testing.T) {
			r := fixturePair(t)
			for i := range r.Samples {
				s := &r.Samples[i]
				delete(s.Families, "target_info")
				const uptime = "otelcol_process_uptime"
				s.Families[uptime].Metric[0].Counter.Value = proto.Float64(float64(10 - i))
				renameOverviewFamily(s, uptime, uptime+suffix)
			}
			g := overviewGroupOf(t, r, ReceiverAccepted)
			if len(g.Series) != 2 || len(g.Series[0].Windows) != 0 || len(g.Series[1].Windows) != 0 || !slices.Contains(g.Gaps, "process_restart_observed") {
				t.Fatalf("decreasing uptime did not break continuity: %+v", g)
			}
		})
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
		{"unsupported signal", "unsupported_or_unattributed_series", func(s *Sample) {
			for _, family := range []string{QueueSizeFamily, QueueCapacityFamily} {
				changeOverviewLabel(s.Families[family].Metric[0], "data_type", "profiles")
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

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
	batchCadence     = 2 * time.Second
	batchTimeoutName = "otelcol_processor_batch_timeout_trigger_send"
	batchSizeName    = "otelcol_processor_batch_batch_size_trigger_send"
	batchGaugeName   = "otelcol_processor_batch_metadata_cardinality"
)

func batchFixture(t *testing.T, release string) Result {
	t.Helper()
	var r Result
	for i := range 4 {
		path := filepath.Join("..", "..", "testdata", "runtime", "batch-observations", "contrib-"+release, strconv.Itoa(i+1)+".prom")
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		families, status := parse(body)
		if status != "" {
			t.Fatal(status)
		}
		// Model regular scrape slots with realistic completion-time jitter.
		slot := time.Date(2026, 1, 1, 0, 0, 2*i, 0, time.UTC)
		r.Samples = append(r.Samples, Sample{Slot: slot, CapturedAt: slot.Add(time.Duration(i+1) * time.Millisecond), Families: families})
	}
	return r
}

func batchGroups(r Result) []OverviewGroup {
	return ObserveBatch(r, batchCadence, NormalizeQueues(r.Samples, "99.0.0"))
}

func TestBatchObservationsPinned(t *testing.T) {
	for _, release := range []string{"0.144.0", "0.166.0"} {
		t.Run(release, func(t *testing.T) {
			r := batchFixture(t, release)
			for _, s := range r.Samples {
				changeOverviewLabel(s.Families["target_info"].Metric[0], "service_name", "custom")
				changeOverviewLabel(s.Families["target_info"].Metric[0], "service_version", "dev")
			}
			idle := batchGroups(Result{Samples: r.Samples[:1]})
			if len(idle) != 3 || !slices.Contains(idle[0].Gaps, "missing_metric_family") || len(idle[0].Series)+len(idle[1].Series) != 0 ||
				len(idle[2].Series) != 2 || idle[2].Series[0].Latest.Value != 0 || idle[2].Series[1].Latest.Value != 1 {
				t.Fatalf("absent trigger families and observed cardinality: %+v", idle)
			}
			groups := batchGroups(r)
			timeout := oneOverviewSeries(t, groups[0])
			if timeout.Identity.Component().ID() != "batch/fixture" || len(timeout.Windows) != 1 || timeout.Windows[0].Value != 1 ||
				timeout.Windows[0].From.At != r.Samples[2].CapturedAt || timeout.Windows[0].Through.At != r.Samples[3].CapturedAt {
				t.Fatalf("first counter appearance must not yield a delta: %+v", timeout)
			}
			if len(groups[1].Series) != 2 {
				t.Fatal("size-trigger series must stay separate")
			}
			for i, want := range [][]float64{{0, 1}, {0, 0}} {
				windows := groups[1].Series[i].Windows
				if len(windows) != 2 || windows[0].Value != want[0] || windows[1].Value != want[1] ||
					windows[0].From.At != r.Samples[1].CapturedAt || windows[0].Through.At != r.Samples[2].CapturedAt {
					t.Fatalf("size series %d, expected adjacent event counts %v: %+v", i, want, windows)
				}
			}
			for i, want := range []float64{2, 1} {
				s := groups[2].Series[i]
				if len(s.Windows) != 0 || s.Latest.At != r.Samples[3].CapturedAt || s.Latest.Value != want {
					t.Fatalf("cardinality is an independent point: %+v", s)
				}
			}
		})
	}
}

func TestBatchObservationsRejectInvalidTriggerInputsIndependently(t *testing.T) {
	for _, tc := range []struct {
		name, gap string
		mutate    func(*Sample, *dto.MetricFamily, *dto.Metric)
	}{
		{"missing", "missing_metric_family", func(s *Sample, _ *dto.MetricFamily, _ *dto.Metric) { delete(s.Families, batchTimeoutName) }},
		{"wrong type", "incompatible_metric_type_or_semantics", func(_ *Sample, f *dto.MetricFamily, _ *dto.Metric) { f.Type = dto.MetricType_GAUGE.Enum() }},
		{"wrong HELP", "incompatible_metric_type_or_semantics", func(_ *Sample, f *dto.MetricFamily, _ *dto.Metric) {
			f.Help = proto.String("Time spent waiting for a batch")
		}},
		{"wrong unit", "incompatible_metric_type_or_semantics", func(_ *Sample, f *dto.MetricFamily, _ *dto.Metric) { f.Unit = proto.String("seconds") }},
		{"duplicate alias", "ambiguous_metric_aliases", func(s *Sample, f *dto.MetricFamily, _ *dto.Metric) {
			a := proto.CloneOf(f)
			a.Name = proto.String(batchTimeoutName + "_total")
			s.Families[a.GetName()] = a
		}},
		{"changed alias", "insufficient_interval", func(s *Sample, f *dto.MetricFamily, _ *dto.Metric) {
			delete(s.Families, batchTimeoutName)
			f.Name = proto.String(batchTimeoutName + "_total")
			s.Families[f.GetName()] = f
		}},
		{"invalid alias", "missing_metric_family", func(s *Sample, f *dto.MetricFamily, _ *dto.Metric) {
			delete(s.Families, batchTimeoutName)
			f.Name = proto.String(batchTimeoutName + "_seconds_total")
			s.Families[f.GetName()] = f
		}},
		{"duplicate row", "ambiguous_metric_series", func(_ *Sample, f *dto.MetricFamily, m *dto.Metric) { f.Metric = append(f.Metric, proto.CloneOf(m)) }},
		{"wrong role", "unsupported_or_unattributed_series", func(_ *Sample, _ *dto.MetricFamily, m *dto.Metric) { addBatchLabel(m, "exporter", "debug") }},
		{"wrong component type", "unsupported_or_unattributed_series", func(_ *Sample, _ *dto.MetricFamily, m *dto.Metric) {
			changeOverviewLabel(m, "processor", "resource/fixture")
		}},
		{"conflicting scope", "unsupported_or_unattributed_series", func(_ *Sample, _ *dto.MetricFamily, m *dto.Metric) {
			addBatchLabel(m, "otel_scope_name", "go.opentelemetry.io/collector/exporter/exporterhelper")
		}},
		{"conflicting instance", "conflicting_source_identity", func(_ *Sample, _ *dto.MetricFamily, m *dto.Metric) {
			addBatchLabel(m, "service_instance_id", "different")
		}},
		{"changed labels", "insufficient_interval", func(_ *Sample, _ *dto.MetricFamily, m *dto.Metric) { addBatchLabel(m, "dimension", "private") }},
		{"reset", "counter_reset", func(_ *Sample, _ *dto.MetricFamily, m *dto.Metric) { m.Counter.Value = proto.Float64(0) }},
		{"fraction", "invalid_metric_sample", func(_ *Sample, _ *dto.MetricFamily, m *dto.Metric) { m.Counter.Value = proto.Float64(1.5) }},
		{"non-finite", "invalid_metric_sample", func(_ *Sample, _ *dto.MetricFamily, m *dto.Metric) { m.Counter.Value = proto.Float64(math.Inf(1)) }},
		{"imprecise", "invalid_metric_sample", func(_ *Sample, _ *dto.MetricFamily, m *dto.Metric) { m.Counter.Value = proto.Float64(1 << 53) }},
		{"explicit timestamp", "invalid_metric_sample", func(_ *Sample, _ *dto.MetricFamily, m *dto.Metric) { m.TimestampMs = proto.Int64(1) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := batchFixture(t, "0.166.0")
			r.Samples = r.Samples[2:]
			s := &r.Samples[1]
			family := s.Families[batchTimeoutName]
			tc.mutate(s, family, family.Metric[0])
			groups := batchGroups(r)
			gaps := slices.Clone(groups[0].Gaps)
			for _, s := range groups[0].Series {
				if len(s.Windows) != 0 {
					t.Fatalf("invalid timeout evidence produced a delta: %+v", s)
				}
				gaps = append(gaps, s.Gaps...)
			}
			if !slices.Contains(gaps, tc.gap) {
				t.Fatalf("expected %s, got %v", tc.gap, gaps)
			}
			if size, gauge := groups[1].Series[0], groups[2].Series[0]; len(size.Windows) != 1 || size.Windows[0].Value != 1 || gauge.Latest.Value != 2 {
				t.Fatal("bad timeout must not suppress valid size or gauge evidence")
			}
		})
	}
}

func addBatchLabel(m *dto.Metric, name, value string) {
	m.Label = append(m.Label, &dto.LabelPair{Name: proto.String(name), Value: proto.String(value)})
}

func TestBatchObservationsDoNotBridgeGapsOrChangedSources(t *testing.T) {
	for _, tc := range []struct {
		gap    string
		mutate func(*Sample)
	}{
		{"source_identity_changed", func(s *Sample) {
			changeOverviewLabel(s.Families["target_info"].Metric[0], "service_instance_id", "new")
		}},
		{"ambiguous_source_identity", func(s *Sample) {
			f := s.Families["target_info"]
			f.Metric = append(f.Metric, proto.CloneOf(f.Metric[0]))
		}},
		{"discontinuous_scrape_slots", func(s *Sample) {
			s.Slot = s.Slot.Add(batchCadence)
			s.CapturedAt = s.CapturedAt.Add(batchCadence)
		}},
	} {
		t.Run(tc.gap, func(t *testing.T) {
			r := batchFixture(t, "0.166.0")
			r.Samples = r.Samples[2:]
			tc.mutate(&r.Samples[1])
			for _, group := range batchGroups(r)[:2] {
				if !slices.Contains(group.Gaps, tc.gap) {
					t.Fatalf("expected %s: %+v", tc.gap, group)
				}
				for _, s := range group.Series {
					if len(s.Windows) != 0 {
						t.Fatalf("interval bridged a discontinuity: %+v", s)
					}
				}
			}
		})
	}
}

func TestBatchObservationsBreakOnMatchingResourceUptimeReset(t *testing.T) {
	r := batchFixture(t, "0.166.0")
	r.Samples = r.Samples[2:]
	const uptimeName = "otelcol_process_uptime"
	uptime := overviewFixture(t, "0.166.0", "healthy-1", 0).Families[uptimeName]
	for i, s := range r.Samples {
		f := proto.CloneOf(uptime)
		f.Metric[0].Label = nil
		addBatchLabel(f.Metric[0], "service_instance_id", "fixture-instance")
		f.Metric[0].Counter.Value = proto.Float64(float64(10 - 9*i))
		s.Families[uptimeName] = f
	}
	groups := batchGroups(r)
	for _, g := range groups[:2] {
		for _, s := range g.Series {
			if len(s.Windows) != 0 || !slices.Contains(s.Gaps, "process_restart_observed") {
				t.Fatalf("batch delta crossed a confirmed restart: %+v", s)
			}
		}
	}
	if p := groups[2].Series[0].Latest; p.At != r.Samples[1].CapturedAt || p.Value != 2 {
		t.Fatalf("restart does not prevent a new gauge reading: %+v", p)
	}
}

func TestBatchObservationsGaugeIsIndependentAndStaleAfterMissing(t *testing.T) {
	r := batchFixture(t, "0.166.0")
	delete(r.Samples[3].Families, batchGaugeName)
	groups := batchGroups(r)
	if s := oneOverviewSeries(t, groups[0]); len(s.Windows) != 1 || s.Windows[0].Through.At != r.Samples[3].CapturedAt {
		t.Fatalf("missing gauge suppressed a valid delta: %+v", s)
	}
	g := groups[2]
	if s := g.Series[0]; !slices.Contains(g.Gaps, "missing_metric_family") || !slices.Contains(s.Gaps, "newer_evidence_unavailable") ||
		s.Latest.At != r.Samples[2].CapturedAt || len(s.Windows) != 0 {
		t.Fatalf("older cardinality point must not be a delta or fresh evidence: %+v", g)
	}
	for _, s := range r.Samples {
		delete(s.Families, batchGaugeName)
	}
	if g := batchGroups(r)[2]; len(g.Series) != 0 || !slices.Contains(g.Gaps, "missing_metric_family") {
		t.Fatalf("absent gauge must not be fabricated: %+v", g)
	}
}

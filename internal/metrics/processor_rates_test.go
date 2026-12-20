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
	processorInputFamily  = "otelcol_processor_incoming_items"
	processorOutputFamily = "otelcol_processor_outgoing_items"
)

func processorFixture(t *testing.T, fixture string) Result {
	t.Helper()
	var result Result
	for i := range 2 {
		data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "runtime", "processor-items", fixture, strconv.Itoa(i+1)+".prom"))
		if err != nil {
			t.Fatal(err)
		}
		families, status := parse(data)
		if status != "" {
			t.Fatal(status)
		}
		slot := time.Date(2026, 1, 1, 0, 0, 5*i, 0, time.FixedZone("fixture", 3600))
		result.Samples = append(result.Samples, Sample{Slot: slot, CapturedAt: slot.Add(time.Duration(i+1) * 500 * time.Millisecond), Families: families})
	}
	return result
}

func processorGroups(r Result) []OverviewGroup {
	return ObserveProcessorRates(r, overviewCadence, NormalizeQueues(r.Samples, "99.0.0"))
}

func processorGroup(t *testing.T, r Result, kind OverviewKind, signal string) OverviewGroup {
	t.Helper()
	for _, g := range processorGroups(r) {
		if g.Kind == kind && g.Signal == signal {
			return g
		}
	}
	t.Fatalf("missing %s %s group", signal, kind)
	return OverviewGroup{}
}

func TestProcessorRatesPinned(t *testing.T) {
	for _, release := range []string{"0.144.0", "0.166.0"} {
		t.Run(release+"/helper", func(t *testing.T) {
			r := processorFixture(t, "contrib-"+release+"-helper")
			// Unknown release/distribution and a mismatched CLI claim don't gate the mapping.
			for _, s := range r.Samples {
				changeOverviewLabel(s.Families["target_info"].Metric[0], "service_version", "dev")
				changeOverviewLabel(s.Families["target_info"].Metric[0], "service_name", "custom")
			}
			groups := processorGroups(r)
			if len(groups) != 6 {
				t.Fatalf("want six groups, got %d", len(groups))
			}
			for _, g := range groups {
				s := oneOverviewSeries(t, g)
				want := map[string]float64{"logs": 2, "metrics": 3, "traces": 4}[g.Signal]
				name := "otelcol_" + string(g.Kind)
				if release == "0.144.0" {
					name += "_total"
				}
				if want == 0 || g.Role != "processor" || s.Identity.Component().ID() != "resource/fixture" || s.Metric != name ||
					len(g.Gaps)+len(s.Gaps) > 0 || len(s.Windows) != 1 {
					t.Fatalf("unexpected %s %s group: %+v", g.Signal, g.Kind, g)
				}
				w := s.Windows[0]
				if w.From.Value != want || w.Through.Value != 3*want || w.Value != 2*want/5.5 ||
					w.From.At != r.Samples[0].CapturedAt.UTC() || w.Through.At != r.Samples[1].CapturedAt.UTC() {
					t.Fatalf("unexpected %s %s window: %+v", g.Signal, g.Kind, w)
				}
			}
		})
		t.Run(release+"/batch", func(t *testing.T) {
			r := processorFixture(t, "contrib-"+release+"-batch")
			for i, s := range r.Samples {
				batch := s.Families["otelcol_processor_batch_batch_send_size"].GetMetric()
				if len(batch) != 1 || labelValue(batch[0], "processor") != "batch/fixture" ||
					batch[0].GetHistogram().GetSampleCount() != uint64(3*(i+1)) ||
					batch[0].GetHistogram().GetSampleSum() != 9*float64((i+1)*(i+2)/2) {
					t.Fatal("batch-only capture did not show synthetic processing activity")
				}
			}
			for _, g := range processorGroups(r) {
				if len(g.Series) != 0 || !slices.Contains(g.Gaps, "missing_metric_family") {
					t.Fatalf("batch signals can't stand in for helper counters: %+v", g)
				}
			}
		})
	}
}

func TestProcessorRatesRejectUnverifiedInputsIndependently(t *testing.T) {
	for _, tc := range []struct {
		name, gap string
		mutate    func(*Sample, *dto.MetricFamily, *dto.Metric)
	}{
		{"missing family", "missing_metric_family", func(s *Sample, _ *dto.MetricFamily, _ *dto.Metric) {
			delete(s.Families, processorInputFamily)
		}},
		{"missing signal series", "missing_signal_series", func(_ *Sample, f *dto.MetricFamily, m *dto.Metric) {
			f.Metric = slices.DeleteFunc(f.Metric, func(row *dto.Metric) bool { return row == m })
		}},
		{"missing signal", "unsupported_or_unattributed_series", func(_ *Sample, _ *dto.MetricFamily, m *dto.Metric) {
			m.Label = slices.DeleteFunc(m.Label, func(l *dto.LabelPair) bool { return l.GetName() == "otel_signal" })
		}},
		{"data type alone", "unsupported_or_unattributed_series", func(_ *Sample, _ *dto.MetricFamily, m *dto.Metric) {
			for _, l := range m.Label {
				if l.GetName() == "otel_signal" {
					l.Name = proto.String("data_type")
				}
			}
		}},
		{"unsupported signal", "unsupported_or_unattributed_series", func(_ *Sample, _ *dto.MetricFamily, m *dto.Metric) {
			changeOverviewLabel(m, "otel_signal", "profiles")
		}},
		{"conflicting signal", "unsupported_or_unattributed_series", func(_ *Sample, _ *dto.MetricFamily, m *dto.Metric) {
			m.Label = append(m.Label, &dto.LabelPair{Name: proto.String("data_type"), Value: proto.String("metrics")})
		}},
		{"duplicate signal key", "unsupported_or_unattributed_series", func(_ *Sample, _ *dto.MetricFamily, m *dto.Metric) {
			m.Label = append(m.Label, &dto.LabelPair{Name: proto.String("otel_signal"), Value: proto.String("metrics")})
		}},
		{"missing processor", "unsupported_or_unattributed_series", func(_ *Sample, _ *dto.MetricFamily, m *dto.Metric) {
			changeOverviewLabel(m, "processor", "")
		}},
		{"conflicting role", "unsupported_or_unattributed_series", func(_ *Sample, _ *dto.MetricFamily, m *dto.Metric) {
			m.Label = append(m.Label, &dto.LabelPair{Name: proto.String("exporter"), Value: proto.String("debug")})
		}},
		{"conflicting instance", "conflicting_source_identity", func(_ *Sample, _ *dto.MetricFamily, m *dto.Metric) {
			m.Label = append(m.Label, &dto.LabelPair{Name: proto.String("service_instance_id"), Value: proto.String("another-instance")})
		}},
		{"duplicate series", "ambiguous_metric_series", func(_ *Sample, f *dto.MetricFamily, m *dto.Metric) {
			f.Metric = append(f.Metric, proto.CloneOf(m))
		}},
		{"wrong type", "incompatible_metric_type_or_semantics", func(_ *Sample, f *dto.MetricFamily, _ *dto.Metric) {
			f.Type = dto.MetricType_GAUGE.Enum()
		}},
		{"undeclared type", "incompatible_metric_type_or_semantics", func(_ *Sample, f *dto.MetricFamily, _ *dto.Metric) {
			f.Type = nil
		}},
		{"missing help", "incompatible_metric_type_or_semantics", func(_ *Sample, f *dto.MetricFamily, _ *dto.Metric) {
			f.Help = nil
		}},
		{"wrong help", "incompatible_metric_type_or_semantics", func(_ *Sample, f *dto.MetricFamily, _ *dto.Metric) {
			f.Help = proto.String("Number of processor errors.")
		}},
		{"wrong unit", "incompatible_metric_type_or_semantics", func(_ *Sample, f *dto.MetricFamily, _ *dto.Metric) {
			f.Unit = proto.String("bytes")
		}},
		{"both aliases", "ambiguous_metric_aliases", func(s *Sample, f *dto.MetricFamily, _ *dto.Metric) {
			other := proto.CloneOf(f)
			other.Name = proto.String(processorInputFamily + "_total")
			s.Families[other.GetName()] = other
		}},
		{"alias switch", "insufficient_interval", func(s *Sample, f *dto.MetricFamily, _ *dto.Metric) {
			delete(s.Families, processorInputFamily)
			f.Name = proto.String(processorInputFamily + "_total")
			s.Families[f.GetName()] = f
		}},
		{"changed extra label", "insufficient_interval", func(_ *Sample, _ *dto.MetricFamily, m *dto.Metric) {
			m.Label = append(m.Label, &dto.LabelPair{Name: proto.String("route"), Value: proto.String("another-route")})
		}},
		{"fractional", "invalid_metric_sample", func(_ *Sample, _ *dto.MetricFamily, m *dto.Metric) { m.Counter.Value = proto.Float64(3.5) }},
		{"imprecise", "invalid_metric_sample", func(_ *Sample, _ *dto.MetricFamily, m *dto.Metric) { m.Counter.Value = proto.Float64(1 << 53) }},
		{"infinite", "invalid_metric_sample", func(_ *Sample, _ *dto.MetricFamily, m *dto.Metric) { m.Counter.Value = proto.Float64(math.Inf(1)) }},
		{"reset", "counter_reset", func(_ *Sample, _ *dto.MetricFamily, m *dto.Metric) { m.Counter.Value = proto.Float64(0) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := processorFixture(t, "contrib-0.166.0-helper")
			s := &r.Samples[1]
			f := s.Families[processorInputFamily]
			tc.mutate(s, f, f.Metric[0])
			incoming := processorGroup(t, r, ProcessorIncoming, "logs")
			gaps := slices.Clone(incoming.Gaps)
			for _, s := range incoming.Series {
				if len(s.Windows) != 0 {
					t.Fatal("unverified inputs yielded a rate")
				}
				gaps = append(gaps, s.Gaps...)
			}
			if !slices.Contains(gaps, tc.gap) {
				t.Fatalf("want %s in %v", tc.gap, gaps)
			}
			for _, signal := range processorSignals {
				out := processorGroup(t, r, ProcessorOutgoing, signal)
				if s := oneOverviewSeries(t, out); len(s.Windows) != 1 || len(out.Gaps)+len(s.Gaps) != 0 {
					t.Fatalf("bad input affected the independent output: %+v", out)
				}
			}
		})
	}
}

func TestProcessorRatesSeparateFullSeriesAndObservedZero(t *testing.T) {
	r := processorFixture(t, "contrib-0.166.0-helper")
	for i, s := range r.Samples {
		delete(s.Families, "target_info")
		f := s.Families[processorInputFamily]
		row := f.Metric[0]
		extra := proto.CloneOf(row)
		extra.Label = append(extra.Label, &dto.LabelPair{Name: proto.String("route"), Value: proto.String("private")})
		extra.Counter.Value = proto.Float64(float64(i * 11))
		f.Metric = append(f.Metric, extra)
		row.Counter.Value = proto.Float64(2)
		if i == 1 {
			slices.Reverse(extra.Label)
		}
	}
	g := processorGroup(t, r, ProcessorIncoming, "logs")
	if len(g.Series) != 2 || !slices.Contains(g.Gaps, "source_continuity_unverified") {
		t.Fatalf("want independent unverified-source series: %+v", g)
	}
	for i, want := range []float64{0, 2} {
		s := g.Series[i]
		if len(s.Windows) != 1 || s.Windows[0].Value != want {
			t.Fatalf("want independent rate %g, got %+v", want, s.Windows)
		}
	}
}

func TestProcessorRatesSeparateExplicitSourcesForSameComponentID(t *testing.T) {
	r := processorFixture(t, "contrib-0.166.0-helper")
	for i, s := range r.Samples {
		delete(s.Families, "target_info")
		f := s.Families[processorInputFamily]
		first := f.Metric[0]
		second := proto.CloneOf(first)
		for j, m := range []*dto.Metric{first, second} {
			m.Label = append(m.Label, &dto.LabelPair{Name: proto.String("service_instance_id"), Value: proto.String([]string{"source-a", "source-b"}[j])})
			m.Counter.Value = proto.Float64(float64(i * (j + 1) * 11))
		}
		f.Metric = append(f.Metric, second)
	}
	g := processorGroup(t, r, ProcessorIncoming, "logs")
	if len(g.Series) != 2 || g.Series[0].Identity.Component() == g.Series[1].Identity.Component() {
		t.Fatalf("same component ID from distinct explicit sources must not share an ordinal: %+v", g)
	}
	for i, s := range g.Series {
		if len(s.Windows) != 1 || s.Windows[0].Value != float64(2*(i+1)) {
			t.Fatalf("series %d: %+v", i, s.Windows)
		}
	}
}

func TestProcessorRatesDoNotBridgeSourceOrScrapeGaps(t *testing.T) {
	for _, tc := range []struct {
		gap    string
		mutate func(*Sample)
	}{
		{"source_identity_changed", func(s *Sample) {
			changeOverviewLabel(s.Families["target_info"].Metric[0], "service_instance_id", "another-instance")
		}},
		{"ambiguous_source_identity", func(s *Sample) {
			f := s.Families["target_info"]
			row := proto.CloneOf(f.Metric[0])
			changeOverviewLabel(row, "service_instance_id", "another-instance")
			f.Metric = append(f.Metric, row)
		}},
		{"discontinuous_scrape_slots", func(s *Sample) {
			s.Slot = s.Slot.Add(overviewCadence)
			s.CapturedAt = s.CapturedAt.Add(overviewCadence)
		}},
	} {
		t.Run(tc.gap, func(t *testing.T) {
			r := processorFixture(t, "contrib-0.166.0-helper")
			tc.mutate(&r.Samples[1])
			for _, g := range processorGroups(r) {
				if !slices.Contains(g.Gaps, tc.gap) {
					t.Fatalf("want %s in %+v", tc.gap, g)
				}
				for _, s := range g.Series {
					if len(s.Windows) != 0 {
						t.Fatalf("bridged %s: %+v", tc.gap, s.Windows)
					}
				}
			}
		})
	}
}

func TestProcessorRatesRespectRestartWithoutTargetIDChange(t *testing.T) {
	r := processorFixture(t, "contrib-0.166.0-helper")
	const uptime = "otelcol_process_uptime"
	process := overviewFixture(t, "0.166.0", "healthy-1", 0).Families[uptime]
	for i, s := range r.Samples {
		f := proto.CloneOf(process)
		f.Metric[0].Counter.Value = proto.Float64(float64(10 - i*9))
		s.Families[uptime] = f
	}
	for _, g := range processorGroups(r) {
		if !slices.Contains(g.Gaps, "process_restart_observed") || len(g.Series) != 2 ||
			len(g.Series[0].Windows)+len(g.Series[1].Windows) != 0 {
			t.Fatalf("restart did not break processor continuity: %+v", g)
		}
	}
}

func TestProcessorRatesKeepOlderEvidenceAndRecoverAfterReset(t *testing.T) {
	r := processorFixture(t, "contrib-0.166.0-helper")
	second := r.Samples[1]
	for i, count := range []float64{1, 11} {
		next := Sample{Slot: second.Slot.Add(time.Duration(i+1) * overviewCadence),
			CapturedAt: second.CapturedAt.Add(time.Duration(i+1) * overviewCadence), Families: make(map[string]*dto.MetricFamily)}
		for name, f := range second.Families {
			next.Families[name] = proto.CloneOf(f)
		}
		next.Families[processorInputFamily].Metric[0].Counter.Value = proto.Float64(count)
		r.Samples = append(r.Samples, next)
		if i == 0 {
			s := oneOverviewSeries(t, processorGroup(t, r, ProcessorIncoming, "logs"))
			if len(s.Windows) != 1 || s.Windows[0].Through.At != second.CapturedAt.UTC() ||
				!slices.Contains(s.Gaps, "newer_evidence_unavailable") {
				t.Fatalf("missing stale interval after reset: %+v", s)
			}
		}
	}
	s := oneOverviewSeries(t, processorGroup(t, r, ProcessorIncoming, "logs"))
	if len(s.Windows) != 2 || s.Windows[1].Value != 2 || slices.Contains(s.Gaps, "newer_evidence_unavailable") {
		t.Fatalf("expected a fresh interval after reset: %+v", s)
	}
	r.Diagnostics = []Diagnostic{{Slot: r.Samples[3].Slot.Add(overviewCadence), Status: StatusMalformed}}
	g := processorGroup(t, r, ProcessorIncoming, "logs")
	if !slices.Contains(g.Gaps, "incomplete_collection") || !slices.Contains(oneOverviewSeries(t, g).Gaps, "newer_evidence_unavailable") {
		t.Fatalf("latest missing scrape should mark the retained rate stale: %+v", g)
	}
}

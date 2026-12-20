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
	batchItemsFamily = "otelcol_processor_batch_batch_send_size"
	batchBytesFamily = batchItemsFamily + "_bytes"
)

func batchSizeFixture(t *testing.T, release string) Result {
	t.Helper()
	var r Result
	for i := range 4 {
		path := filepath.Join("..", "..", "testdata", "runtime", "batch-sizes", "contrib-"+release, strconv.Itoa(i+1)+".prom")
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		families, status := ParseInspect(body)
		if status != "" {
			t.Fatalf("ParseInspect: %s", status)
		}
		slot := time.Date(2026, 2, 1, 0, 0, 2*i, 0, time.UTC)
		r.Samples = append(r.Samples, Sample{Slot: slot, CapturedAt: slot.Add(time.Duration(i+1) * time.Millisecond), Families: families})
	}
	return r
}

func batchSizeGroups(r Result) []BatchSizeGroup {
	return ObserveBatchSizes(r, 2*time.Second, NormalizeQueues(r.Samples, "0.166.0"))
}

func batchSizeSeries(t *testing.T, g BatchSizeGroup, component string) BatchSizeSeries {
	t.Helper()
	for _, s := range g.Series {
		if s.Identity.Component().ID() == component {
			return s
		}
	}
	t.Fatalf("missing %s in %+v", component, g)
	return BatchSizeSeries{}
}

func TestBatchSizesPinnedIndependentDistributions(t *testing.T) {
	for _, release := range []string{"0.144.0", "0.166.0"} {
		t.Run(release, func(t *testing.T) {
			r := batchSizeFixture(t, release)
			groups := batchSizeGroups(r)
			if len(groups) != 2 || groups[0].Unit != "items" || groups[1].Unit != "bytes" {
				t.Fatalf("expected independent item/byte groups: %+v", groups)
			}
			for _, group := range groups {
				fixture := batchSizeSeries(t, group, "batch/fixture")
				immediate := batchSizeSeries(t, group, "batch/immediate")
				if fixture.Interval == nil || fixture.Interval.Batches != 2 || fixture.Interval.P50 == nil || fixture.Interval.P95 == nil {
					t.Fatalf("%s fixture distribution: %+v", group.Unit, fixture)
				}
				if immediate.Interval == nil || immediate.Interval.Batches != 0 || immediate.Interval.P50 != nil ||
					!slices.Contains(immediate.Gaps, "zero_batch_observations") {
					t.Fatalf("zero batches must remain observed, not missing: %+v", immediate)
				}
			}
			if groups[0].Series[0].Metric != batchItemsFamily || groups[1].Series[0].Metric != batchBytesFamily {
				t.Fatalf("wrong metric mapping: %+v", groups)
			}
		})
	}
}

func TestBatchSizeMissingBytesDoesNotSuppressItems(t *testing.T) {
	r := batchSizeFixture(t, "0.166.0")
	for _, sample := range r.Samples {
		delete(sample.Families, batchBytesFamily)
	}
	groups := batchSizeGroups(r)
	if len(groups) != 2 || len(groups[0].Series) != 2 || len(groups[1].Series) != 0 {
		t.Fatalf("item distribution must survive missing bytes: %+v", groups)
	}
	if !slices.Contains(groups[1].Gaps, "missing_metric_family") {
		t.Fatalf("missing bytes must be explicit: %+v", groups[1].Gaps)
	}
	if batchSizeSeries(t, groups[0], "batch/fixture").Interval.Batches != 2 {
		t.Fatal("missing bytes changed item counts")
	}
}

func TestBatchSizeInvalidEvidenceIndependent(t *testing.T) {
	for _, tc := range []struct {
		name, gap string
		mutate    func(*Sample, *dto.MetricFamily, *dto.Metric)
	}{
		{"wrong type", "incompatible_metric_type_or_semantics", func(_ *Sample, f *dto.MetricFamily, _ *dto.Metric) { f.Type = dto.MetricType_GAUGE.Enum() }},
		{"wrong HELP", "incompatible_metric_type_or_semantics", func(_ *Sample, f *dto.MetricFamily, _ *dto.Metric) { f.Help = proto.String("Wrong measurement") }},
		{"unit set", "incompatible_metric_type_or_semantics", func(_ *Sample, f *dto.MetricFamily, _ *dto.Metric) { f.Unit = proto.String("By") }},
		{"wrong role", "unsupported_or_unattributed_series", func(_ *Sample, _ *dto.MetricFamily, m *dto.Metric) { addBatchLabel(m, "exporter", "debug") }},
		{"signal label", "unsupported_or_unattributed_series", func(_ *Sample, _ *dto.MetricFamily, m *dto.Metric) { addBatchLabel(m, "otel_signal", "logs") }},
		{"conflict source", "conflicting_source_identity", func(_ *Sample, _ *dto.MetricFamily, m *dto.Metric) { addBatchLabel(m, "service_instance_id", "other") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := batchSizeFixture(t, "0.166.0")
			f := r.Samples[3].Families[batchBytesFamily]
			tc.mutate(&r.Samples[3], f, f.Metric[0])
			groups := batchSizeGroups(r)
			if len(groups[0].Series) != 2 || batchSizeSeries(t, groups[0], "batch/fixture").Interval == nil {
				t.Fatal("invalid bytes suppressed item distribution")
			}
			s := batchSizeSeries(t, groups[1], "batch/fixture")
			gaps := append([]string{}, groups[1].Gaps...)
			if s.Interval != nil && s.Interval.Through == r.Samples[3].CapturedAt {
				t.Fatalf("invalid bytes produced the latest interval: %+v", s)
			}
			if !slices.Contains(append(gaps, s.Gaps...), tc.gap) {
				t.Fatalf("expected %s, got group=%v series=%v", tc.gap, groups[1].Gaps, s.Gaps)
			}
		})
	}
}

func TestBatchSizeResetAndChangedBounds(t *testing.T) {
	for _, tc := range []struct {
		name, gap string
		mutate    func(*dto.Histogram)
	}{
		{"counter reset", "histogram_reset", func(h *dto.Histogram) {
			h.SampleCount = proto.Uint64(0)
			h.SampleSum = proto.Float64(0)
			for _, b := range h.Bucket {
				b.CumulativeCount = proto.Uint64(0)
			}
		}},
		{"changed bounds", "histogram_bounds_changed", func(h *dto.Histogram) { h.Bucket[1].UpperBound = proto.Float64(11) }},
		{"bad sum", "invalid_histogram_sample", func(h *dto.Histogram) { h.SampleSum = proto.Float64(-1) }},
		{"nonfinite", "invalid_histogram_sample", func(h *dto.Histogram) { h.SampleSum = proto.Float64(math.Inf(1)) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := batchSizeFixture(t, "0.166.0")
			tc.mutate(r.Samples[3].Families[batchItemsFamily].Metric[0].Histogram)
			groups := batchSizeGroups(r)
			s := batchSizeSeries(t, groups[0], "batch/fixture")
			if s.Interval != nil && s.Interval.Through == r.Samples[3].CapturedAt {
				t.Fatalf("invalid histogram produced the latest interval: %+v", s)
			}
			if !slices.Contains(s.Gaps, tc.gap) {
				t.Fatalf("expected %s, got %v", tc.gap, s.Gaps)
			}
		})
	}
}

func TestBatchSizeSourceGapAndAmbiguity(t *testing.T) {
	for _, tc := range []struct {
		name, gap string
		mutate    func(*Sample)
	}{
		{"gap", "discontinuous_scrape_slots", func(s *Sample) {
			s.Slot = s.Slot.Add(2 * time.Second)
			s.CapturedAt = s.CapturedAt.Add(2 * time.Second)
		}},
		{"source change", "source_identity_changed", func(s *Sample) {
			changeOverviewLabel(s.Families["target_info"].Metric[0], "service_instance_id", "new")
		}},
		{"ambiguous source", "ambiguous_source_identity", func(s *Sample) {
			f := s.Families["target_info"]
			f.Metric = append(f.Metric, proto.CloneOf(f.Metric[0]))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := batchSizeFixture(t, "0.166.0")
			tc.mutate(&r.Samples[2])
			for _, group := range batchSizeGroups(r) {
				var gaps []string
				for _, s := range group.Series {
					if s.Interval != nil && s.Interval.Through == r.Samples[2].CapturedAt {
						t.Fatalf("bridged invalid continuity: %+v", s)
					}
					gaps = append(gaps, s.Gaps...)
				}
				if !slices.Contains(append(group.Gaps, gaps...), tc.gap) {
					t.Fatalf("expected %s: group=%v series=%v", tc.gap, group.Gaps, gaps)
				}
			}
		})
	}
}

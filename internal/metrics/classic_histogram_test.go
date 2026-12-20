package metrics

import (
	"math"
	"testing"

	dto "github.com/prometheus/client_model/go"
	"google.golang.org/protobuf/proto"
)

func histogramRow(sum float64, bounds []float64, counts []uint64) *dto.Metric {
	h := &dto.Histogram{SampleCount: proto.Uint64(counts[len(counts)-1]), SampleSum: proto.Float64(sum)}
	for i, bound := range bounds {
		h.Bucket = append(h.Bucket, &dto.Bucket{UpperBound: proto.Float64(bound), CumulativeCount: proto.Uint64(counts[i])})
	}
	return &dto.Metric{Histogram: h}
}

func TestClassicHistogramEstimates(t *testing.T) {
	for _, tc := range []struct {
		name   string
		counts []uint64
		sum    float64
		p50    *float64
		p95    *float64
	}{
		{"empty", []uint64{0, 0, 0}, 0, nil, nil},
		{"sparse", []uint64{0, 1, 1}, 2, proto.Float64(2.5), proto.Float64(3.85)},
		{"zero bound", []uint64{1, 1, 1}, 0, proto.Float64(0), proto.Float64(0)},
		{"p95 overflows", []uint64{0, 9, 10}, 30, proto.Float64(1 + 3*5.0/9), nil},
		{"both overflow", []uint64{0, 0, 1}, 10, nil, nil},
		{"rank on boundary", []uint64{0, 19, 20}, 50, proto.Float64(1 + 3*10.0/19), proto.Float64(4)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bounds := []float64{1, 4, math.Inf(1)}
			if tc.name == "zero bound" {
				bounds[0] = 0
			}
			before, ok := readClassicHistogram(histogramRow(0, bounds, []uint64{0, 0, 0}))
			if !ok {
				t.Fatal("empty cumulative snapshot is valid")
			}
			after, ok := readClassicHistogram(histogramRow(tc.sum, bounds, tc.counts))
			if !ok {
				t.Fatal("valid cumulative snapshot rejected")
			}
			delta, gap := before.interval(after)
			if gap != "" || delta.count != tc.counts[2] {
				t.Fatalf("bad delta: %+v, gap %q", delta, gap)
			}
			for _, want := range []struct {
				rank uint64
				v    *float64
			}{{50, tc.p50}, {95, tc.p95}} {
				got := delta.estimate(want.rank)
				if (got == nil) != (want.v == nil) || got != nil && math.Abs(*got-*want.v) > 1e-12 {
					t.Fatalf("unexpected p%d: got %v want %v", want.rank, got, want.v)
				}
			}
		})
	}
}

func TestClassicHistogramDoesNotRoundRankOutOfInfinity(t *testing.T) {
	// 0.95*float64(count) rounds down to the finite bucket's count, but
	// the exact rank is 0.4 observations higher, in the +Inf bucket.
	const count, finite = 9007199254740892, 8556839292003847
	h := classicHistogram{count: count, buckets: []classicBucket{{1, finite}, {math.Inf(1), count}}}
	if got := h.estimate(95); got != nil {
		t.Fatalf("rounded away overflow: %g", *got)
	}
}

func TestClassicHistogramRejectsInvalidSnapshots(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*dto.Histogram)
	}{
		{"sum missing", func(h *dto.Histogram) { h.SampleSum = nil }},
		{"sum negative", func(h *dto.Histogram) { h.SampleSum = proto.Float64(-1) }},
		{"sum NaN", func(h *dto.Histogram) { h.SampleSum = proto.Float64(math.NaN()) }},
		{"sum infinite", func(h *dto.Histogram) { h.SampleSum = proto.Float64(math.Inf(1)) }},
		{"sum too high", func(h *dto.Histogram) { h.SampleSum = proto.Float64(100) }},
		{"sum too low", func(h *dto.Histogram) { h.SampleSum = proto.Float64(0.5) }},
		{"count missing", func(h *dto.Histogram) { h.SampleCount = nil }},
		{"count imprecise", func(h *dto.Histogram) { h.SampleCount = proto.Uint64(1 << 53) }},
		{"floating count", func(h *dto.Histogram) { h.SampleCountFloat = proto.Float64(2.5) }},
		{"bucket count missing", func(h *dto.Histogram) { h.Bucket[0].CumulativeCount = nil }},
		{"decreasing population", func(h *dto.Histogram) { h.Bucket[0].CumulativeCount = proto.Uint64(3) }},
		{"count disagrees with +Inf", func(h *dto.Histogram) { h.SampleCount = proto.Uint64(4) }},
		{"missing finite buckets", func(h *dto.Histogram) { h.Bucket = h.Bucket[2:] }},
		{"missing +Inf", func(h *dto.Histogram) { h.Bucket = h.Bucket[:2] }},
		{"duplicate bounds", func(h *dto.Histogram) { h.Bucket[1].UpperBound = h.Bucket[0].UpperBound }},
		{"negative bound", func(h *dto.Histogram) { h.Bucket[0].UpperBound = proto.Float64(-1) }},
		{"NaN bound", func(h *dto.Histogram) { h.Bucket[0].UpperBound = proto.Float64(math.NaN()) }},
		{"native schema", func(h *dto.Histogram) { h.Schema = proto.Int32(0) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row := histogramRow(4, []float64{1, 4, math.Inf(1)}, []uint64{1, 3, 3})
			tc.mutate(row.Histogram)
			if _, ok := readClassicHistogram(row); ok {
				t.Fatal("invalid snapshot admitted")
			}
		})
	}
}

func TestClassicHistogramRejectsUnsoundDeltas(t *testing.T) {
	for _, tc := range []struct {
		name, gap     string
		before, after []uint64
		from, through float64
	}{
		{"count reset", "histogram_reset", []uint64{1, 4, 5}, []uint64{1, 3, 4}, 9, 10},
		{"bucket reset", "histogram_reset", []uint64{2, 4, 4}, []uint64{1, 5, 5}, 7, 8},
		{"sum reset", "histogram_reset", []uint64{1, 4, 4}, []uint64{2, 5, 5}, 9, 8},
		{"non-monotonic bucket deltas", "invalid_histogram_interval", []uint64{1, 5, 10}, []uint64{3, 6, 12}, 60, 61},
		{"sum change without operations", "invalid_histogram_interval", []uint64{1, 3, 3}, []uint64{1, 3, 3}, 4, 6},
		{"sum delta disagrees with buckets", "invalid_histogram_interval", []uint64{1, 3, 3}, []uint64{1, 4, 4}, 3, 10},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bounds := []float64{1, 4, math.Inf(1)}
			before, okBefore := readClassicHistogram(histogramRow(tc.from, bounds, tc.before))
			after, okAfter := readClassicHistogram(histogramRow(tc.through, bounds, tc.after))
			if !okBefore || !okAfter {
				t.Fatal("test needs two separately valid snapshots")
			}
			if _, gap := before.interval(after); gap != tc.gap {
				t.Fatalf("got gap %q, want %q", gap, tc.gap)
			}
		})
	}
}

package metrics

import (
	"math"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
)

func TestNetQueueChangeAndSaturation(t *testing.T) {
	for _, tc := range []struct {
		name              string
		sizes             []float64
		edit              func(*Result)
		wantRate, wantETA *float64
	}{
		{"growth with unequal durations", []float64{40, 60, 80}, nil, proto.Float64(20. / 6), proto.Float64(5.5)},
		{"drain", []float64{80, 60, 40}, nil, proto.Float64(-20. / 6), nil},
		{"stable", []float64{40, 40, 40}, nil, proto.Float64(0), nil},
		{"already full", []float64{40, 60, 100}, nil, proto.Float64(40. / 6), nil},
		{"too far to project", []float64{10, 20, 30}, nil, proto.Float64(10. / 6), nil},
		{"only latest pair rose", []float64{50, 40, 80}, nil, proto.Float64(40. / 6), nil},
		{"missing slot before last pair", []float64{40, 60, 80}, func(r *Result) {
			for i := 1; i < len(r.Samples); i++ {
				r.Samples[i].Slot = r.Samples[i].Slot.Add(overviewCadence)
				r.Samples[i].CapturedAt = r.Samples[i].CapturedAt.Add(overviewCadence)
			}
		}, proto.Float64(20. / 6), nil},
		{"latest slot missing", []float64{40, 60, 80}, func(r *Result) {
			r.Diagnostics = append(r.Diagnostics, Diagnostic{Slot: r.Samples[2].Slot.Add(overviewCadence)})
		}, proto.Float64(20. / 6), nil},
		{"latest capacity changed", []float64{40, 60, 80}, func(r *Result) {
			r.Samples[2].Families[QueueCapacityFamily].Metric[0].Gauge.Value = proto.Float64(200)
		}, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := Result{}
			for i, size := range tc.sizes {
				s := overviewFixture(t, "0.166.0", "healthy-1", i)
				s.CapturedAt = s.Slot.Add(time.Duration([]int{0, 0, 1}[i]) * time.Second)
				s.Families[QueueSizeFamily].Metric[0].Gauge.Value = proto.Float64(size)
				s.Families[QueueCapacityFamily].Metric[0].Gauge.Value = proto.Float64(100)
				r.Samples = append(r.Samples, s)
			}
			if tc.edit != nil {
				tc.edit(&r)
			}
			s := oneOverviewSeries(t, overviewGroupOf(t, r, ExporterQueue))
			before := slices.Clone(s.Windows)
			rate, eta := s.QueueTrend()
			if !slices.Equal(before, s.Windows) {
				t.Fatal("net rate replaced an occupancy change window")
			}
			check := func(got, want *float64) bool {
				if got == nil || want == nil {
					return got == want
				}
				return math.Abs(*got-*want) < 1e-9
			}
			var actualRate *float64
			if rate != nil {
				actualRate = &rate.Value
			}
			if !check(actualRate, tc.wantRate) || !check(eta, tc.wantETA) {
				t.Fatalf("unexpected queue trend: rate %+v, ETA %v", rate, eta)
			}
		})
	}
}

func TestInFlightPinnedFixtureAndMissing(t *testing.T) {
	for _, phase := range []struct {
		name string
		want float64
	}{{"healthy-1", 0}, {"failed-1", 1}} {
		s := overviewFixture(t, "0.166.0", phase.name, 0)
		r := Result{Samples: []Sample{s}}
		group := overviewGroupOf(t, r, ExporterInFlight)
		series := oneOverviewSeries(t, group)
		if series.Latest == nil || series.Latest.Value != phase.want || len(series.Windows) != 0 {
			t.Fatalf("%s: unexpected in-flight gauge: %+v", phase.name, series)
		}
		delete(s.Families, QueueSizeFamily)
		if got := oneOverviewSeries(t, overviewGroupOf(t, r, ExporterInFlight)).Latest; got == nil || got.Value != phase.want {
			t.Fatal("in-flight was incorrectly gated on queue size")
		}
		s.Families[ExporterInFlightFamily].Metric[0].Gauge.Value = proto.Float64(0.5)
		if got := oneOverviewSeries(t, overviewGroupOf(t, r, ExporterInFlight)).Latest; got != nil {
			t.Fatal("fractional request count was accepted")
		}
	}
	older := Result{Samples: []Sample{overviewFixture(t, "0.144.0", "healthy-1", 0)}}
	if got := overviewGroupOf(t, older, ExporterInFlight); len(got.Series) != 0 {
		t.Fatal("missing in-flight metric was treated as observed")
	}
}

func TestInFlightRequiresExplicitLogsSignal(t *testing.T) {
	for _, signal := range []string{"", "other", "metrics", "traces"} {
		t.Run(signal, func(t *testing.T) {
			s := overviewFixture(t, "0.166.0", "failed-1", 0)
			changeOverviewLabel(s.Families[ExporterInFlightFamily].Metric[0], "data_type", signal)
			g := overviewGroupOf(t, Result{Samples: []Sample{s}}, ExporterInFlight)
			if len(g.Series) != 0 {
				t.Fatal("non-logs series appeared in the logs in-flight group")
			}
			if slices.Contains(g.Gaps, "unsupported_or_unattributed_series") != !queueSignal(signal) {
				t.Fatalf("unexpected signal coverage: %v", g.Gaps)
			}
		})
	}
}

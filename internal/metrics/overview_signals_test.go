package metrics

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	dto "github.com/prometheus/client_model/go"
	"google.golang.org/protobuf/proto"
)

func multiSignalPair(t *testing.T, release string) Result {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "runtime", "signals", "contrib-"+release+".prom"))
	if err != nil {
		t.Fatal(err)
	}
	r := Result{Samples: []Sample{overviewFixture(t, release, "healthy-1", 0), overviewFixture(t, release, "healthy-2", 1)}}
	for i, sample := range r.Samples {
		families, status := parse(data)
		if status != "" {
			t.Fatal(status)
		}
		for name, f := range families {
			if name == QueueSizeFamily || name == QueueCapacityFamily {
				sample.Families[name].Metric = append(sample.Families[name].Metric, f.Metric...)
				continue
			}
			if i == 1 {
				// Use distinct rates, including observed zero, to test that
				// no counter is substituted or summed across signals.
				switch strings.TrimSuffix(name, "_total") {
				case "otelcol_receiver_accepted_metric_points":
					f.Metric[0].Counter.Value = proto.Float64(5)
				case "otelcol_exporter_sent_metric_points":
					f.Metric[0].Counter.Value = proto.Float64(3)
				case "otelcol_receiver_accepted_spans":
					f.Metric[0].Counter.Value = proto.Float64(2)
				}
			}
			sample.Families[name] = f
		}
	}
	return r
}

func TestOverviewMultiSignalFixtures(t *testing.T) {
	for _, release := range []string{"0.144.0", "0.166.0"} {
		t.Run(release, func(t *testing.T) {
			r := multiSignalPair(t, release)
			for _, tc := range []struct {
				kind   OverviewKind
				signal string
				delta  float64
			}{
				{ReceiverAccepted, "logs", 99}, {ExporterSent, "logs", 99},
				{ReceiverAcceptedPoints, "metrics", 4}, {ExporterSentPoints, "metrics", 2},
				{ReceiverAcceptedSpans, "traces", 1}, {ExporterSentSpans, "traces", 0},
				{ExporterQueue, "logs", 0}, {ExporterMetricsQueue, "metrics", 0}, {ExporterTracesQueue, "traces", 0},
			} {
				g := overviewGroupOf(t, r, tc.kind)
				s := oneOverviewSeries(t, g)
				if g.Signal != tc.signal || len(g.Gaps)+len(s.Gaps) != 0 || len(s.Windows) != 1 || s.Windows[0].Value != tc.delta/5.5 {
					t.Fatalf("%s %s: groups or rate mismatch: %+v", tc.signal, tc.kind, g)
				}
				if tc.kind.IsQueue() && (s.Latest == nil || s.Latest.Value != 0 || s.Latest.Capacity != 4) {
					t.Fatalf("%s queue: %+v", tc.signal, s.Latest)
				}
			}
		})
	}
}

func TestOverviewMultiSignalGapsAreIndependent(t *testing.T) {
	r := multiSignalPair(t, "0.166.0")
	second := r.Samples[1].Families
	// Same exporter and different signals are not queue counterparts.
	f := second[QueueCapacityFamily]
	f.Metric = slices.DeleteFunc(f.Metric, func(m *dto.Metric) bool { return labelValue(m, "data_type") == "traces" })
	// A conflicting signal label cannot override a metric's known name.
	changeOverviewLabel(second["otelcol_exporter_sent_metric_points"].Metric[0], "otel_signal", "traces")
	// A reset does not produce any span acceptance rate.
	second["otelcol_receiver_accepted_spans"].Metric[0].Counter.Value = proto.Float64(0)

	for _, tc := range []struct {
		kind OverviewKind
		gap  string
	}{{ExporterTracesQueue, "missing_queue_counterpart"}, {ExporterSentPoints, "unsupported_or_unattributed_series"}, {ReceiverAcceptedSpans, "counter_reset"}} {
		g := overviewGroupOf(t, r, tc.kind)
		s := oneOverviewSeries(t, g)
		if len(s.Windows) != 0 || (!slices.Contains(g.Gaps, tc.gap) && !slices.Contains(s.Gaps, tc.gap)) {
			t.Fatalf("%s should lose only its own interval: %+v", tc.kind, g)
		}
	}
	for _, kind := range []OverviewKind{ExporterQueue, ExporterMetricsQueue, ExporterSent, ExporterSentSpans, ReceiverAcceptedPoints} {
		g := overviewGroupOf(t, r, kind)
		s := oneOverviewSeries(t, g)
		if len(g.Gaps)+len(s.Gaps) != 0 || len(s.Windows) != 1 {
			t.Fatalf("%s should not inherit another signal's gaps: %+v", kind, g)
		}
	}
}

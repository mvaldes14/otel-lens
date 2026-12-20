package metrics

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	dto "github.com/prometheus/client_model/go"
	"google.golang.org/protobuf/proto"
)

func inFlightExcerpt(t *testing.T, phase string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "runtime", "in-flight", "contrib-0.166.0-"+phase+".prom"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func inFlightSample(t *testing.T, body string) Sample {
	t.Helper()
	families, status := parse([]byte(body))
	if status != "" {
		t.Fatalf("fixture parse status: %s", status)
	}
	at := time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)
	return Sample{Slot: at, CapturedAt: at, Families: families}
}

var nonLogInFlight = []struct {
	kind   OverviewKind
	queue  OverviewKind
	signal string
}{
	{ExporterMetricsInFlight, ExporterMetricsQueue, "metrics"},
	{ExporterTracesInFlight, ExporterTracesQueue, "traces"},
}

func TestInFlightNonLogsPinnedWithoutQueues(t *testing.T) {
	for _, phase := range []struct {
		name string
		want float64
	}{{"backoff", 1}, {"settled", 0}} {
		t.Run(phase.name, func(t *testing.T) {
			s := inFlightSample(t, inFlightExcerpt(t, phase.name))
			r := Result{Samples: []Sample{s}}
			for _, signal := range nonLogInFlight {
				if g := overviewGroupOf(t, r, signal.queue); len(g.Series) != 0 {
					t.Fatalf("%s unexpectedly has queue evidence", signal.signal)
				}
				g := overviewGroupOf(t, r, signal.kind)
				series := oneOverviewSeries(t, g)
				if g.Role != "exporter" || g.Signal != signal.signal || len(series.Windows) != 0 || len(series.Gaps) != 0 ||
					series.Metric != ExporterInFlightFamily || series.Latest == nil || series.Latest.Value != phase.want || !series.Latest.At.Equal(s.CapturedAt) {
					t.Fatalf("expected %s point %g, got %+v", signal.signal, phase.want, g)
				}
			}
			if g := overviewGroupOf(t, r, ExporterInFlight); len(g.Series) != 0 {
				t.Fatal("non-log series appeared as log requests")
			}
		})
	}
}

func TestInFlightNonLogsMissingWithObservedQueues(t *testing.T) {
	for _, release := range []string{"0.144.0", "0.166.0"} {
		t.Run(release, func(t *testing.T) {
			// These supplemental fixture scrapes have non-log queues but no
			// non-log in-flight series. Only the newer base has a logs gauge.
			r := multiSignalPair(t, release)
			for _, signal := range nonLogInFlight {
				if q := oneOverviewSeries(t, overviewGroupOf(t, r, signal.queue)); q.Latest == nil || q.Latest.Value != 0 {
					t.Fatalf("expected an independently observed empty %s queue", signal.signal)
				}
				g := overviewGroupOf(t, r, signal.kind)
				if len(g.Series) != 0 || !slices.Contains(g.Gaps, "no_compatible_series") ||
					slices.Contains(g.Gaps, "missing_metric_family") != (release == "0.144.0") {
					t.Fatalf("missing %s in-flight evidence: %+v", signal.signal, g)
				}
			}
		})
	}
}

func TestInFlightNonLogsRequiresCompatibleExposition(t *testing.T) {
	body := inFlightExcerpt(t, "backoff")
	for _, tc := range []struct {
		name, old, new, gap string
	}{
		{"undeclared type", "# TYPE " + ExporterInFlightFamily + " gauge\n", "", "incompatible_metric_type_or_semantics"},
		{"counter", " gauge\n", " counter\n", "incompatible_metric_type_or_semantics"},
		{"different semantics", "including retry backoff", "excluding retry backoff", "incompatible_metric_type_or_semantics"},
		{"different unit", "export requests", "export batches", "incompatible_metric_type_or_semantics"},
		{"unsupported spelling", ExporterInFlightFamily, ExporterInFlightFamily + "_total", "missing_metric_family"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := inFlightSample(t, strings.ReplaceAll(body, tc.old, tc.new))
			for _, signal := range nonLogInFlight {
				g := overviewGroupOf(t, Result{Samples: []Sample{s}}, signal.kind)
				if len(g.Series) != 0 || !slices.Contains(g.Gaps, tc.gap) {
					t.Fatalf("unexpected evidence: %+v", g)
				}
			}
		})
	}
}

func TestInFlightNonLogsRejectsOnlyAffectedSeries(t *testing.T) {
	body := inFlightExcerpt(t, "backoff")
	for _, tc := range []struct {
		name, groupGap, seriesGap string
		change                    func(*dto.MetricFamily)
	}{
		{"fractional", "", "invalid_metric_sample", func(f *dto.MetricFamily) { f.Metric[0].Gauge.Value = proto.Float64(0.5) }},
		{"negative", "", "invalid_metric_sample", func(f *dto.MetricFamily) { f.Metric[0].Gauge.Value = proto.Float64(-1) }},
		{"duplicate", "", "ambiguous_metric_series", func(f *dto.MetricFamily) {
			duplicate := proto.CloneOf(f.Metric[0])
			slices.Reverse(duplicate.Label)
			f.Metric = append(f.Metric, duplicate)
		}},
		{"missing signal", "unsupported_or_unattributed_series", "", func(f *dto.MetricFamily) {
			changeOverviewLabel(f.Metric[0], "data_type", "")
			changeOverviewLabel(f.Metric[0], "otel_signal", "metrics") // not a substitute
		}},
		{"conflicting signal", "unsupported_or_unattributed_series", "", func(f *dto.MetricFamily) {
			changeOverviewLabel(f.Metric[0], "otel_signal", "traces")
		}},
		{"missing exporter", "unsupported_or_unattributed_series", "", func(f *dto.MetricFamily) {
			changeOverviewLabel(f.Metric[0], "exporter", "")
			changeOverviewLabel(f.Metric[0], "receiver", "otlp")
		}},
		{"conflicting component role", "unsupported_or_unattributed_series", "", func(f *dto.MetricFamily) {
			changeOverviewLabel(f.Metric[0], "processor", "batch")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := inFlightSample(t, body)
			tc.change(s.Families[ExporterInFlightFamily])
			r := Result{Samples: []Sample{s}}
			g := overviewGroupOf(t, r, ExporterMetricsInFlight)
			if tc.groupGap != "" {
				if len(g.Series) != 0 || !slices.Contains(g.Gaps, tc.groupGap) {
					t.Fatalf("unsupported identity was not rejected: %+v", g)
				}
			} else if series := oneOverviewSeries(t, g); series.Latest != nil || !slices.Contains(series.Gaps, tc.seriesGap) {
				t.Fatalf("bad series was not rejected: %+v", series)
			}
			if p := oneOverviewSeries(t, overviewGroupOf(t, r, ExporterTracesInFlight)).Latest; p == nil || p.Value != 1 {
				t.Fatal("metrics gap hid valid traces gauge")
			}
		})
	}
}

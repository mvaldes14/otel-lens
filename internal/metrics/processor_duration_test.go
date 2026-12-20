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

func durationBody(t *testing.T, release, file string) string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("..", "..", "testdata", "runtime", "processor-duration", "contrib-"+release, file+".prom"))
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func durationSample(t *testing.T, body string, i int) Sample {
	t.Helper()
	families, status := ParseInspect([]byte(body))
	if status != "" {
		t.Fatalf("unexpected parse status %q", status)
	}
	slot := time.Date(2026, 1, 1, 0, 0, 5*i, 0, time.FixedZone("fixture", 3600))
	return Sample{Slot: slot, CapturedAt: slot.Add(time.Duration(i+1) * 250 * time.Millisecond), Families: families}
}

func durationPair(t *testing.T, release string) Result {
	t.Helper()
	return Result{Samples: []Sample{
		durationSample(t, durationBody(t, release, "1"), 0),
		durationSample(t, durationBody(t, release, "2"), 1),
	}}
}

func durationGroups(r Result) []ProcessorDurationGroup {
	return ObserveProcessorDuration(r, overviewCadence, NormalizeQueues(r.Samples, "99.0.0"))
}

func TestProcessorDurationPinned(t *testing.T) {
	for _, release := range []string{"0.144.0", "0.166.0"} {
		t.Run(release, func(t *testing.T) {
			r := durationPair(t, release)
			for _, s := range r.Samples {
				changeOverviewLabel(s.Families["target_info"].Metric[0], "service_name", "custom")
				changeOverviewLabel(s.Families["target_info"].Metric[0], "service_version", "dev")
			}
			for i, g := range durationGroups(r) {
				if g.Signal != processorSignals[i] || len(g.Gaps) != 0 || len(g.Series) != 1 {
					t.Fatalf("unexpected group: %+v", g)
				}
				s := g.Series[0]
				metric := processorDurationFamily
				if release == "0.144.0" {
					metric += "_seconds"
				}
				if s.Identity.Component().ID() != "resource/fixture" || s.Metric != metric || len(s.Gaps) != 0 {
					t.Fatalf("unexpected series: %+v", s)
				}
				w := s.Interval
				if w == nil || w.Operations != 1 || w.P50 == nil || *w.P50 != 2.5 || w.P95 == nil || *w.P95 != 4.75 ||
					w.From != r.Samples[0].CapturedAt.UTC() || w.Through != r.Samples[1].CapturedAt.UTC() {
					t.Fatalf("unexpected estimate from bucket [0s, 5s]: %+v", w)
				}
			}
		})
	}
}

func TestProcessorDurationRejectsIncompleteRawConstituentsLocally(t *testing.T) {
	const counter = "other_counter_total"
	const counterText = "# TYPE " + counter + " counter\n" + counter + " 2\n"
	body := durationBody(t, "0.166.0", "2") + counterText
	for _, tc := range []struct {
		name, part, contains, gap string
		change                    func(string) string
	}{
		{"missing bucket", "_bucket", `le="5"`, "histogram_bounds_changed", func(string) string { return "" }},
		{"missing +Inf", "_bucket", `le="+Inf"`, "invalid_histogram_sample", func(string) string { return "" }},
		{"missing count", "_count", "", "invalid_histogram_sample", func(string) string { return "" }},
		{"missing sum", "_sum", "", "invalid_histogram_sample", func(string) string { return "" }},
		{"duplicate numeric bound", "_bucket", `le="5"`, "invalid_histogram_sample", func(row string) string {
			return row + strings.Replace(row, `le="5"`, `le="5.0"`, 1)
		}},
		{"duplicate count", "_count", "", "invalid_histogram_sample", func(row string) string { return row + row }},
		{"duplicate sum", "_sum", "", "invalid_histogram_sample", func(row string) string { return row + row }},
		{"missing le", "_bucket", `le="5"`, "invalid_histogram_sample", func(row string) string { return strings.Replace(row, `,le="5"`, "", 1) }},
		{"nonfinite le", "_bucket", `le="5"`, "invalid_histogram_sample", func(row string) string { return strings.Replace(row, `le="5"`, `le="NaN"`, 1) }},
		{"negative count", "_count", "", "invalid_histogram_sample", func(row string) string { return strings.Replace(row, "} 2", "} -2", 1) }},
		{"imprecise count", "_count", "", "invalid_histogram_sample", func(row string) string { return strings.Replace(row, "} 2", "} 9007199254740992", 1) }},
		{"fractional count", "_count", "", "invalid_histogram_sample", func(row string) string { return strings.Replace(row, "} 2", "} 2.5", 1) }},
		{"timestamp", "_bucket", `le="5"`, "invalid_histogram_sample", func(row string) string { return strings.TrimSuffix(row, "\n") + " 1\n" }},
		{"mismatched constituent label", "_sum", "", "invalid_histogram_sample", func(row string) string {
			return strings.Replace(row, "}", `,route="private"}`, 1)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var changed strings.Builder
			for row := range strings.SplitAfterSeq(body, "\n") {
				if strings.HasPrefix(row, processorDurationFamily+tc.part+"{") && strings.Contains(row, `otel_signal="logs"`) && strings.Contains(row, tc.contains) {
					row = tc.change(row)
				}
				changed.WriteString(row)
			}
			r := durationPair(t, "0.166.0")
			r.Samples[1] = durationSample(t, changed.String(), 1)
			if got := r.Samples[1].Families[counter].Metric[0].GetCounter().GetValue(); got != 2 {
				t.Fatalf("unrelated counter affected: %g", got)
			}
			groups := durationGroups(r)
			assertDurationGap(t, groups[0], tc.gap)
			for _, g := range groups[1:] {
				if len(g.Series) != 1 || g.Series[0].Interval == nil {
					t.Fatalf("unrelated signal lost: %+v", g)
				}
			}
		})
	}
}

func assertDurationGap(t *testing.T, g ProcessorDurationGroup, want string) {
	t.Helper()
	gaps := slices.Clone(g.Gaps)
	for _, s := range g.Series {
		if s.Interval != nil {
			t.Fatalf("unexpected interval for %s: %+v", want, s.Interval)
		}
		gaps = append(gaps, s.Gaps...)
	}
	if !slices.Contains(gaps, want) {
		t.Fatalf("wanted %q in %v", want, gaps)
	}
}

func TestProcessorDurationCompatibilityAndContinuity(t *testing.T) {
	for _, tc := range []struct {
		name, gap string
		mutate    func(Result)
	}{
		{"unknown family", "missing_metric_family", func(r Result) {
			delete(r.Samples[1].Families, processorDurationFamily)
		}},
		{"alias change", "insufficient_interval", func(r Result) {
			f := r.Samples[1].Families
			alias := processorDurationFamily + "_seconds"
			f[alias] = f[processorDurationFamily]
			f[alias].Name = proto.String(alias)
			delete(f, processorDurationFamily)
		}},
		{"alias collision", "ambiguous_metric_aliases", func(r Result) {
			f := r.Samples[1].Families
			alias := processorDurationFamily + "_seconds"
			f[alias] = proto.CloneOf(f[processorDurationFamily])
			f[alias].Name = proto.String(alias)
		}},
		{"changed source", "source_identity_changed", func(r Result) {
			changeOverviewLabel(r.Samples[1].Families["target_info"].Metric[0], "service_instance_id", "different")
		}},
		{"ambiguous source", "ambiguous_source_identity", func(r Result) {
			f := r.Samples[1].Families["target_info"]
			row := proto.CloneOf(f.Metric[0])
			changeOverviewLabel(row, "service_instance_id", "different")
			f.Metric = append(f.Metric, row)
		}},
		{"changed labels", "insufficient_interval", func(r Result) {
			m := r.Samples[1].Families[processorDurationFamily].Metric[0]
			m.Label = append(m.Label, &dto.LabelPair{Name: proto.String("route"), Value: proto.String("private")})
		}},
		{"missing processor", "unsupported_or_unattributed_series", func(r Result) {
			changeOverviewLabel(r.Samples[1].Families[processorDurationFamily].Metric[0], "processor", "")
		}},
		{"conflicting role", "unsupported_or_unattributed_series", func(r Result) {
			m := r.Samples[1].Families[processorDurationFamily].Metric[0]
			m.Label = append(m.Label, &dto.LabelPair{Name: proto.String("exporter"), Value: proto.String("debug")})
		}},
		{"missing signal", "unsupported_or_unattributed_series", func(r Result) {
			changeOverviewLabel(r.Samples[1].Families[processorDurationFamily].Metric[0], "otel_signal", "")
		}},
		{"conflicting series instance", "conflicting_source_identity", func(r Result) {
			m := r.Samples[1].Families[processorDurationFamily].Metric[0]
			m.Label = append(m.Label, &dto.LabelPair{Name: proto.String("service_instance_id"), Value: proto.String("different")})
		}},
		{"changed bounds", "histogram_bounds_changed", func(r Result) {
			r.Samples[1].Families[processorDurationFamily].Metric[0].Histogram.Bucket[2].UpperBound = proto.Float64(11)
		}},
		{"changed HELP", "incompatible_metric_type_or_semantics", func(r Result) {
			r.Samples[1].Families[processorDurationFamily].Help = proto.String("Duration of HTTP requests")
		}},
		{"wrong unit", "incompatible_metric_type_or_semantics", func(r Result) {
			r.Samples[1].Families[processorDurationFamily].Unit = proto.String("ms")
		}},
		{"wrong type", "incompatible_metric_type_or_semantics", func(r Result) {
			r.Samples[1].Families[processorDurationFamily].Type = dto.MetricType_GAUGE.Enum()
		}},
		{"scrape gap", "discontinuous_scrape_slots", func(r Result) {
			r.Samples[1].Slot = r.Samples[1].Slot.Add(overviewCadence)
			r.Samples[1].CapturedAt = r.Samples[1].CapturedAt.Add(overviewCadence)
		}},
		{"zero operations", "zero_histogram_operations", func(r Result) { r.Samples[1].Families = r.Samples[0].Families }},
		{"reset", "histogram_reset", func(r Result) {
			r.Samples[0].Families[processorDurationFamily], r.Samples[1].Families[processorDurationFamily] = r.Samples[1].Families[processorDurationFamily], r.Samples[0].Families[processorDurationFamily]
		}},
		{"restart with stable target", "process_restart_observed", func(r Result) {
			const uptime = "otelcol_process_uptime"
			for i, s := range r.Samples {
				process := proto.CloneOf(overviewFixture(t, "0.166.0", "healthy-1", 0).Families[uptime])
				process.Metric[0].Counter.Value = proto.Float64(float64(10 - i*9))
				s.Families[uptime] = process
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := durationPair(t, "0.166.0")
			tc.mutate(r)
			assertDurationGap(t, durationGroups(r)[0], tc.gap)
		})
	}
}

func TestProcessorDurationKeepsOlderEvidenceAndRecovers(t *testing.T) {
	r := durationPair(t, "0.166.0")
	first := r.Samples[1].CapturedAt.UTC()
	for i, file := range []string{"1", "2"} {
		r.Samples = append(r.Samples, durationSample(t, durationBody(t, "0.166.0", file), i+2))
		s := durationGroups(r)[0].Series[0]
		if !slices.Contains(s.Gaps, "histogram_reset") || s.Interval == nil {
			t.Fatalf("reset erased an independent interval: %+v", s)
		}
		if i == 0 && (s.Interval.Through != first || !slices.Contains(s.Gaps, "newer_evidence_unavailable")) ||
			i == 1 && (s.Interval.From != r.Samples[2].CapturedAt.UTC() || slices.Contains(s.Gaps, "newer_evidence_unavailable")) {
			t.Fatalf("wrong interval/freshness after reset: %+v", s)
		}
	}
}

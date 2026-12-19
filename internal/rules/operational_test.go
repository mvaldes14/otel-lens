package rules

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/mvaldes14/otel-lens/internal/metrics"
	dto "github.com/prometheus/client_model/go"
	"github.com/prometheus/common/expfmt"
	"github.com/prometheus/common/model"
	"google.golang.org/protobuf/proto"
)

const (
	operationalCadence = 5 * time.Second
	operationalEnqueue = "otelcol_exporter_enqueue_failed_log_records"
	operationalFailure = "otelcol_exporter_send_failed_log_records"
	operationalSent    = "otelcol_exporter_sent_log_records"
	operationalRefused = "otelcol_receiver_refused_log_records"
)

func operationalFixture(t *testing.T, release string, snapshots ...string) metrics.Result {
	t.Helper()
	start := time.Date(2026, 1, 1, 1, 0, 0, 0, time.FixedZone("fixture", 3600))
	result := metrics.Result{}
	for i, name := range snapshots {
		f, err := os.Open(filepath.Join("..", "..", "testdata", "runtime", "snapshots", "contrib-"+release, name+".prom"))
		if err != nil {
			t.Fatal(err)
		}
		p := expfmt.NewTextParser(model.LegacyValidation)
		families, err := p.TextToMetricFamilies(f)
		closeErr := f.Close()
		if err != nil || closeErr != nil {
			t.Fatalf("read fixture: %v; close: %v", err, closeErr)
		}
		at := start.Add(time.Duration(i) * operationalCadence)
		result.Samples = append(result.Samples, metrics.Sample{Slot: at, CapturedAt: at.Add(time.Millisecond), Families: families})
	}
	return result
}

func operationalRule(t *testing.T, result metrics.Result, id ID) OperationalCheck {
	t.Helper()
	for _, r := range EvaluateOperational(metrics.ObserveFindingEvidence(result, operationalCadence)) {
		if r.ID == id {
			return r
		}
	}
	t.Fatalf("missing check %s", id)
	return OperationalCheck{}
}

func TestOperationalPinnedFindings(t *testing.T) {
	for _, release := range []string{"0.144.0", "0.166.0"} {
		t.Run(release, func(t *testing.T) {
			failed := operationalFixture(t, release, "failed-1", "failed-2")
			queue := operationalRule(t, failed, QueuePressureID)
			if queue.Outcome != Finding || len(queue.Targets) != 1 {
				t.Fatalf("queue pressure: %+v", queue)
			}
			if q := queue.Targets[0].Pressure; q == nil || q.MinSize != 4 || q.MaxSize != 4 || q.Capacity != 4 || q.Observations != 2 {
				t.Fatalf("queue evidence: %+v", q)
			}
			suffix := ""
			if release == "0.144.0" {
				suffix = "_total"
			}
			for _, tc := range []struct {
				id                      ID
				family, role, transport string
				delta                   float64
			}{
				{"RUN002", operationalEnqueue, "exporter", "", 92},
				{"RUN003", operationalFailure, "exporter", "", 7},
				{"RUN004", operationalRefused, "receiver", "http", 92},
			} {
				r := operationalRule(t, failed, tc.id)
				if r.Outcome != Finding || r.Role != tc.role || r.Transport != tc.transport || len(r.Targets) != 1 {
					t.Fatalf("unexpected check: %+v", r)
				}
				target := r.Targets[0]
				d := target.Delta
				if d == nil || d.Delta != tc.delta || d.From != failed.Samples[0].CapturedAt.UTC() ||
					d.Through != failed.Samples[1].CapturedAt.UTC() || target.Metric != tc.family+suffix {
					t.Fatalf("incorrect evidence for %s: %+v %+v", tc.id, target, d)
				}
			}
			healthy := operationalFixture(t, release, "healthy-1", "healthy-2")
			for _, tc := range []struct {
				id   ID
				want Outcome
			}{
				{QueuePressureID, Pass}, {"RUN002", Unknown}, {"RUN003", Unknown}, {"RUN004", Pass},
			} {
				if tc.id == "RUN003" && release == "0.144.0" {
					tc.want = Pass
				}
				r := operationalRule(t, healthy, tc.id)
				if r.Outcome != tc.want || len(r.Targets) != 1 {
					t.Fatalf("baseline %s: %+v", tc.id, r)
				}
				target := r.Targets[0]
				if tc.want == Unknown && (target.Delta != nil || !slices.Contains(r.Gaps, "missing_metric_family")) {
					t.Fatalf("missing series treated as zero: %+v", r)
				}
				if tc.id != QueuePressureID && tc.want == Pass && (target.Delta == nil || target.Delta.Delta != 0) {
					t.Fatalf("observed zero treated as absent: %+v", r)
				}
			}
		})
	}
}

func TestOperationalQueueRequiresSustainedWindow(t *testing.T) {
	for _, tc := range []struct {
		name, gap string
		change    func(*metrics.Result)
		want      Outcome
	}{
		{"threshold", "", func(r *metrics.Result) {
			for _, s := range r.Samples {
				s.Families[metrics.QueueCapacityFamily].Metric[0].Gauge.Value = proto.Float64(5)
			}
		}, Finding},
		{"transient", "", func(r *metrics.Result) {
			r.Samples[1].Families[metrics.QueueSizeFamily].Metric[0].Gauge.Value = proto.Float64(2)
		}, Pass},
		{"short capture", "insufficient_sustained_window", func(r *metrics.Result) {
			r.Samples[1].CapturedAt = r.Samples[1].Slot
		}, Unknown},
		{"capacity change", "queue_capacity_changed", func(r *metrics.Result) {
			r.Samples[1].Families[metrics.QueueCapacityFamily].Metric[0].Gauge.Value = proto.Float64(5)
		}, Unknown},
		{"gap", "discontinuous_scrape_slots", func(r *metrics.Result) {
			skipOperationalSlot(r)
		}, Unknown},
		{"queue mismatch", "missing_queue_counterpart", func(r *metrics.Result) {
			m := r.Samples[1].Families[metrics.QueueCapacityFamily].Metric[0]
			setOperationalLabel(m, "private_partition", "private-A")
		}, Unknown},
		{"ambiguous queue", "ambiguous_queue_identity", func(r *metrics.Result) {
			for _, kind := range []string{metrics.QueueCapacityFamily, metrics.QueueSizeFamily} {
				family := r.Samples[1].Families[kind]
				m := proto.CloneOf(family.Metric[0])
				setOperationalLabel(m, "private_partition", "private-other")
				family.Metric = append(family.Metric, m)
			}
		}, Unknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := operationalFixture(t, "0.166.0", "failed-1", "failed-2")
			tc.change(&r)
			assertOperationalOutcome(t, operationalRule(t, r, QueuePressureID), tc.want, tc.gap)
		})
	}
}

func TestOperationalPressureRestartsAfterCapacityChange(t *testing.T) {
	r := operationalFixture(t, "0.166.0", "failed-1", "failed-2", "failed-2", "failed-2", "failed-2")
	const cadence = 2 * time.Second
	for i := range r.Samples {
		s := &r.Samples[i]
		s.Slot = r.Samples[0].Slot.Add(time.Duration(i) * cadence)
		s.CapturedAt = s.Slot.Add(time.Millisecond)
		if i > 0 {
			s.Families[metrics.QueueCapacityFamily].Metric[0].Gauge.Value = proto.Float64(5)
		}
	}
	for _, check := range EvaluateOperational(metrics.ObserveFindingEvidence(r, cadence)) {
		if check.ID == QueuePressureID {
			assertOperationalOutcome(t, check, Finding, "queue_capacity_changed")
			w := check.Targets[0].Pressure
			if w == nil || !w.From.Equal(r.Samples[1].CapturedAt) || !w.Through.Equal(r.Samples[4].CapturedAt) ||
				w.Observations != 4 || w.Capacity != 5 {
				t.Fatalf("pressure must use only the stable streak: %+v", w)
			}
			return
		}
	}
	t.Fatal("queue pressure check missing")
}

func TestOperationalCounterRejectsUnverifiedIntervals(t *testing.T) {
	for _, tc := range []struct {
		name, gap string
		change    func(*metrics.Result)
	}{
		{"gap", "discontinuous_scrape_slots", skipOperationalSlot},
		{"reset", "counter_reset", func(r *metrics.Result) {
			r.Samples[1].Families[operationalFailure].Metric[0].Counter.Value = proto.Float64(1)
		}},
		{"unexpected alias", "ambiguous_metric_aliases", func(r *metrics.Result) {
			f := r.Samples[1].Families
			f[operationalFailure+"_total"] = f[operationalFailure]
		}},
		{"unexpected unit", "incompatible_metric_type_or_semantics", func(r *metrics.Result) {
			r.Samples[1].Families[operationalFailure].Unit = proto.String("bytes")
		}},
		{"undeclared type", "incompatible_metric_type_or_semantics", func(r *metrics.Result) {
			r.Samples[1].Families[operationalFailure].Type = nil
		}},
		{"unsupported help for release", "incompatible_metric_type_or_semantics", func(r *metrics.Result) {
			r.Samples[1].Families[operationalFailure].Help = proto.String("Number of log records in failed attempts to send to destination. [Alpha]")
		}},
		{"changed source", "source_identity_changed", func(r *metrics.Result) {
			setOperationalLabel(r.Samples[1].Families["target_info"].Metric[0], "service_instance_id", "other-instance")
		}},
		{"ambiguous source", "ambiguous_source_metadata", func(r *metrics.Result) {
			f := r.Samples[1].Families["target_info"]
			f.Metric = append(f.Metric, proto.CloneOf(f.Metric[0]))
		}},
		{"inconsistent source labels", "incompatible_finding_labels", func(r *metrics.Result) {
			setOperationalLabel(r.Samples[1].Families[operationalFailure].Metric[0], "service_instance_id", "other-instance")
		}},
		{"restart", "process_restart_observed", func(r *metrics.Result) {
			r.Samples[1].Families["otelcol_process_uptime"].Metric[0].Counter.Value = proto.Float64(1)
		}},
		{"duplicate full series", "ambiguous_metric_series", func(r *metrics.Result) {
			f := r.Samples[1].Families[operationalFailure]
			f.Metric = append(f.Metric, proto.CloneOf(f.Metric[0]))
		}},
		{"changed error series", "incomplete_series_observations", func(r *metrics.Result) {
			setOperationalLabel(r.Samples[1].Families[operationalFailure].Metric[0], "error_type", "other-error")
		}},
		{"changed destination series", "incomplete_series_observations", func(r *metrics.Result) {
			setOperationalLabel(r.Samples[1].Families[operationalFailure].Metric[0], "url_path", "/other-private")
		}},
		{"conflicting signal", "unsupported_or_unattributed_series", func(r *metrics.Result) {
			setOperationalLabel(r.Samples[1].Families[operationalFailure].Metric[0], "otel_signal", "traces")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := operationalFixture(t, "0.166.0", "failed-1", "failed-2")
			tc.change(&r)
			assertOperationalOutcome(t, operationalRule(t, r, "RUN003"), Unknown, tc.gap)
		})
	}
	for _, transport := range []string{"", "grpc"} {
		r := operationalFixture(t, "0.166.0", "failed-1", "failed-2")
		setOperationalLabel(r.Samples[1].Families[operationalRefused].Metric[0], "transport", transport)
		assertOperationalOutcome(t, operationalRule(t, r, "RUN004"), Unknown, "unsupported_or_unattributed_series")
	}
}

func TestOperationalRecoveryAndIndependentContext(t *testing.T) {
	for _, tc := range []struct {
		name     string
		change   func(*metrics.Result)
		wantRate bool
	}{
		{"matched retry and throughput", func(*metrics.Result) {}, true},
		{"unrelated exporter", func(r *metrics.Result) {
			for _, s := range r.Samples {
				setOperationalLabel(s.Families[operationalSent].Metric[0], "exporter", "otlphttp/private-other")
			}
		}, false},
		{"unrelated destination", func(r *metrics.Result) {
			for _, s := range r.Samples {
				setOperationalLabel(s.Families[operationalSent].Metric[0], "url_path", "/unrelated-private")
			}
		}, false},
		{"unrelated resource label", func(r *metrics.Result) {
			for _, s := range r.Samples {
				setOperationalLabel(s.Families[operationalSent].Metric[0], "resource", "other-private")
			}
		}, false},
		{"touching interval only", func(r *metrics.Result) {
			delete(r.Samples[2].Families, operationalSent)
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := operationalFixture(t, "0.166.0", "failed-2", "failed-1", "failed-2")
			for _, s := range r.Samples {
				setOperationalLabel(s.Families[operationalFailure].Metric[0], "error_permanent", "false")
				// Keep the fixture instance but set a monotonic uptime across
				// the synthetic counter reset and recovery.
				s.Families["otelcol_process_uptime"].Metric[0].Counter.Value = proto.Float64(100)
			}
			r.Samples[2].Families[operationalSent].Metric[0].Counter.Value = proto.Float64(149)
			tc.change(&r)
			check := operationalRule(t, r, "RUN003")
			assertOperationalOutcome(t, check, Finding, "counter_reset")
			target := check.Targets[0]
			if target.Delta == nil || target.Delta.Delta != 7 || !target.Delta.From.Equal(r.Samples[1].CapturedAt) {
				t.Fatalf("incorrect recovery interval: %+v", target)
			}
			if tc.wantRate && (len(target.Context) != 1 || target.Context[0].Kind != metrics.ExporterSent || target.Context[0].Window.Value != 2) {
				t.Fatalf("failed attempts and independent positive rate should coexist: %+v", target.Context)
			}
			if !tc.wantRate && (len(target.Context) != 0 || !slices.Contains(target.Gaps, "exporter_sent_context_unavailable")) {
				t.Fatalf("unrelated context attached: %+v", target)
			}
			if !slices.Contains(target.Gaps, "exporter_queue_context_unavailable") {
				t.Fatal("destination-specific counter must not inherit component-wide queue context")
			}
		})
	}
}

func TestOperationalSeparateFailureSeriesAndPartialCoverage(t *testing.T) {
	r := operationalFixture(t, "0.166.0", "failed-1", "failed-2")
	for i, s := range r.Samples {
		f := s.Families[operationalFailure]
		m := proto.CloneOf(f.Metric[0])
		setOperationalLabel(m, "error_type", "other-private-error")
		m.Counter.Value = proto.Float64(float64(2 + i*3))
		f.Metric = append(f.Metric, m)
	}
	r.Diagnostics = []metrics.Diagnostic{{Slot: r.Samples[1].Slot.Add(operationalCadence), Status: metrics.StatusTimeout}}
	check := operationalRule(t, r, "RUN003")
	assertOperationalOutcome(t, check, Finding, "incomplete_collection")
	var deltas []float64
	for _, target := range check.Targets {
		if target.Delta == nil || !slices.Contains(target.Gaps, "newer_evidence_unavailable") {
			t.Fatalf("missing valid evidence or gap: %+v", target)
		}
		deltas = append(deltas, target.Delta.Delta)
	}
	slices.Sort(deltas)
	if !slices.Equal(deltas, []float64{3, 7}) {
		t.Fatalf("error series must not be aggregated: %v", deltas)
	}
}

func skipOperationalSlot(r *metrics.Result) {
	r.Diagnostics = []metrics.Diagnostic{{Slot: r.Samples[1].Slot, Status: metrics.StatusSkipped}}
	r.Samples[1].Slot = r.Samples[1].Slot.Add(operationalCadence)
	r.Samples[1].CapturedAt = r.Samples[1].CapturedAt.Add(operationalCadence)
}

func setOperationalLabel(m *dto.Metric, key, value string) {
	for _, l := range m.Label {
		if l.GetName() == key {
			l.Value = proto.String(value)
			return
		}
	}
	m.Label = append(m.Label, &dto.LabelPair{Name: proto.String(key), Value: proto.String(value)})
}

func assertOperationalOutcome(t *testing.T, r OperationalCheck, want Outcome, gap string) {
	t.Helper()
	if r.Outcome != want {
		t.Fatalf("wanted %s, got %+v", want, r)
	}
	seen := slices.Contains(r.Gaps, gap)
	for _, target := range r.Targets {
		seen = seen || slices.Contains(target.Gaps, gap)
	}
	if gap != "" && !seen {
		t.Fatalf("missing %q: %+v", gap, r)
	}
}

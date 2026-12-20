package report

import (
	"bytes"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/mvaldes14/otel-lens/internal/metrics"
	"github.com/mvaldes14/otel-lens/internal/rules"
	dto "github.com/prometheus/client_model/go"
	"google.golang.org/protobuf/proto"
)

const refusedLogs = "otelcol_receiver_refused_log_records"

func logsRefusalRule(t *testing.T, report Inspect) inspectCounterRule {
	t.Helper()
	for _, rule := range report.CounterRules {
		if rule.ID == "RUN004" {
			return rule
		}
	}
	t.Fatal("missing legacy logs RUN004 field")
	return inspectCounterRule{}
}

func TestInspectPinnedFilelogRefusals(t *testing.T) {
	for _, tc := range []struct {
		release string
		delta   float64
	}{{"0.144.0", 86}, {"0.166.0", 88}} {
		for _, phase := range []string{"idle", "healthy", "failed"} {
			t.Run(tc.release+"/"+phase, func(t *testing.T) {
				data := receiverFixturePair(t, "logs", tc.release, phase)
				r := NewInspectOverview(data, failureCadence, "99.9.9", false)
				c := logsRefusalRule(t, r.Inspect)
				want, gap, delta := rules.Unknown, "missing_counter_family", float64(0)
				switch phase {
				case "healthy":
					want, gap = rules.Pass, ""
				case "failed":
					want, gap, delta = rules.Finding, "", tc.delta
				}
				if c.Outcome != want || c.Scope != "receiver" || c.Metric != refusedLogs || c.Units != "log_records" || c.Signal != "" ||
					r.MeetsThreshold("warning") != (want == rules.Finding) || r.MeetsThreshold("critical") {
					t.Fatalf("wrong legacy projection or threshold: %+v", c)
				}
				for _, other := range slices.Concat(r.CounterRules, r.ExporterFailureRules, r.ReceiverRefusalRules) {
					if other.ID == "RUN004" && other.Signal == "" {
						continue
					}
					if other.Outcome != rules.Unknown || len(other.Series) != 0 {
						t.Fatalf("logs receiver evidence leaked into an independent rule: %+v", other)
					}
				}
				if r.Rule.Outcome != rules.Unknown || len(r.QueuePressureBySignal)+len(r.ExporterInvestigations) > 0 {
					t.Fatal("receiver evidence was joined to exporter or queue evidence")
				}
				diagnose := NewRuntimeDiagnose(Audit{}, data, failureCadence, "99.9.9")
				legacy := logsRefusalRule(t, diagnose.Inspect)
				legacyGap := "incompatible_counter_labels"
				if phase == "idle" {
					legacyGap = gap
				}
				if diagnose.MeetsThreshold("warning") || legacy.Outcome != rules.Unknown || len(legacy.Series) != 0 || !slices.Contains(legacy.Gaps, legacyGap) {
					t.Fatalf("standalone admission leaked into diagnose: %+v", legacy)
				}
				if phase == "idle" {
					if len(c.Series) != 0 || !slices.Contains(c.Gaps, gap) {
						t.Fatalf("unobserved series was treated as zero: %+v", c)
					}
					return
				}
				if len(c.Series) != 1 || len(c.Gaps) != 0 {
					t.Fatalf("incorrect series coverage: %+v", c)
				}
				s := c.Series[0]
				if d := s.Evidence; s.Label != "series#1" || s.Component != "" || s.ValidIntervals != 1 || s.Outcome != want || len(s.Gaps) != 0 ||
					d == nil || d.Delta != delta || !d.From.Equal(data.Samples[0].CapturedAt) || !d.Through.Equal(data.Samples[1].CapturedAt) {
					t.Fatalf("want delta %g at sample times without changing logs fields: %+v", delta, s)
				}
			})
		}
	}
}

func TestInspectLogsRefusalRejectsUnprovenIntervals(t *testing.T) {
	set := func(f *dto.MetricFamily, key, value string) { setRefusalLabel(f.Metric[0], key, value) }
	for _, tc := range []struct {
		name, gap string
		mutate    func(*metrics.Sample, *dto.MetricFamily)
	}{
		{"missing transport", "incompatible_counter_labels", func(_ *metrics.Sample, f *dto.MetricFamily) {
			m := f.Metric[0]
			m.Label = slices.DeleteFunc(m.Label, func(l *dto.LabelPair) bool { return l.GetName() == "transport" })
		}},
		{"unsupported transport", "incompatible_counter_labels", func(_ *metrics.Sample, f *dto.MetricFamily) { set(f, "transport", "http://private") }},
		{"invalid receiver", "incompatible_counter_labels", func(_ *metrics.Sample, f *dto.MetricFamily) { set(f, "receiver", "filelog/") }},
		{"contradictory role", "incompatible_counter_labels", func(_ *metrics.Sample, f *dto.MetricFamily) { set(f, "exporter", "debug") }},
		{"wrong signal even on OTLP/HTTP", "incompatible_counter_labels", func(_ *metrics.Sample, f *dto.MetricFamily) {
			set(f, "receiver", "otlp/fixture")
			set(f, "transport", "http")
			set(f, "otel_signal", "metrics")
		}},
		{"wrong semantics", "incompatible_counter_type_or_unit", func(_ *metrics.Sample, f *dto.MetricFamily) {
			f.Help = proto.String("Number of failed receives. [Alpha]")
		}},
		{"changed full identity", "missing_counter_series", func(_ *metrics.Sample, f *dto.MetricFamily) { set(f, "route", "private-route") }},
		{"duplicate", "ambiguous_counter_series", func(_ *metrics.Sample, f *dto.MetricFamily) { f.Metric = append(f.Metric, proto.CloneOf(f.Metric[0])) }},
		{"both aliases", "ambiguous_counter_aliases", func(s *metrics.Sample, f *dto.MetricFamily) {
			alias := proto.CloneOf(f)
			alias.Name = proto.String(refusedLogs + "_total")
			s.Families[alias.GetName()] = alias
		}},
		{"alias change", "counter_spelling_changed", func(s *metrics.Sample, f *dto.MetricFamily) {
			delete(s.Families, refusedLogs)
			f.Name = proto.String(refusedLogs + "_total")
			s.Families[f.GetName()] = f
		}},
		{"reset", "counter_reset", func(_ *metrics.Sample, f *dto.MetricFamily) { f.Metric[0].Counter.Value = proto.Float64(0) }},
		{"gap", "discontinuous_counter_samples", func(s *metrics.Sample, _ *dto.MetricFamily) {
			s.Slot = s.Slot.Add(failureCadence)
			s.CapturedAt = s.CapturedAt.Add(failureCadence)
		}},
		{"source change", "mapping_conflicting", func(s *metrics.Sample, _ *dto.MetricFamily) {
			set(s.Families["target_info"], "service_instance_id", "private-source")
		}},
		{"source conflict", "conflicting_source_identity", func(_ *metrics.Sample, f *dto.MetricFamily) { set(f, "service_instance_id", "private-source") }},
		{"competing sources", "conflicting_source_identity", func(s *metrics.Sample, f *dto.MetricFamily) {
			delete(s.Families, "target_info")
			other := proto.CloneOf(f.Metric[0])
			setRefusalLabel(other, "service_instance_id", "other-source")
			set(f, "service_instance_id", "fixture-instance")
			f.Metric = append(f.Metric, other)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := receiverFixturePair(t, "logs", "0.166.0", "failed")
			// For label-policy cases, the same labels at both endpoints would
			// otherwise make a valid-looking positive interval.
			start := 1
			if tc.gap == "incompatible_counter_labels" || tc.gap == "conflicting_source_identity" {
				start = 0
			}
			for i := start; i < len(data.Samples); i++ {
				s := &data.Samples[i]
				tc.mutate(s, s.Families[refusedLogs])
			}
			r := NewInspectOverview(data, failureCadence, "", false)
			c := logsRefusalRule(t, r.Inspect)
			foundGap := slices.Contains(c.Gaps, tc.gap)
			for _, s := range c.Series {
				foundGap = foundGap || slices.Contains(s.Gaps, tc.gap)
				if s.Outcome != rules.Unknown || s.ValidIntervals != 0 || s.Evidence != nil {
					t.Fatalf("unproven interval produced evidence: %+v", s)
				}
			}
			if c.Outcome != rules.Unknown || r.MeetsThreshold("info") || !foundGap {
				t.Fatalf("want unknown with %s: %+v", tc.gap, c)
			}
		})
	}
}

func TestInspectLogsRefusalRecoversAfterObservedRestart(t *testing.T) {
	data := receiverFixturePair(t, "logs", "0.166.0", "failed")
	const uptime = "otelcol_process_uptime"
	for i, s := range overviewFixturePair(t, "0.166.0", "healthy").Samples {
		data.Samples[i].Families[uptime] = s.Families[uptime]
		data.Samples[i].Families[uptime].Metric[0].Counter.Value = proto.Float64(float64(30 - 29*i))
	}
	c := logsRefusalRule(t, NewInspectOverview(data, failureCadence, "", false).Inspect)
	if c.Outcome != rules.Unknown || len(c.Series) != 1 || c.Series[0].Evidence != nil ||
		!slices.Contains(c.Series[0].Gaps, "process_restart_observed") {
		t.Fatalf("positive delta across a restart must not be admitted: %+v", c)
	}
	last := data.Samples[1]
	last.Slot = last.Slot.Add(failureCadence)
	last.CapturedAt = last.CapturedAt.Add(failureCadence)
	last.Families = maps.Clone(last.Families)
	for name, value := range map[string]float64{uptime: 6, refusedLogs: 121} {
		last.Families[name] = proto.CloneOf(last.Families[name])
		last.Families[name].Metric[0].Counter.Value = proto.Float64(value)
	}
	data.Samples = append(data.Samples, last)
	r := NewInspectOverview(data, failureCadence, "", false)
	c = logsRefusalRule(t, r.Inspect)
	if c.Outcome != rules.Finding || !r.MeetsThreshold("warning") || len(c.Series) != 1 || c.Series[0].ValidIntervals != 1 {
		t.Fatalf("valid interval after restart did not recover: %+v", c)
	}
	if d := c.Series[0].Evidence; d == nil || d.Delta != 5 || !d.From.Equal(data.Samples[1].CapturedAt) || !d.Through.Equal(last.CapturedAt) {
		t.Fatalf("finding bridged restart or used wrong interval: %+v", d)
	}
}

func TestInspectLogsRefusalSeriesStayIndependentAndRedacted(t *testing.T) {
	data := receiverFixturePair(t, "logs", "0.166.0", "failed")
	const safe, unsafe, transport, route = "filelog/fixture", "filelog/private:receiver", "private-protocol", "private-route"
	for i, s := range data.Samples {
		delete(s.Families, "target_info") // release metadata is not eligibility
		f := s.Families[refusedLogs]
		m := f.Metric[0]
		setRefusalLabel(m, "data_type", "logs")
		setRefusalLabel(m, "route", route)
		other := proto.CloneOf(m)
		setRefusalLabel(other, "transport", transport)
		other.Counter.Value = proto.Float64(float64(3 * i))
		notDisplayable := proto.CloneOf(m)
		setRefusalLabel(notDisplayable, "receiver", unsafe)
		notDisplayable.Counter.Value = proto.Float64(float64(2 * i))
		invalid := proto.CloneOf(m)
		setRefusalLabel(invalid, "otel_signal", "traces")
		f.Metric = append(f.Metric, other, notDisplayable, invalid)
	}
	redacted := NewInspectOverview(data, failureCadence, "99.9.9", false)
	named := NewInspectOverview(data, failureCadence, "99.9.9", true)
	c := logsRefusalRule(t, named.Inspect)
	if c.Outcome != rules.Finding || len(c.Series) != 3 || !slices.Contains(c.Gaps, "incompatible_counter_labels") {
		t.Fatalf("independent receiver series lost or merged: %+v", c)
	}
	for i, delta := range []float64{88, 3, 2} {
		if s := c.Series[i]; s.Evidence == nil || s.Evidence.Delta != delta || s.ValidIntervals != 1 {
			t.Fatalf("wrong independent delta: %+v", s)
		}
	}
	if strings.Contains(string(redacted.TerminalText(0, true)), safe) || !strings.Contains(string(named.TerminalText(0, true)), `series#1 ("`+safe+`")`) {
		t.Fatal("validated receiver visibility must be text opt-in only")
	}
	for _, output := range [][]byte{redacted.TerminalText(0, true), named.TerminalText(0, true), inspectOverviewJSON(t, redacted), inspectOverviewJSON(t, named)} {
		for _, private := range []string{unsafe, transport, route, "fixture-instance"} {
			if bytes.Contains(output, []byte(private)) {
				t.Fatalf("leaked %q", private)
			}
		}
	}
	if got := inspectOverviewJSON(t, named); bytes.Contains(got, []byte(safe)) || !bytes.Equal(got, inspectOverviewJSON(t, redacted)) {
		t.Fatal("text opt-in changed logs JSON")
	}
}

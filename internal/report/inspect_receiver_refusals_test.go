package report

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/mvaldes14/otel-lens/internal/metrics"
	"github.com/mvaldes14/otel-lens/internal/rules"
	dto "github.com/prometheus/client_model/go"
	"google.golang.org/protobuf/proto"
)

const (
	refusedPoints = "otelcol_receiver_refused_metric_points"
	refusedSpans  = "otelcol_receiver_refused_spans"
)

func receiverFixturePair(t *testing.T, signal, release, phase string) metrics.Result {
	t.Helper()
	return counterFixturePair(t, "receiver-refusals", signal, release, phase)
}

func refusalRule(t *testing.T, report InspectOverview, signal string) inspectCounterRule {
	t.Helper()
	for _, rule := range report.ReceiverRefusalRules {
		if rule.ID == "RUN004" && rule.Signal == signal {
			return rule
		}
	}
	t.Fatalf("missing RUN004 [%s]", signal)
	return inspectCounterRule{}
}

func TestInspectPinnedReceiverRefusals(t *testing.T) {
	for _, tc := range []struct{ signal, family, unit string }{
		{"metrics", refusedPoints, "metric_points"}, {"traces", refusedSpans, "spans"},
	} {
		for _, release := range []string{"0.144.0", "0.166.0"} {
			for _, phase := range []string{"idle", "healthy", "failed"} {
				t.Run(tc.signal+"/"+release+"/"+phase, func(t *testing.T) {
					data := receiverFixturePair(t, tc.signal, release, phase)
					r := NewInspectOverview(data, failureCadence, "", false)
					want, delta := rules.Unknown, float64(0)
					switch phase {
					case "healthy":
						want = rules.Pass
					case "failed":
						want, delta = rules.Finding, 92
					}
					if len(r.ReceiverRefusalRules) != 2 || r.Rule.Outcome != rules.Unknown || len(r.QueuePressureBySignal) != 0 ||
						r.Inspect.MeetsThreshold("warning") || r.MeetsThreshold("warning") != (want == rules.Finding) || r.MeetsThreshold("critical") {
						t.Fatal("unexpected gate or receiver evidence leaked into queue or legacy rules")
					}
					for _, other := range slices.Concat(r.CounterRules, r.ExporterFailureRules, r.ReceiverRefusalRules) {
						if other.ID == "RUN004" && other.Signal == tc.signal {
							continue
						}
						if other.Outcome != rules.Unknown || len(other.Series) != 0 {
							t.Fatalf("receiver evidence leaked into another rule or signal: %+v", other)
						}
					}
					rule := refusalRule(t, r, tc.signal)
					if rule.Outcome != want || rule.Scope != "receiver" || rule.Metric != tc.family || rule.Units != tc.unit ||
						(rule.Severity == "warning") != (want == rules.Finding) {
						t.Fatalf("want %s, got %+v", want, rule)
					}
					text := string(r.TerminalText(0, true))
					if want == rules.Unknown {
						if len(rule.Series) != 0 || !slices.Contains(rule.Gaps, "missing_counter_family") ||
							!strings.Contains(string(r.TerminalText(80, true)), "Receiver refusals ["+tc.signal+"] (RUN004): unknown; missing counter family") {
							t.Fatalf("missing family reported as observed: %+v", rule)
						}
						return
					}
					if len(rule.Series) != 1 {
						t.Fatalf("want one series, got %+v", rule)
					}
					s := rule.Series[0]
					if s.Component != "receiver#1" || s.Label != "series#1" || s.ValidIntervals != 1 || s.Outcome != want || len(s.Gaps)+len(rule.Gaps) != 0 {
						t.Fatalf("wrong receiver attribution or coverage: %+v", rule)
					}
					if d := s.Evidence; d == nil || d.Delta != delta || !d.From.Equal(data.Samples[0].CapturedAt) || !d.Through.Equal(data.Samples[1].CapturedAt) {
						t.Fatalf("want delta %g over exact interval: %+v", delta, d)
					}
					unit := strings.ReplaceAll(tc.unit, "_", " ")
					if want == rules.Finding {
						for _, expected := range []string{"Receiver refusals [" + tc.signal + "]: receiver#1 series#1 (rule-local) (RUN004)", "92 " + unit + " refused", "Next: Check receiver errors"} {
							if !strings.Contains(text, expected) {
								t.Fatalf("missing %q in:\n%s", expected, text)
							}
						}
					} else if !strings.Contains(string(r.TerminalText(80, true)), "observed zero change in "+unit) {
						t.Fatalf("observed zero omitted from text:\n%s", text)
					}
				})
			}
		}
	}
}

func TestInspectReceiverRefusalGaps(t *testing.T) {
	for _, tc := range []struct{ signal, family string }{{"metrics", refusedPoints}, {"traces", refusedSpans}} {
		set := func(f *dto.MetricFamily, name, value string) { setRefusalLabel(f.Metric[0], name, value) }
		remove := func(f *dto.MetricFamily, name string) {
			m := f.Metric[0]
			m.Label = slices.DeleteFunc(m.Label, func(l *dto.LabelPair) bool { return l.GetName() == name })
		}
		for _, test := range []struct {
			name, gap string
			mutate    func(*metrics.Sample, *dto.MetricFamily)
		}{
			{"missing family", "missing_counter_family", func(s *metrics.Sample, _ *dto.MetricFamily) { delete(s.Families, tc.family) }},
			{"duplicate series", "ambiguous_counter_series", func(_ *metrics.Sample, f *dto.MetricFamily) { f.Metric = append(f.Metric, proto.CloneOf(f.Metric[0])) }},
			{"alias collision", "ambiguous_counter_aliases", func(s *metrics.Sample, f *dto.MetricFamily) {
				alias := proto.CloneOf(f)
				alias.Name = proto.String(tc.family + "_total")
				s.Families[alias.GetName()] = alias
			}},
			{"spelling changed", "counter_spelling_changed", func(s *metrics.Sample, f *dto.MetricFamily) {
				f.Name = proto.String(tc.family + "_total")
				s.Families[f.GetName()] = f
				delete(s.Families, tc.family)
			}},
			{"undeclared type", "incompatible_counter_type_or_unit", func(_ *metrics.Sample, f *dto.MetricFamily) { f.Type = nil }},
			{"wrong type", "incompatible_counter_type_or_unit", func(_ *metrics.Sample, f *dto.MetricFamily) { f.Type = dto.MetricType_GAUGE.Enum() }},
			{"wrong unit", "incompatible_counter_type_or_unit", func(_ *metrics.Sample, f *dto.MetricFamily) { f.Unit = proto.String("requests") }},
			{"wrong HELP", "incompatible_counter_type_or_unit", func(_ *metrics.Sample, f *dto.MetricFamily) {
				f.Help = proto.String("Number of failed receives. [Alpha]")
			}},
			{"wrong signal", "incompatible_counter_labels", func(_ *metrics.Sample, f *dto.MetricFamily) { set(f, "data_type", "logs") }},
			{"empty signal", "incompatible_counter_labels", func(_ *metrics.Sample, f *dto.MetricFamily) { set(f, "otel_signal", "") }},
			{"contradictory signal", "incompatible_counter_labels", func(_ *metrics.Sample, f *dto.MetricFamily) {
				set(f, "data_type", tc.signal)
				set(f, "otel_signal", "logs")
			}},
			{"missing receiver", "incompatible_counter_labels", func(_ *metrics.Sample, f *dto.MetricFamily) { remove(f, "receiver") }},
			{"bad receiver", "incompatible_counter_labels", func(_ *metrics.Sample, f *dto.MetricFamily) { set(f, "receiver", "otlp/") }},
			{"conflicting role", "incompatible_counter_labels", func(_ *metrics.Sample, f *dto.MetricFamily) { set(f, "exporter", "otlphttp/wrong-role") }},
			{"missing transport", "incompatible_counter_labels", func(_ *metrics.Sample, f *dto.MetricFamily) { remove(f, "transport") }},
			{"bad transport", "incompatible_counter_labels", func(_ *metrics.Sample, f *dto.MetricFamily) { set(f, "transport", "http://private") }},
			{"transport changed", "missing_counter_series", func(_ *metrics.Sample, f *dto.MetricFamily) { set(f, "transport", "grpc") }},
			{"receiver changed", "missing_counter_series", func(_ *metrics.Sample, f *dto.MetricFamily) { set(f, "receiver", "otlp/other") }},
			{"reset", "counter_reset", func(_ *metrics.Sample, f *dto.MetricFamily) { f.Metric[0].Counter.Value = proto.Float64(1) }},
			{"source changed", "mapping_conflicting", func(s *metrics.Sample, _ *dto.MetricFamily) {
				set(s.Families["target_info"], "service_instance_id", "other-source")
			}},
			{"skipped slot", "discontinuous_counter_samples", func(s *metrics.Sample, _ *dto.MetricFamily) {
				s.Slot = s.Slot.Add(failureCadence)
				s.CapturedAt = s.CapturedAt.Add(failureCadence)
			}},
		} {
			t.Run(tc.signal+"/"+test.name, func(t *testing.T) {
				data := receiverFixturePair(t, tc.signal, "0.166.0", "failed")
				s := &data.Samples[1]
				test.mutate(s, s.Families[tc.family])
				r := NewInspectOverview(data, failureCadence, "", false)
				c := refusalRule(t, r, tc.signal)
				foundGap := slices.Contains(c.Gaps, test.gap)
				for _, s := range c.Series {
					foundGap = foundGap || slices.Contains(s.Gaps, test.gap)
					if s.Outcome != rules.Unknown || s.ValidIntervals != 0 || s.Evidence != nil {
						t.Fatalf("invalid interval produced evidence: %+v", s)
					}
				}
				if c.Outcome != rules.Unknown || r.MeetsThreshold("warning") || !foundGap {
					t.Fatalf("want unknown with %s: %+v", test.gap, c)
				}
			})
		}
	}
}

func TestInspectReceiverRefusalsRecoverAfterRestart(t *testing.T) {
	data := receiverFixturePair(t, "metrics", "0.166.0", "failed")
	const uptime = "otelcol_process_uptime"
	for i, s := range overviewFixturePair(t, "0.166.0", "healthy").Samples {
		data.Samples[i].Families[uptime] = s.Families[uptime]
		data.Samples[i].Families[uptime].Metric[0].Counter.Value = proto.Float64(float64(30 - 29*i))
	}
	r := NewInspectOverview(data, failureCadence, "", false)
	c := refusalRule(t, r, "metrics")
	if c.Outcome != rules.Unknown || r.MeetsThreshold("warning") || len(c.Series) != 1 ||
		c.Series[0].Evidence != nil || !slices.Contains(c.Series[0].Gaps, "process_restart_observed") {
		t.Fatalf("observed restart did not break interval: %+v", c)
	}
	last := data.Samples[1]
	last.Slot = last.Slot.Add(failureCadence)
	last.CapturedAt = last.CapturedAt.Add(failureCadence)
	last.Families = maps.Clone(last.Families)
	for name, value := range map[string]float64{uptime: 6, refusedPoints: 130} {
		last.Families[name] = proto.CloneOf(last.Families[name])
		last.Families[name].Metric[0].Counter.Value = proto.Float64(value)
	}
	data.Samples = append(data.Samples, last)
	r = NewInspectOverview(data, failureCadence, "", false)
	c = refusalRule(t, r, "metrics")
	if c.Outcome != rules.Finding || !r.MeetsThreshold("warning") || len(c.Series) != 1 || c.Series[0].ValidIntervals != 1 {
		t.Fatalf("finding did not recover on next usable interval: %+v", c)
	}
	if d := c.Series[0].Evidence; d == nil || d.Delta != 5 || !d.From.Equal(data.Samples[1].CapturedAt) || !d.Through.Equal(last.CapturedAt) {
		t.Fatalf("finding bridged restart or used wrong interval: %+v", d)
	}
}

func TestInspectReceiverRefusalIdentityAndRedaction(t *testing.T) {
	data := receiverFixturePair(t, "metrics", "0.166.0", "failed")
	traces := receiverFixturePair(t, "traces", "0.166.0", "failed")
	const safeID, unsafeID, pipeline, route = "custom_ingest/PrivateReceiver", "Custom_type/private:name", "PrivatePipeline", "private-transport"
	for i, s := range data.Samples {
		delete(s.Families, "target_info") // no release or instance metadata required
		f := s.Families[refusedPoints]
		m := f.Metric[0]
		setRefusalLabel(m, "receiver", safeID)
		setRefusalLabel(m, "transport", "") // helper can emit an explicitly empty attribute
		setRefusalLabel(m, "pipeline", pipeline)
		setRefusalLabel(m, "data_type", "metrics")
		setRefusalLabel(m, "otel_signal", "metrics")
		otherTransport := proto.CloneOf(m)
		setRefusalLabel(otherTransport, "transport", route)
		otherTransport.Counter.Value = proto.Float64(float64(12 + 7*i))
		otherReceiver := proto.CloneOf(m)
		setRefusalLabel(otherReceiver, "receiver", unsafeID)
		setRefusalLabel(otherReceiver, "transport", "grpc")
		otherReceiver.Counter.Value = proto.Float64(float64(3 * i))
		f.Metric = append(f.Metric, otherTransport, otherReceiver)
		span := traces.Samples[i].Families[refusedSpans]
		setRefusalLabel(span.Metric[0], "receiver", safeID)
		setRefusalLabel(span.Metric[0], "transport", "grpc")
		s.Families[refusedSpans] = span
	}
	redacted := NewInspectOverview(data, failureCadence, "99.9.9", false)
	named := NewInspectOverview(data, failureCadence, "99.9.9", true)
	for _, tc := range []struct {
		signal     string
		deltas     []float64
		components []string
	}{
		{"metrics", []float64{3, 92, 7}, []string{"receiver#1", "receiver#2", "receiver#2"}},
		{"traces", []float64{92}, []string{"receiver#1"}},
	} {
		c := refusalRule(t, named, tc.signal)
		if c.Outcome != rules.Finding || len(c.Series) != len(tc.deltas) {
			t.Fatalf("receiver/transport series were merged or lost: %+v", c)
		}
		for i, s := range c.Series {
			if s.Component != tc.components[i] || s.Evidence == nil || s.Evidence.Delta != tc.deltas[i] {
				t.Fatalf("wrong independent series: %+v", s)
			}
		}
	}
	if !bytes.Contains(named.TerminalText(0, true), []byte(safeID)) || bytes.Contains(redacted.TerminalText(0, true), []byte(safeID)) {
		t.Fatal("receiver name must be visible only with opt-in text")
	}
	for _, output := range [][]byte{redacted.TerminalText(0, true), named.TerminalText(0, true), inspectOverviewJSON(t, redacted), inspectOverviewJSON(t, named)} {
		for _, private := range []string{unsafeID, pipeline, route, "fixture-instance", "grpc"} {
			if bytes.Contains(output, []byte(private)) {
				t.Fatalf("revealed unapproved label %q", private)
			}
		}
	}
	if got, want := inspectOverviewJSON(t, named), inspectOverviewJSON(t, redacted); !bytes.Equal(got, want) || bytes.Contains(got, []byte(safeID)) {
		t.Fatal("text opt-in changed JSON or exposed receiver ID")
	}
}

func TestReceiverRefusalJSONIsAdditive(t *testing.T) {
	data := overviewFixtureResult(t)
	exporters := exporterFailurePair(t, "metrics", "0.166.0", "failed")
	receivers := receiverFixturePair(t, "traces", "0.166.0", "failed")
	for i, s := range data.Samples {
		for name, f := range exporters.Samples[i].Families {
			if name != "target_info" {
				s.Families[name] = f
			}
		}
	}
	before := NewInspectOverview(data, failureCadence, "", false)
	legacy := NewRuntimeDiagnose(Audit{}, data, failureCadence, "")
	for i, s := range data.Samples {
		s.Families[refusedSpans] = receivers.Samples[i].Families[refusedSpans]
	}
	after := NewInspectOverview(data, failureCadence, "", false)
	if refusalRule(t, after, "traces").Outcome != rules.Finding {
		t.Fatal("non-log receiver finding lost with other observations present")
	}
	fields := func(r InspectOverview) map[string]json.RawMessage {
		var f map[string]json.RawMessage
		if err := json.Unmarshal(inspectOverviewJSON(t, r), &f); err != nil {
			t.Fatal(err)
		}
		delete(f, "receiver_refusal_rules")
		return f
	}
	if !maps.EqualFunc(fields(before), fields(after), func(a, b json.RawMessage) bool { return bytes.Equal(a, b) }) {
		t.Fatal("non-log receiver evidence changed an existing inspect JSON field")
	}
	diagnose := NewRuntimeDiagnose(Audit{}, data, failureCadence, "")
	want, err := legacy.JSON()
	if err != nil {
		t.Fatal(err)
	}
	got, err := diagnose.JSON()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(want, got) || !bytes.Equal(legacy.Text(), diagnose.Text()) || legacy.MeetsThreshold("warning") != diagnose.MeetsThreshold("warning") {
		t.Fatal("receiver finding changed diagnose/MIX001")
	}
}

func inspectOverviewJSON(t *testing.T, r InspectOverview) []byte {
	t.Helper()
	b, err := r.JSON()
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func setRefusalLabel(m *dto.Metric, name, value string) {
	for _, l := range m.Label {
		if l.GetName() == name {
			l.Value = proto.String(value)
			return
		}
	}
	m.Label = append(m.Label, &dto.LabelPair{Name: proto.String(name), Value: proto.String(value)})
}

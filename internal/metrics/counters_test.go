package metrics

import (
	"math"
	"slices"
	"testing"

	dto "github.com/prometheus/client_model/go"
	"google.golang.org/protobuf/proto"
)

func TestCounterNormalizationGaps(t *testing.T) {
	for i, p := range counterProfiles {
		t.Run(string(p.kind), func(t *testing.T) {
			for _, tc := range []struct {
				name, gap string
				change    func(map[string]*dto.MetricFamily, string)
			}{
				{"missing", "missing_counter_family", func(f map[string]*dto.MetricFamily, n string) { delete(f, n) }},
				{"wrong type", "incompatible_counter_type_or_unit", func(f map[string]*dto.MetricFamily, n string) { f[n].Type = dto.MetricType_GAUGE.Enum() }},
				{"wrong units", "incompatible_counter_type_or_unit", func(f map[string]*dto.MetricFamily, n string) { f[n].Help = proto.String("Bytes") }},
				{"conflicting aliases", "ambiguous_counter_aliases", func(f map[string]*dto.MetricFamily, n string) {
					alias := proto.CloneOf(f[n])
					alias.Name = proto.String(n + "_total")
					f[n+"_total"] = alias
				}},
				{"mismatched family name", "incompatible_counter_type_or_unit", func(f map[string]*dto.MetricFamily, n string) {
					f[n].Name = proto.String(n + "_total")
				}},
				{"duplicate series", "ambiguous_counter_series", func(f map[string]*dto.MetricFamily, n string) {
					f[n].Metric = append(f[n].Metric, f[n].Metric[0])
				}},
				{"nonfinite", "incompatible_counter_sample", func(f map[string]*dto.MetricFamily, n string) {
					f[n].Metric[0].Counter.Value = proto.Float64(math.Inf(1))
				}},
				{"inexact", "incompatible_counter_sample", func(f map[string]*dto.MetricFamily, n string) {
					f[n].Metric[0].Counter.Value = proto.Float64(1 << 53)
				}},
			} {
				t.Run(tc.name, func(t *testing.T) {
					f := fixtureQueue(t)
					tc.change(f, p.name)
					d := NormalizeCountersWithQueues(NormalizeQueues([]Sample{{Families: f}}, ""))[i]
					if len(d.Frames) != 1 || len(d.Frames[0].Series) != 0 || !slices.Contains(d.Frames[0].Gaps, tc.gap) {
						t.Fatalf("want unknown %s: %+v", tc.gap, d)
					}
				})
			}
		})
	}
}

func TestCounterNormalizationAcceptsLiveAliasesAndExtraIdentity(t *testing.T) {
	for i, p := range counterProfiles {
		t.Run(string(p.kind), func(t *testing.T) {
			f := fixtureQueue(t)
			family := f[p.name]
			family.Name = proto.String(p.name + "_total")
			f[p.name+"_total"] = family
			delete(f, p.name)
			setTargetLabel(Sample{Families: f}, "service_version", "dev")
			for _, metric := range family.Metric {
				metric.Label = append(metric.Label, &dto.LabelPair{Name: proto.String("resource"), Value: proto.String("redacted-test" + string(rune('0'+i)))})
			}
			data := NormalizeCountersWithQueues(NormalizeQueues([]Sample{{Families: f}}, ""))[i]
			if len(data.Frames) != 1 || len(data.Frames[0].Series) != 1 || len(data.Frames[0].Gaps) != 0 {
				t.Fatalf("live alias should map by typed semantic evidence: %+v", data)
			}
		})
	}
}

func TestCounterNormalizationRetainsErrorAndEndpointIdentity(t *testing.T) {
	a, b := fixtureQueue(t), fixtureQueue(t)
	const name = "otelcol_exporter_send_failed_log_records"
	for _, label := range b[name].Metric[0].Label {
		if label.GetName() == "server_address" {
			label.Value = proto.String("different-backend")
		}
	}
	data := NormalizeCountersWithQueues(NormalizeQueues([]Sample{{Families: a}, {Families: b}}, ""))
	first, second := data[1].Frames[0].Series, data[1].Frames[1].Series
	if len(first) != 1 || len(second) != 1 {
		t.Fatal("expected one verified send-failure series in each sample")
	}
	for id := range first {
		if _, joined := second[id]; joined {
			t.Fatal("changed endpoint joined across scrapes")
		}
	}
}

func TestReceiverRefusalDoesNotRequireExporterIdentity(t *testing.T) {
	f := fixtureQueue(t)
	const family = "otelcol_receiver_refused_log_records"
	if len(f[family].Metric) != 1 || labelValue(f[family].Metric[0], "exporter") != "" {
		t.Fatal("expected the pinned OTLP/HTTP receiver fixture without an exporter label")
	}
	data := NormalizeCountersWithQueues(NormalizeQueues([]Sample{{Families: f}}, ""))[2]
	if data.Kind != ReceiverRefusals || len(data.Frames) != 1 || len(data.Frames[0].Series) != 1 || len(data.Frames[0].Gaps) != 0 {
		t.Fatal("receiver-only identity was rejected")
	}
}

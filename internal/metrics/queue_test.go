package metrics

import (
	"os"
	"strings"
	"testing"

	dto "github.com/prometheus/client_model/go"
	"google.golang.org/protobuf/proto"
)

func fixtureQueue(t *testing.T) map[string]*dto.MetricFamily {
	t.Helper()
	body, err := os.ReadFile("../../testdata/runtime/snapshots/contrib-0.166.0/failed-2.prom")
	if err != nil {
		t.Fatal(err)
	}
	families, status := parse(body)
	if status != "" {
		t.Fatalf("parse status: %s", status)
	}
	return families
}

func TestQueueMappingGaps(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(map[string]*dto.MetricFamily)
		gap  string
	}{
		{"missing capacity", func(f map[string]*dto.MetricFamily) { delete(f, QueueCapacityFamily) }, "missing_queue_pair"},
		{"empty capacity family", func(f map[string]*dto.MetricFamily) { f[QueueCapacityFamily].Metric = nil }, "missing_queue_pair"},
		{"nil size metric", func(f map[string]*dto.MetricFamily) { f[QueueSizeFamily].Metric[0] = nil }, "ambiguous_queue_pair"},
		{"incompatible units", func(f map[string]*dto.MetricFamily) { f[QueueCapacityFamily].Help = proto.String("Capacity in bytes") }, "incompatible_queue_type_or_unit"},
		{"wrong type", func(f map[string]*dto.MetricFamily) { f[QueueSizeFamily].Type = dto.MetricType_COUNTER.Enum() }, "incompatible_queue_type_or_unit"},
		{"zero capacity", func(f map[string]*dto.MetricFamily) { f[QueueCapacityFamily].Metric[0].Gauge.Value = proto.Float64(0) }, "invalid_queue_values"},
		{"source timestamp", func(f map[string]*dto.MetricFamily) { f[QueueSizeFamily].Metric[0].TimestampMs = proto.Int64(1) }, "incompatible_queue_sample"},
		{"competing queue identity", func(f map[string]*dto.MetricFamily) {
			family := f[QueueSizeFamily]
			m := proto.Clone(family.Metric[0]).(*dto.Metric)
			m.Label = append(m.Label, &dto.LabelPair{Name: proto.String("replica"), Value: proto.String("hidden")})
			family.Metric = append(family.Metric, m)
		}, "ambiguous_queue_pair"},
		{"competing series missing exporter", func(f map[string]*dto.MetricFamily) {
			family := f[QueueSizeFamily]
			m := proto.Clone(family.Metric[0]).(*dto.Metric)
			m.Label = []*dto.LabelPair{{Name: proto.String("data_type"), Value: proto.String("logs")}}
			family.Metric = append(family.Metric, m)
		}, "ambiguous_queue_pair"},
		{"additional identity label", func(f map[string]*dto.MetricFamily) {
			m := f[QueueSizeFamily].Metric[0]
			m.Label = append(m.Label, &dto.LabelPair{Name: proto.String("replica"), Value: proto.String("hidden")})
		}, "incompatible_queue_labels"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := fixtureQueue(t)
			tc.edit(f)
			mapped := NormalizeQueues([]Sample{{Families: f}}, "")
			if mapped.Gap != "" || len(mapped.Frames) != 1 || mapped.Frames[0].Queues["otlphttp/fixture"].Gap != tc.gap {
				t.Fatalf("missing gap %s: %+v", tc.gap, mapped)
			}
		})
	}
}

func TestQueueMappingVersionProvenance(t *testing.T) {
	for _, tc := range []struct {
		name, claim, gap string
		modify           func([]Sample)
	}{
		{"no claim", "", "", nil},
		{"corroborating claim", "v0.166.0", "", nil},
		{"conflicting claim", "0.144.0", "version_claim_conflict", nil},
		{"claim is not metadata", "0.166.0", "mapping_missing", func(s []Sample) {
			for _, sample := range s {
				delete(sample.Families, "target_info")
			}
		}},
		{"unknown version", "", "mapping_unsupported", func(s []Sample) {
			setTargetLabel(s[0], "service_version", "dev")
		}},
		{"version changed", "", "mapping_conflicting", func(s []Sample) {
			setTargetLabel(s[0], "service_version", "0.144.0")
		}},
		{"instance changed", "", "mapping_conflicting", func(s []Sample) {
			setTargetLabel(s[0], "service_instance_id", "replacement")
		}},
		{"nil target metric", "", "mapping_ambiguous", func(s []Sample) {
			s[0].Families["target_info"].Metric[0] = nil
		}},
		{"ambiguous endpoint", "", "mapping_ambiguous", func(s []Sample) {
			f := s[0].Families["target_info"]
			f.Metric = append(f.Metric, f.Metric[0])
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := []Sample{{Families: fixtureQueue(t)}, {Families: fixtureQueue(t)}}
			if tc.modify != nil {
				tc.modify(s)
			}
			r := NormalizeQueues(s, tc.claim)
			if r.Gap != tc.gap || (tc.gap != "" && len(r.Frames) != 0) {
				t.Fatalf("want gap %q: %+v", tc.gap, r)
			}
			if want, found := strings.CutPrefix(tc.gap, "mapping_"); found {
				claimStatus := "absent"
				if tc.claim != "" {
					claimStatus = "unverified"
				}
				wantSource := RuntimeSource{Metadata: want, Claim: claimStatus}
				if r.Source != wantSource {
					t.Fatalf("invalid source must not advertise a release: got %+v, want %+v", r.Source, wantSource)
				}
			}
		})
	}
}

func setTargetLabel(s Sample, name, value string) {
	for _, l := range s.Families["target_info"].Metric[0].Label {
		if l.GetName() == name {
			l.Value = proto.String(value)
		}
	}
}

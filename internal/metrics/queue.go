package metrics

import (
	"math"
	"strings"
	"time"

	dto "github.com/prometheus/client_model/go"
)

const (
	QueueSizeFamily     = "otelcol_exporter_queue_size"
	QueueCapacityFamily = "otelcol_exporter_queue_capacity"
	queueSizeHelp       = "Current size of the retry queue (in batches). [Alpha]"
	queueCapacityHelp   = "Fixed capacity of the retry queue (in batches). [Alpha]"
)

// RuntimeSource contains only allowlisted display values. Metadata is observed,
// not attested, and a command-line claim never enables a mapping.
type RuntimeSource struct {
	Distribution string `json:"distribution,omitempty"`
	Release      string `json:"release,omitempty"`
	Metadata     string `json:"metadata"`
	Claim        string `json:"claim"`
}

type QueueData struct {
	Source RuntimeSource
	Frames []QueueFrame
	Gap    string
}

type QueueFrame struct {
	Slot, CapturedAt time.Time
	Queues           map[string]QueuePoint // raw exporter identity; never render
	Gap              string
}

type QueuePoint struct {
	Size, Capacity float64
	Gap            string
}

// NormalizeQueues accepts only the behavioral profiles captured by DO-959.
// The matching gauge pair has a common queue unit, but telemetry does not
// establish the configured queue sizer. No queue value implies pipeline identity.
func NormalizeQueues(samples []Sample, claim string) QueueData {
	source, gap := selectRuntimeSource(samples, claim)
	out := QueueData{Source: source, Gap: gap}
	if gap != "" {
		return out
	}
	for _, sample := range samples {
		frame := QueueFrame{Slot: sample.Slot, CapturedAt: sample.CapturedAt}
		if sample.Families["target_info"] == nil {
			frame.Gap = "mapping_missing"
		} else {
			frame.Queues, frame.Gap = readQueues(sample.Families, source.Release)
		}
		out.Frames = append(out.Frames, frame)
	}
	return out
}

func selectRuntimeSource(samples []Sample, claim string) (RuntimeSource, string) {
	source := RuntimeSource{Metadata: "missing", Claim: "absent"}
	if claim != "" {
		source.Claim = "unverified"
	}
	var observed queueTarget
	for _, sample := range samples {
		target, issue := readQueueTarget(sample.Families["target_info"])
		switch {
		case issue == "missing":
			continue
		case issue != "":
			source.Metadata = issue
			return source, "mapping_" + issue
		case observed != (queueTarget{}) && observed != target:
			source.Metadata = "conflicting"
			return source, "mapping_conflicting"
		}
		observed = target
	}
	if observed == (queueTarget{}) {
		return source, "mapping_missing"
	}
	source.Distribution = "opentelemetry-collector-contrib"
	source.Release = observed.release
	source.Metadata = "observed_target_info"
	if claim != "" {
		if strings.TrimPrefix(claim, "v") != observed.release {
			source.Claim = "conflicting"
			return source, "version_claim_conflict"
		}
		source.Claim = "matches_observed"
	}
	return source, ""
}

type queueTarget struct{ release, instance string }

func readQueueTarget(f *dto.MetricFamily) (queueTarget, string) {
	if f == nil {
		return queueTarget{}, "missing"
	}
	if f.GetType() != dto.MetricType_GAUGE || len(f.Metric) != 1 {
		return queueTarget{}, "ambiguous"
	}
	m := f.Metric[0]
	name, release, instance := labelValue(m, "service_name"), labelValue(m, "service_version"), labelValue(m, "service_instance_id")
	if instance == "" || m.GetGauge() == nil || m.GetGauge().GetValue() != 1 || m.TimestampMs != nil {
		return queueTarget{}, "ambiguous"
	}
	if name != "otelcol-contrib" || (release != "0.144.0" && release != "0.166.0") {
		return queueTarget{}, "unsupported"
	}
	return queueTarget{release, instance}, ""
}

type queueObservation struct {
	value float64
	gap   string
}

func readQueues(families map[string]*dto.MetricFamily, release string) (map[string]QueuePoint, string) {
	size, unboundSize, unknownSizeID := readQueueGauge(families[QueueSizeFamily], release, queueSizeHelp)
	capacity, unboundCapacity, unknownCapacityID := readQueueGauge(families[QueueCapacityFamily], release, queueCapacityHelp)
	result := make(map[string]QueuePoint)
	for id := range size {
		result[id] = QueuePoint{}
	}
	for id := range capacity {
		result[id] = QueuePoint{}
	}
	for id := range result {
		s, sOK := size[id]
		c, cOK := capacity[id]
		p := QueuePoint{}
		switch {
		case unknownSizeID || unknownCapacityID:
			p.Gap = "ambiguous_queue_pair"
		case s.gap != "":
			p.Gap = s.gap
		case c.gap != "":
			p.Gap = c.gap
		case !sOK || !cOK:
			p.Gap = "missing_queue_pair"
		case c.value <= 0 || s.value < 0 || s.value > c.value:
			p.Gap = "invalid_queue_values"
		default:
			p.Size, p.Capacity = s.value, c.value
		}
		result[id] = p
	}
	switch {
	case unboundSize || unboundCapacity:
		return result, "unattributed_queue_series"
	case len(result) == 0:
		return result, "missing_queue_pair"
	default:
		return result, ""
	}
}

func readQueueGauge(f *dto.MetricFamily, release, help string) (map[string]queueObservation, bool, bool) {
	out := make(map[string]queueObservation)
	if f == nil {
		return out, false, false
	}
	var unbound, unknownID bool
	for _, m := range f.Metric {
		id := labelValue(m, "exporter")
		signal := labelValue(m, "data_type")
		typ, suffix, named := strings.Cut(id, "/")
		if typ != "otlphttp" || (named && suffix == "") || signal != "logs" {
			unbound = true
			// Without an exporter ID, this could be a competing logs series
			// for any otherwise joinable exporter on the endpoint.
			if id == "" && (signal == "logs" || signal == "") {
				unknownID = true
			}
			if typ == "otlphttp" && signal == "" {
				out[id] = queueObservation{gap: "ambiguous_queue_pair"}
			}
			continue
		}
		if _, exists := out[id]; exists {
			out[id] = queueObservation{gap: "ambiguous_queue_pair"}
			continue
		}
		switch {
		case !matchesQueueLabels(m, release):
			out[id] = queueObservation{gap: "incompatible_queue_labels"}
		case f.GetType() != dto.MetricType_GAUGE || m.GetGauge() == nil || f.GetHelp() != help:
			out[id] = queueObservation{gap: "incompatible_queue_type_or_unit"}
		case m.GetGauge().Value == nil || m.TimestampMs != nil:
			out[id] = queueObservation{gap: "incompatible_queue_sample"}
		default:
			value := m.GetGauge().GetValue()
			if math.IsNaN(value) || math.IsInf(value, 0) {
				out[id] = queueObservation{gap: "invalid_queue_values"}
			} else {
				out[id] = queueObservation{value: value}
			}
		}
	}
	return out, unbound, unknownID
}

func matchesQueueLabels(m *dto.Metric, release string) bool {
	if release == "0.166.0" {
		return len(m.Label) == 2
	}
	if len(m.Label) != 5 {
		return false
	}
	found := 0
	for _, l := range m.Label {
		switch l.GetName() {
		case "otel_scope_name":
			if l.GetValue() == "go.opentelemetry.io/collector/exporter/exporterhelper" {
				found++
			}
		case "otel_scope_schema_url", "otel_scope_version":
			if l.GetValue() == "" {
				found++
			}
		}
	}
	return found == 3
}

func labelValue(m *dto.Metric, name string) string {
	for _, l := range m.GetLabel() {
		if l.GetName() == name {
			return l.GetValue()
		}
	}
	return ""
}

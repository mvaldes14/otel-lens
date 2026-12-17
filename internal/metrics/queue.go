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
	Queues           map[string]QueuePoint // raw complete exporter identity; never render
	Gap              string
}

type QueuePoint struct {
	Size, Capacity float64
	Gap            string

	ExporterID string            `json:"-"`
	Signal     string            `json:"-"`
	Labels     map[string]string `json:"-"`
}

// NormalizeQueues matches known queue gauges by semantic HELP/type and complete
// label identity, not by a pinned distribution release or exact label profile.
func NormalizeQueues(samples []Sample, claim string) QueueData {
	source, gap := selectRuntimeSource(samples, claim)
	out := QueueData{Source: source, Gap: gap}
	if gap != "" {
		return out
	}
	for _, sample := range samples {
		frame := QueueFrame{Slot: sample.Slot, CapturedAt: sample.CapturedAt}
		frame.Queues, frame.Gap = readQueues(sample.Families)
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
		case observed.instance != "" && observed.instance != target.instance:
			source.Metadata = "conflicting_instances"
			return source, "mapping_conflicting"
		case observed.instance == "":
			observed = target
		}
	}
	if observed.instance == "" {
		return source, ""
	}
	source.Metadata = "observed_target_info"
	if observed.service == "otelcol-contrib" {
		source.Distribution = "opentelemetry-collector-contrib"
	}
	if observed.release != "" && observed.release != "dev" {
		source.Release = observed.release
	}
	if claim != "" {
		if observed.release != "" && observed.release != "dev" && strings.TrimPrefix(claim, "v") == observed.release {
			source.Claim = "matches_observed"
		} else {
			source.Claim = "unverified"
		}
	}
	return source, ""
}

type queueTarget struct{ service, release, instance string }

func readQueueTarget(f *dto.MetricFamily) (queueTarget, string) {
	if f == nil {
		return queueTarget{}, "missing"
	}
	if f.GetType() != dto.MetricType_GAUGE || len(f.Metric) != 1 {
		return queueTarget{}, "ambiguous"
	}
	m := f.Metric[0]
	instance := labelValue(m, "service_instance_id")
	if instance == "" || m.GetGauge() == nil || m.GetGauge().GetValue() != 1 || m.TimestampMs != nil {
		return queueTarget{}, "ambiguous"
	}
	return queueTarget{service: labelValue(m, "service_name"), release: labelValue(m, "service_version"), instance: instance}, ""
}

type queueObservation struct {
	value      float64
	gap        string
	exporterID string
	signal     string
	labels     map[string]string
}

func readQueues(families map[string]*dto.MetricFamily) (map[string]QueuePoint, string) {
	size, unboundSize, unknownSizeID := readQueueGauge(families[QueueSizeFamily], queueSizeHelp)
	capacity, unboundCapacity, unknownCapacityID := readQueueGauge(families[QueueCapacityFamily], queueCapacityHelp)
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
			p.ExporterID, p.Signal, p.Labels = s.exporterID, s.signal, s.labels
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

func readQueueGauge(f *dto.MetricFamily, help string) (map[string]queueObservation, bool, bool) {
	out := make(map[string]queueObservation)
	if f == nil {
		return out, false, false
	}
	var unbound, unknownID bool
	for _, m := range f.Metric {
		id, validIdentity := labelIdentity(m.GetLabel())
		exporter := labelValue(m, "exporter")
		signal := labelValue(m, "data_type")
		typ, suffix, named := strings.Cut(exporter, "/")
		knownExporter := typ == "otlphttp" || typ == "clickhouse"
		knownSignal := signal == "logs" || signal == "metrics" || signal == "traces"
		if !validIdentity || !knownExporter || (named && suffix == "") || !knownSignal {
			unbound = true
			if (exporter == "" || !knownExporter) && (signal == "" || knownSignal) {
				unknownID = true
			}
			continue
		}
		if _, exists := out[id]; exists {
			out[id] = queueObservation{gap: "ambiguous_queue_pair"}
			continue
		}
		switch {
		case f.GetType() != dto.MetricType_GAUGE || m.GetGauge() == nil || f.GetHelp() != help:
			out[id] = queueObservation{gap: "incompatible_queue_type_or_unit"}
		case m.GetGauge().Value == nil || m.TimestampMs != nil:
			out[id] = queueObservation{gap: "incompatible_queue_sample"}
		default:
			value := m.GetGauge().GetValue()
			if math.IsNaN(value) || math.IsInf(value, 0) {
				out[id] = queueObservation{gap: "invalid_queue_values"}
			} else {
				out[id] = queueObservation{value: value, exporterID: labelValue(m, "exporter"), signal: labelValue(m, "data_type"), labels: labelMap(m)}
			}
		}
	}
	return out, unbound, unknownID
}

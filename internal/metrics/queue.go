package metrics

import (
	"regexp"
	"slices"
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
	frames []overviewFrame
}

type QueueFrame struct {
	Slot, CapturedAt time.Time
	Queues           map[string]QueuePoint // raw complete exporter identity; never render
	Gap              string                // frame-level logs rule gap
	CaptureGap       string
	SourceBreak      string // breaks continuity before this sample
	groupGaps        map[string][]string
	observedSignals  map[string]bool
}

// ObservedSignal reports whether the queue input could be attributed to this
// signal at all, even if no compatible pair could be formed.
func (d QueueData) ObservedSignal(signal string) bool {
	return slices.ContainsFunc(d.Frames, func(f QueueFrame) bool { return f.observedSignals[signal] })
}

// PressureGap reports missing or unattributed evidence for a signal in this
// frame. Gaps on fully identified series are kept on their own QueuePoint.
func (f QueueFrame) PressureGap(signal string) string {
	if signal == "logs" {
		return f.Gap
	}
	if slices.Contains(f.groupGaps[signal], "unsupported_or_unattributed_series") {
		return "unattributed_queue_series"
	}
	if !f.observedSignals[signal] {
		return "missing_queue_pair"
	}
	return ""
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
	return normalizeQueueFrames(overviewFrames(samples), source, gap)
}

func normalizeQueueFrames(frames []overviewFrame, source RuntimeSource, gap string) QueueData {
	out := QueueData{Source: source, Gap: gap, frames: frames}
	for _, f := range frames {
		frame := readQueues(f.Families)
		frame.Slot, frame.CapturedAt = f.Slot, f.CapturedAt
		frame.SourceBreak, frame.CaptureGap = f.sourceBreak, f.gap
		out.Frames = append(out.Frames, frame)
	}
	return out
}

var runtimeRelease = regexp.MustCompile(`^[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}$`)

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
	if runtimeRelease.MatchString(observed.release) {
		source.Release = observed.release
	}
	if claim != "" {
		if runtimeRelease.MatchString(observed.release) && strings.TrimPrefix(claim, "v") == observed.release {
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

var queueSizeProfile = overviewFamily{[]string{QueueSizeFamily}, queueSizeHelp, dto.MetricType_GAUGE}
var queueCapacityProfile = overviewFamily{[]string{QueueCapacityFamily}, queueCapacityHelp, dto.MetricType_GAUGE}

func queueSignal(signal string) bool {
	return signal == "logs" || signal == "metrics" || signal == "traces"
}

func readQueues(families map[string]*dto.MetricFamily) QueueFrame {
	ambiguous := make(map[string]bool)
	size, sizeGap := readQueueGauge(families, queueSizeProfile, ambiguous)
	capacity, capacityGap := readQueueGauge(families, queueCapacityProfile, ambiguous)
	frame := QueueFrame{Queues: make(map[string]QueuePoint), groupGaps: make(map[string][]string), observedSignals: make(map[string]bool)}
	for _, signal := range []string{"logs", "metrics", "traces"} {
		if ambiguous[signal] {
			frame.observedSignals[signal] = true
		}
		for _, gap := range []string{sizeGap, capacityGap} {
			if gap != "" {
				frame.groupGaps[signal] = append(frame.groupGaps[signal], gap)
			}
		}
		if ambiguous[""] || ambiguous[signal] {
			frame.groupGaps[signal] = append(frame.groupGaps[signal], "unsupported_or_unattributed_series")
		}
	}
	for id := range size {
		frame.Queues[id] = QueuePoint{}
	}
	for id := range capacity {
		frame.Queues[id] = QueuePoint{}
	}
	for id := range frame.Queues {
		s, sOK := size[id]
		c, cOK := capacity[id]
		identity := s
		if !sOK {
			identity = c
		}
		p := QueuePoint{ExporterID: identity.exporterID, Signal: identity.signal, Labels: identity.labels}
		frame.observedSignals[p.Signal] = true
		switch {
		case ambiguous[""] || ambiguous[p.Signal]:
			p.Gap = "ambiguous_queue_pair"
		case s.gap != "":
			p.Gap = s.gap
		case c.gap != "":
			p.Gap = c.gap
		case !sOK || !cOK:
			p.Gap = "missing_queue_pair"
		case c.value <= 0 || s.value > c.value:
			p.Gap = "invalid_queue_values"
		default:
			p.Size, p.Capacity = s.value, c.value
		}
		frame.Queues[id] = p
	}
	switch {
	case ambiguous[""] || ambiguous["logs"]:
		frame.Gap = "unattributed_queue_series"
	case !frame.observedSignals["logs"]:
		frame.Gap = "missing_queue_pair"
	}
	return frame
}

func readQueueGauge(families map[string]*dto.MetricFamily, profile overviewFamily, ambiguous map[string]bool) (map[string]queueObservation, string) {
	out := make(map[string]queueObservation)
	_, familyGap := profile.resolve(families)
	for _, m := range families[profile.names[0]].GetMetric() {
		id, validIdentity := labelIdentity(m.GetLabel())
		exporter := labelValue(m, "exporter")
		signal := labelValue(m, "data_type")
		if !validIdentity || !validOverviewComponent(exporter) || !queueSignal(signal) {
			if !validIdentity || !queueSignal(signal) {
				ambiguous[""] = true
			} else if queueSignal(signal) {
				ambiguous[signal] = true
			}
			continue
		}
		row := queueObservation{exporterID: exporter, signal: signal, labels: labelMap(m)}
		v := overviewNumber(m, dto.MetricType_GAUGE)
		switch _, exists := out[id]; {
		case exists:
			row.gap = "ambiguous_queue_pair"
		case familyGap != "":
			row.gap = "incompatible_queue_type_or_unit"
		case m.GetGauge() == nil || m.GetGauge().Value == nil || m.TimestampMs != nil:
			row.gap = "incompatible_queue_sample"
		case v == nil:
			row.gap = "invalid_queue_values"
		case labelValue(m, "otel_signal") != "" && labelValue(m, "otel_signal") != signal:
			row.gap = "incompatible_queue_sample"
		default:
			row.value = *v
		}
		out[id] = row
	}
	return out, familyGap
}

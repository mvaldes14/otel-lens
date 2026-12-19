package metrics

import (
	"math"
	"strings"
	"time"

	dto "github.com/prometheus/client_model/go"
)

type CounterKind string

const (
	EnqueueFailures  CounterKind = "enqueue_failures"
	SendFailures     CounterKind = "send_failures"
	ReceiverRefusals CounterKind = "receiver_refusals"
)

var counterProfiles = [...]struct {
	kind CounterKind
	name string
	help string
}{
	{EnqueueFailures, "otelcol_exporter_enqueue_failed_log_records", "Number of log records failed to be added to the sending queue. [Alpha]"},
	{SendFailures, "otelcol_exporter_send_failed_log_records", "Number of log records in failed attempts to send to destination. [Alpha]"},
	{ReceiverRefusals, "otelcol_receiver_refused_log_records", "Number of log records that could not be pushed into the pipeline. [Alpha]"},
}

const detailedSendFailureHelp = "Number of log records in failed attempts to send to destination. At detailed telemetry level, includes attributes: error.type (semantic convention), error.permanent. [Alpha]"

type CounterData struct {
	Kind   CounterKind
	Family string // approved alias only; empty when mapping cannot be selected
	Frames []CounterFrame
	Gap    string
}

type CounterFrame struct {
	Slot, CapturedAt time.Time
	Series           map[string]float64           // raw complete identity; internal only
	ExporterIDs      map[string]string            `json:"-"`
	Labels           map[string]map[string]string `json:"-"`
	Gaps             []string
	SourceBreak      string
	CaptureGap       string
	Spelling         string
}

// NormalizeCounters maps only known log-record counter semantics, independently
// of the fixture release. Both canonical family spellings are supported; if
// both appear, neither is selected.
func NormalizeCounters(samples []Sample, claim string) []CounterData {
	_, gap := selectRuntimeSource(samples, claim)
	return normalizeCounterFrames(overviewFrames(samples), gap)
}

// NormalizeCountersWithQueues reuses the queue sample continuity and source policy.
func NormalizeCountersWithQueues(queues QueueData) []CounterData {
	return normalizeCounterFrames(queues.frames, queues.Gap)
}

func normalizeCounterFrames(samples []overviewFrame, gap string) []CounterData {
	out := make([]CounterData, 0, len(counterProfiles))
	for _, p := range counterProfiles {
		data := CounterData{Kind: p.kind, Gap: gap}
		if gap != "" {
			out = append(out, data)
			continue
		}
		canonical, total := p.name, p.name+"_total"
		data.Family = canonical
		for _, sample := range samples {
			frame := CounterFrame{Slot: sample.Slot, CapturedAt: sample.CapturedAt, SourceBreak: sample.sourceBreak, CaptureGap: sample.gap}
			f, alternate := sample.Families[canonical], sample.Families[total]
			switch {
			case f != nil && alternate != nil:
				// Two exposed aliases are ambiguous regardless of family names.
				frame.Gaps = []string{"ambiguous_counter_aliases"}
			case f == nil && alternate == nil:
				frame.Gaps = []string{"missing_counter_family"}
			default:
				spelling := canonical
				if f == nil {
					f, spelling = alternate, total
				}
				if f.GetName() != spelling || f.Type == nil || f.GetType() != dto.MetricType_COUNTER || f.GetUnit() != "" || !matchesCounterHelp(f.GetHelp(), p) {
					frame.Gaps = []string{"incompatible_counter_type_or_unit"}
				} else {
					frame.Spelling = spelling
					frame.Series, frame.ExporterIDs, frame.Labels, frame.Gaps = readCounterSeries(f.Metric, p.kind)
				}
			}
			data.Frames = append(data.Frames, frame)
		}
		out = append(out, data)
	}
	return out
}

func matchesCounterHelp(help string, p struct {
	kind CounterKind
	name string
	help string
}) bool {
	return help == p.help || (p.kind == SendFailures && help == detailedSendFailureHelp)
}

func readCounterSeries(rows []*dto.Metric, kind CounterKind) (map[string]float64, map[string]string, map[string]map[string]string, []string) {
	out := make(map[string]float64)
	exporterIDs := make(map[string]string)
	labelsByID := make(map[string]map[string]string)
	seen := make(map[string]bool)
	var invalidLabels, invalidSample, duplicates bool
	for _, m := range rows {
		id, ok := labelIdentity(m.GetLabel())
		if !ok || !matchesCounterLabels(m, kind) {
			invalidLabels = true
			continue
		}
		if seen[id] {
			delete(out, id)
			duplicates = true
			continue
		}
		seen[id] = true
		c := m.GetCounter()
		if c == nil || c.Value == nil || m.TimestampMs != nil || !isExactCount(c.GetValue()) {
			invalidSample = true
			continue
		}
		out[id] = c.GetValue()
		exporterIDs[id] = labelValue(m, "exporter")
		labelsByID[id] = labelMap(m)
	}
	var gaps []string
	if invalidLabels {
		gaps = append(gaps, "incompatible_counter_labels")
	}
	if invalidSample {
		gaps = append(gaps, "incompatible_counter_sample")
	}
	if duplicates {
		gaps = append(gaps, "ambiguous_counter_series")
	}
	return out, exporterIDs, labelsByID, gaps
}

func isExactCount(v float64) bool {
	// Prometheus samples are float64; at 2^53 and beyond a one-record change
	// can disappear into rounding. Only compare precise log-record counts.
	return v >= 0 && v < (1<<53) && v == math.Trunc(v)
}

func matchesCounterLabels(m *dto.Metric, kind CounterKind) bool {
	if kind == ReceiverRefusals {
		typ, suffix, named := strings.Cut(labelValue(m, "receiver"), "/")
		return typ == "otlp" && (!named || suffix != "") && labelValue(m, "transport") == "http"
	}
	if !validOverviewComponent(labelValue(m, "exporter")) {
		return false
	}
	for _, key := range []string{"data_type", "otel_signal"} {
		if signal := labelValue(m, key); signal != "" && signal != "logs" {
			return false
		}
	}
	return true
}

package metrics

import (
	"math"
	"regexp"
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

type counterProfile struct {
	kind   CounterKind
	name   string
	help   string
	signal string // empty for legacy logs label admission
	unit   string
}

var counterProfiles = [...]counterProfile{
	{EnqueueFailures, "otelcol_exporter_enqueue_failed_log_records", "Number of log records failed to be added to the sending queue.", "", "log_records"},
	{SendFailures, "otelcol_exporter_send_failed_log_records", "Number of log records in failed attempts to send to destination.", "", "log_records"},
	{ReceiverRefusals, "otelcol_receiver_refused_log_records", "Number of log records that could not be pushed into the pipeline.", "", "log_records"},
}

// Signal and count unit follow the signal-specific instrument name and HELP;
// these counters are exported without a data_type label in the pinned fixtures.
var nonLogExporterFailureProfiles = [...]counterProfile{
	{EnqueueFailures, "otelcol_exporter_enqueue_failed_metric_points", "Number of metric points failed to be added to the sending queue.", "metrics", "metric_points"},
	{SendFailures, "otelcol_exporter_send_failed_metric_points", "Number of metric points in failed attempts to send to destination.", "metrics", "metric_points"},
	{EnqueueFailures, "otelcol_exporter_enqueue_failed_spans", "Number of spans failed to be added to the sending queue.", "traces", "spans"},
	{SendFailures, "otelcol_exporter_send_failed_spans", "Number of spans in failed attempts to send to destination.", "traces", "spans"},
}

var nonLogReceiverRefusalProfiles = [...]counterProfile{
	{ReceiverRefusals, "otelcol_receiver_refused_metric_points", "Number of metric points that could not be pushed into the pipeline.", "metrics", "metric_points"},
	{ReceiverRefusals, "otelcol_receiver_refused_spans", "Number of spans that could not be pushed into the pipeline.", "traces", "spans"},
}

const detailedSendFailureHelp = " At detailed telemetry level, includes attributes: error.type (semantic convention), error.permanent."

type CounterData struct {
	Kind   CounterKind
	Family string // approved alias only; empty when mapping cannot be selected
	Signal string // empty for the legacy logs projection
	Unit   string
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

	uniqueExporters map[string]bool
}

// UniqueExporterSeries reports whether this observed series is the only one
// for its exporter in the frame. Unattributed rows can conceal a competitor.
func (f CounterFrame) UniqueExporterSeries(id string) bool {
	return f.uniqueExporters[f.ExporterIDs[id]]
}

// NormalizeCounters maps only known log-record counter semantics, independently
// of the fixture release. Both canonical family spellings are supported; if
// both appear, neither is selected.
func NormalizeCounters(samples []Sample, claim string) []CounterData {
	_, gap := selectRuntimeSource(samples, claim)
	return normalizeCounterFrames(overviewFrames(samples), gap, counterProfiles[:])
}

// NormalizeCountersWithQueues preserves the legacy logs admission used by
// diagnose while reusing the queue sample continuity and source policy.
func NormalizeCountersWithQueues(queues QueueData) []CounterData {
	return normalizeCounterFrames(queues.frames, queues.Gap, counterProfiles[:])
}

// NormalizeInspectCountersWithQueues admits logs receiver refusals by the same
// helper identity as metrics and traces. Other logs counters are unchanged.
func NormalizeInspectCountersWithQueues(queues QueueData) []CounterData {
	profiles := counterProfiles
	for i := range profiles {
		if profiles[i].kind == ReceiverRefusals {
			profiles[i].signal = "logs"
		}
	}
	return normalizeCounterFrames(queues.frames, queues.Gap, profiles[:])
}

// NormalizeNonLogExporterFailures reuses the sampled frames without extending
// logs-only queue correlation or the legacy runtime projection used by diagnose.
func NormalizeNonLogExporterFailures(queues QueueData) []CounterData {
	return normalizeCounterFrames(queues.frames, queues.Gap, nonLogExporterFailureProfiles[:])
}

// NormalizeNonLogReceiverRefusals shares sample continuity and source checks,
// not exporter, queue, or pipeline identity.
func NormalizeNonLogReceiverRefusals(queues QueueData) []CounterData {
	return normalizeCounterFrames(queues.frames, queues.Gap, nonLogReceiverRefusalProfiles[:])
}

func normalizeCounterFrames(samples []overviewFrame, gap string, profiles []counterProfile) []CounterData {
	out := make([]CounterData, 0, len(profiles))
	for _, p := range profiles {
		data := CounterData{Kind: p.kind, Signal: p.signal, Unit: p.unit, Gap: gap}
		if data.Signal == "logs" {
			// Keep shipped logs target outcomes and JSON in counter_rules.
			data.Signal = ""
		}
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
					readCounterSeries(f.Metric, p, sample.instance, &frame)
				}
			}
			data.Frames = append(data.Frames, frame)
		}
		out = append(out, data)
	}
	return out
}

func matchesCounterHelp(help string, p counterProfile) bool {
	const stability = " [Alpha]"
	return help == p.help+stability || (p.kind == SendFailures && help == p.help+detailedSendFailureHelp+stability)
}

func readCounterSeries(rows []*dto.Metric, p counterProfile, source string, f *CounterFrame) {
	f.Series = make(map[string]float64)
	f.ExporterIDs = make(map[string]string)
	f.Labels = make(map[string]map[string]string)
	f.uniqueExporters = make(map[string]bool)
	seen := make(map[string]bool)
	var invalidLabels, invalidSample, duplicates, unattributed, conflictingSource bool
	// Only the new standalone logs profile adds per-row source checks.
	checkSource := p.kind == ReceiverRefusals && p.signal == "logs"
	var explicitSource string
	var competingSources bool
	for _, m := range rows {
		id, ok := labelIdentity(m.GetLabel())
		exporter := labelValue(m, "exporter")
		if p.kind != ReceiverRefusals {
			if !ok || !validOverviewComponent(exporter) {
				unattributed = true
			} else {
				_, competing := f.uniqueExporters[exporter]
				f.uniqueExporters[exporter] = !competing
			}
		}
		if !ok || !matchesCounterLabels(m, p) {
			invalidLabels = true
			continue
		}
		if seen[id] {
			delete(f.Series, id)
			duplicates = true
			continue
		}
		seen[id] = true
		c := m.GetCounter()
		if c == nil || c.Value == nil || m.TimestampMs != nil || !isExactCount(c.GetValue()) {
			invalidSample = true
			continue
		}
		labels := labelMap(m)
		if checkSource {
			if instance, present := labels["service_instance_id"]; present {
				if strings.TrimSpace(instance) == "" || (source != "" && instance != source) {
					conflictingSource = true
					continue
				}
				competingSources = competingSources || (explicitSource != "" && explicitSource != instance)
				explicitSource = instance
			}
		}
		f.Series[id] = c.GetValue()
		f.ExporterIDs[id] = exporter
		f.Labels[id] = labels
	}
	if competingSources {
		// Without a compatible singleton source, competing emitter IDs
		// cannot establish receiver continuity on this endpoint.
		clear(f.Series)
		clear(f.Labels)
		clear(f.ExporterIDs)
	}
	if conflictingSource || competingSources {
		f.Gaps = append(f.Gaps, "conflicting_source_identity")
	}
	if unattributed {
		f.uniqueExporters = nil
	}
	if invalidLabels {
		f.Gaps = append(f.Gaps, "incompatible_counter_labels")
	}
	if invalidSample {
		f.Gaps = append(f.Gaps, "incompatible_counter_sample")
	}
	if duplicates {
		f.Gaps = append(f.Gaps, "ambiguous_counter_series")
	}
}

func isExactCount(v float64) bool {
	// Prometheus samples are float64; at 2^53 and beyond a one-item change
	// can disappear into rounding. Only compare precise counts.
	return v >= 0 && v < (1<<53) && v == math.Trunc(v)
}

// Transport is an opaque helper attribute, not an enumeration or proof of
// receiver type. Allow explicit empty values and bounded protocol tokens.
var receiverTransport = regexp.MustCompile(`^(?:[A-Za-z0-9][A-Za-z0-9_.+-]{0,63})?$`)

func matchesCounterLabels(m *dto.Metric, p counterProfile) bool {
	if p.kind == ReceiverRefusals {
		if p.signal == "" {
			// Preserve the original logs-only RUN004 label profile.
			typ, suffix, named := strings.Cut(labelValue(m, "receiver"), "/")
			return typ == "otlp" && (!named || suffix != "") && labelValue(m, "transport") == "http"
		}
		if !validOverviewComponent(labelValue(m, "receiver")) || labelValue(m, "exporter") != "" || labelValue(m, "processor") != "" {
			return false
		}
		// An absent label cannot establish the complete helper identity.
		validTransport := false
		for _, l := range m.GetLabel() {
			if l.GetName() == "transport" {
				validTransport = l.Value != nil && receiverTransport.MatchString(l.GetValue())
				break
			}
		}
		if !validTransport {
			return false
		}
	} else if !validOverviewComponent(labelValue(m, "exporter")) {
		return false
	}
	for _, label := range m.GetLabel() {
		if label.GetName() != "data_type" && label.GetName() != "otel_signal" {
			continue
		}
		if p.signal == "" {
			// Preserve the legacy logs projection's treatment of empty labels.
			if signal := label.GetValue(); signal != "" && signal != "logs" {
				return false
			}
		} else if label.GetValue() != p.signal {
			return false
		}
	}
	return true
}

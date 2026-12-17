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
	Series           map[string]float64 // raw complete identity; internal only
	Gaps             []string
}

// NormalizeCounters matches only the observed log-record counter profiles.
// Match declared type, HELP units, suffix, and full series identity. A present
// alternate spelling is ambiguous, not an invitation to add both counters.
func NormalizeCounters(samples []Sample, claim string) []CounterData {
	source, gap := selectRuntimeSource(samples, claim)
	out := make([]CounterData, 0, len(counterProfiles))
	for _, p := range counterProfiles {
		data := CounterData{Kind: p.kind, Gap: gap}
		if gap != "" {
			out = append(out, data)
			continue
		}
		name, alternate, help := p.name, p.name+"_total", p.help
		if source.Release == "0.144.0" {
			name, alternate = alternate, name
		} else if p.kind == SendFailures {
			help = detailedSendFailureHelp
		}
		data.Family = name
		for _, sample := range samples {
			frame := CounterFrame{Slot: sample.Slot, CapturedAt: sample.CapturedAt}
			f := sample.Families[name]
			switch {
			case sample.Families["target_info"] == nil:
				frame.Gaps = []string{"mapping_missing"}
			case f != nil && sample.Families[alternate] != nil:
				frame.Gaps = []string{"ambiguous_counter_aliases"}
			case sample.Families[alternate] != nil:
				frame.Gaps = []string{"unsupported_counter_alias"}
			case f == nil || len(f.Metric) == 0:
				frame.Gaps = []string{"missing_counter_family"}
			case f.GetType() != dto.MetricType_COUNTER || f.GetHelp() != help:
				frame.Gaps = []string{"incompatible_counter_type_or_unit"}
			default:
				frame.Series, frame.Gaps = readCounterSeries(f.Metric, p.kind, source.Release)
			}
			data.Frames = append(data.Frames, frame)
		}
		out = append(out, data)
	}
	return out
}

func readCounterSeries(rows []*dto.Metric, kind CounterKind, release string) (map[string]float64, []string) {
	out := make(map[string]float64)
	seen := make(map[string]bool)
	var invalidLabels, invalidSample, duplicates bool
	for _, m := range rows {
		id, ok := labelIdentity(m.GetLabel())
		if !ok || !matchesCounterLabels(m, kind, release) {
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
	return out, gaps
}

func isExactCount(v float64) bool {
	// Prometheus samples are float64; at 2^53 and beyond a one-record change
	// can disappear into rounding. Only compare precise log-record counts.
	return v >= 0 && v < (1<<53) && v == math.Trunc(v)
}

func matchesCounterLabels(m *dto.Metric, kind CounterKind, release string) bool {
	expected := map[string]string{}
	scope := "go.opentelemetry.io/collector/exporter/exporterhelper"
	if kind == ReceiverRefusals {
		typ, suffix, named := strings.Cut(labelValue(m, "receiver"), "/")
		if typ != "otlp" || (named && suffix == "") {
			return false
		}
		expected["receiver"] = labelValue(m, "receiver")
		expected["transport"] = "http"
		scope = "go.opentelemetry.io/collector/receiver/receiverhelper"
	} else {
		typ, suffix, named := strings.Cut(labelValue(m, "exporter"), "/")
		if typ != "otlphttp" || (named && suffix == "") {
			return false
		}
		expected["exporter"] = labelValue(m, "exporter")
	}
	if release == "0.144.0" {
		expected["otel_scope_name"] = scope
		expected["otel_scope_schema_url"] = ""
		expected["otel_scope_version"] = ""
	} else if kind == SendFailures {
		for _, key := range []string{"error_type", "error_permanent", "server_address", "server_port", "url_path"} {
			value := labelValue(m, key)
			if value == "" || (key == "error_permanent" && value != "true" && value != "false") {
				return false
			}
			expected[key] = value
		}
	}
	if len(m.GetLabel()) != len(expected) {
		return false
	}
	for _, label := range m.GetLabel() {
		if want, ok := expected[label.GetName()]; !ok || label.GetValue() != want {
			return false
		}
	}
	return true
}

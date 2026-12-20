package metrics

import (
	"slices"
	"strings"
	"time"

	dto "github.com/prometheus/client_model/go"
)

const (
	BatchTimeoutTrigger      OverviewKind = "batch_timeout_trigger"
	BatchSizeTrigger         OverviewKind = "batch_size_trigger"
	BatchMetadataCardinality OverviewKind = "batch_metadata_cardinality"
)

var batchProfiles = [...]overviewProfile{
	batchTrigger(BatchTimeoutTrigger, "timeout_trigger_send", "timeout"),
	batchTrigger(BatchSizeTrigger, "batch_size_trigger_send", "size"),
	{BatchMetadataCardinality, "processor", "", overviewFamily{
		[]string{"otelcol_processor_batch_metadata_cardinality"},
		"Number of distinct metadata value combinations being processed", dto.MetricType_GAUGE,
	}},
}

func batchTrigger(kind OverviewKind, suffix, trigger string) overviewProfile {
	name := "otelcol_processor_batch_" + suffix
	return overviewProfile{kind, "processor", "", overviewFamily{[]string{name, name + "_total"},
		"Number of times the batch was sent due to a " + trigger + " trigger", dto.MetricType_COUNTER}}
}

func (k OverviewKind) isBatchObservation() bool {
	return k == BatchTimeoutTrigger || k == BatchSizeTrigger || k == BatchMetadataCardinality
}

// ObserveBatch keeps recorded sends and the cardinality gauge independent.
// No validated total covers all flushes, so these counters are not summed or
// divided into shares. The pinned instrument attributes identify a processor,
// not a signal, pipeline, config, or delivery destination.
func ObserveBatch(result Result, cadence time.Duration, normalized QueueData) []OverviewGroup {
	if !slices.ContainsFunc(normalized.frames, hasBatchMetric) {
		return nil
	}
	lastSlot := overviewLastSlot(result)
	groups := make([]OverviewGroup, 0, len(batchProfiles))
	for _, p := range batchProfiles {
		groups = append(groups, observeOverviewGroup(p, normalized, cadence, lastSlot, len(result.Diagnostics) != 0))
	}
	return groups
}

func hasBatchMetric(frame overviewFrame) bool {
	for _, p := range batchProfiles {
		for _, name := range p.names {
			if frame.Families[name] != nil {
				return true
			}
		}
	}
	return false
}

func batchSeriesGap(f overviewFrame, m *dto.Metric, component OverviewComponent) string {
	typ, _, _ := strings.Cut(component.id, "/")
	if typ != "batch" || !validOverviewComponent(component.id) || labelValue(m, "receiver") != "" || labelValue(m, "exporter") != "" {
		return "unsupported_or_unattributed_series"
	}
	resource := collectorResource(f)
	for _, l := range m.GetLabel() {
		key, value := l.GetName(), l.GetValue()
		switch key {
		case "service_instance_id":
			if strings.TrimSpace(value) == "" {
				return "unsupported_or_unattributed_series"
			}
		case "otel_scope_name":
			if value != "go.opentelemetry.io/collector/processor/batchprocessor" {
				return "unsupported_or_unattributed_series"
			}
		}
		if observed, ok := resource[key]; ok && observed != value {
			return "conflicting_source_identity"
		}
	}
	return ""
}

func batchResourceRestarted(prev, next overviewFrame, labels map[string]string) bool {
	resource := collectorResource(next)
	if resource == nil {
		resource = collectorResource(prev)
	}
	if resource == nil {
		if labels["service_instance_id"] == "" {
			return false
		}
		resource = map[string]string{"service_instance_id": labels["service_instance_id"]}
	}
	return processResourceRestarted(prev, next, resource)
}

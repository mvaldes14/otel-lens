package metrics

import (
	"strings"
	"time"

	dto "github.com/prometheus/client_model/go"
)

const (
	ProcessorIncoming OverviewKind = "processor_incoming_items"
	ProcessorOutgoing OverviewKind = "processor_outgoing_items"
)

var processorSignals = [...]string{"logs", "metrics", "traces"}

func processorSignal(signal string) bool {
	for _, known := range processorSignals {
		if known == signal {
			return true
		}
	}
	return false
}

// ObserveProcessorRates uses the same normalized capture/source chronology and
// counter intervals as the operational overview, without changing its groups.
func ObserveProcessorRates(result Result, cadence time.Duration, normalized QueueData) []OverviewGroup {
	lastSlot := overviewLastSlot(result)
	groups := make([]OverviewGroup, 0, 2*len(processorSignals))
	for _, signal := range processorSignals {
		for _, direction := range []struct {
			kind OverviewKind
			help string
		}{
			{ProcessorIncoming, "Number of items passed to the processor. [Alpha]"},
			{ProcessorOutgoing, "Number of items emitted from the processor. [Alpha]"},
		} {
			name := "otelcol_" + string(direction.kind)
			profile := overviewProfile{direction.kind, "processor", signal, overviewFamily{
				[]string{name, name + "_total"}, direction.help, dto.MetricType_COUNTER,
			}}
			groups = append(groups, observeOverviewGroup(profile, normalized, cadence, lastSlot, len(result.Diagnostics) != 0))
		}
	}
	return groups
}

func validProcessorLabels(m *dto.Metric, component, signal string) bool {
	if !validOverviewComponent(component) {
		return false
	}
	for _, l := range m.GetLabel() {
		switch l.GetName() {
		case "data_type":
			if l.GetValue() != signal {
				return false
			}
		case "receiver", "exporter":
			if l.GetValue() != "" {
				return false
			}
		case "service_instance_id":
			if strings.TrimSpace(l.GetValue()) == "" {
				return false
			}
		}
	}
	return true
}

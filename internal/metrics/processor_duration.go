package metrics

import (
	"maps"
	"slices"
	"time"

	dto "github.com/prometheus/client_model/go"
)

const processorDurationFamily = "otelcol_processor_internal_duration"

var processorDurationProfile = overviewFamily{
	[]string{processorDurationFamily, processorDurationFamily + "_seconds"},
	"Duration of time taken to process a batch of telemetry data through the processor. [Alpha]",
	dto.MetricType_HISTOGRAM,
}

// ProcessorDurationGroup holds independent classic histograms for one signal.
type ProcessorDurationGroup struct {
	Signal string
	Series []ProcessorDurationSeries
	Gaps   []string
}

type ProcessorDurationSeries struct {
	Identity OverviewIdentity
	Metric   string
	Interval *ProcessorDurationInterval // latest adjacent interval with a bounded estimate
	Gaps     []string
	labels   map[string]string
}

type ProcessorDurationInterval struct {
	From, Through time.Time
	Operations    uint64
	P50, P95      *float64 // estimated seconds, independently optional
}

func (s ProcessorDurationSeries) ComponentID(names *ComponentNameEvidence) string {
	if s.Interval == nil {
		return ""
	}
	return names.ID("processor", s.labels, s.Interval.From, s.Interval.Through)
}

// ObserveProcessorDuration uses the same capture frames and source continuity
// as the scalar overview. No cross-series, cross-alias, or cross-gap deltas.
func ObserveProcessorDuration(result Result, cadence time.Duration, queues QueueData) []ProcessorDurationGroup {
	groups := make([]ProcessorDurationGroup, 0, len(processorSignals))
	lastSlot := overviewLastSlot(result)
	for _, signal := range processorSignals {
		groups = append(groups, observeProcessorDurationGroup(signal, queues.frames, cadence, lastSlot, len(result.Diagnostics) != 0))
	}
	return groups
}

type durationReading struct {
	histogram classicHistogram
	labels    map[string]string
	gap       string
}

func readProcessorDuration(frame overviewFrame, signal string, gaps map[string]bool) map[OverviewIdentity]durationReading {
	family, gap := processorDurationProfile.resolve(frame.Families)
	if gap != "" {
		gaps[gap] = true
		return nil
	}
	series := make(map[OverviewIdentity]durationReading)
	resource := collectorResource(frame)
	for _, m := range family.Metric {
		observedSignal := labelValue(m, "otel_signal")
		if observedSignal != signal {
			if !processorSignal(observedSignal) {
				gaps["unsupported_or_unattributed_series"] = true
			}
			continue
		}
		component := labelValue(m, "processor")
		key, ok := labelIdentity(m.GetLabel())
		if !ok || !validProcessorLabels(m, component, signal) {
			gaps["unsupported_or_unattributed_series"] = true
			continue
		}
		labels := labelMap(m)
		if resource != nil && !CompatibleSharedLabels(labels, resource) {
			gaps["conflicting_source_identity"] = true
			continue
		}
		id := OverviewIdentity{OverviewComponent{segment: frame.segment, role: "processor", id: component,
			processorInstance: labels["service_instance_id"]}, family.GetName(), key}
		histogram, valid := readClassicHistogram(m)
		reading := durationReading{histogram: histogram, labels: labels}
		if _, duplicate := series[id]; duplicate {
			reading.gap = "ambiguous_metric_series"
		} else if !valid {
			reading.gap = "invalid_histogram_sample"
		}
		series[id] = reading
	}
	if len(series) == 0 {
		gaps["missing_signal_series"] = true
	}
	return series
}

type processorDurationTrack struct {
	series   ProcessorDurationSeries
	gaps     map[string]bool
	valid    int
	lastPair time.Time
}

func observeProcessorDurationGroup(signal string, frames []overviewFrame, cadence time.Duration, lastSlot time.Time, collectionGap bool) ProcessorDurationGroup {
	gaps := make(map[string]bool)
	if collectionGap {
		gaps["incomplete_collection"] = true
	}
	tracks := make(map[OverviewIdentity]*processorDurationTrack)
	var prev overviewFrame
	var previous map[OverviewIdentity]durationReading
	for i, frame := range frames {
		if frame.gap == "" && len(frame.Families["target_info"].GetMetric()) > 1 {
			frame.gap = "ambiguous_source_identity"
		}
		var current map[OverviewIdentity]durationReading
		if frame.gap != "" {
			gaps[frame.gap] = true
		} else {
			current = readProcessorDuration(frame, signal, gaps)
			if len(current) != 0 && frame.instance == "" {
				gaps["source_continuity_unverified"] = true
			}
		}
		var pairGap string
		if i > 0 {
			pairGap = overviewPairGap(prev, frame, cadence)
			if pairGap != "" {
				gaps[pairGap] = true
			}
		}
		for id, reading := range current {
			t := tracks[id]
			if t == nil {
				t = &processorDurationTrack{series: ProcessorDurationSeries{Identity: id, Metric: id.family, labels: reading.labels}, gaps: make(map[string]bool)}
				tracks[id] = t
			}
			if reading.gap != "" {
				t.gaps[reading.gap] = true
				continue
			}
			t.valid++
			prior, ok := previous[id]
			if pairGap != "" || !ok || prior.gap != "" {
				continue
			}
			if durationResourceRestarted(prev, frame, reading.labels) {
				t.gaps["process_restart_observed"] = true
				continue
			}
			t.compare(prev, frame, prior.histogram, reading.histogram)
		}
		prev, previous = frame, current
	}
	group := ProcessorDurationGroup{Signal: signal, Series: make([]ProcessorDurationSeries, 0, len(tracks)), Gaps: overviewGapCodes(gaps)}
	for _, id := range slices.SortedFunc(maps.Keys(tracks), compareOverviewIdentity) {
		t := tracks[id]
		if t.valid < len(frames) {
			t.gaps["incomplete_series_observations"] = true
		}
		if t.series.Interval == nil {
			t.gaps["insufficient_interval"] = true
		} else if lastSlot.After(t.lastPair) {
			t.gaps["newer_evidence_unavailable"] = true
		}
		t.series.Gaps = overviewGapCodes(t.gaps)
		group.Series = append(group.Series, t.series)
	}
	return group
}

func durationResourceRestarted(prev, frame overviewFrame, labels map[string]string) bool {
	if labels["service_instance_id"] != "" {
		return processResourceRestarted(prev, frame, labels)
	}
	if frame.instance != "" && frame.instance == prev.instance {
		return processResourceRestarted(prev, frame, collectorResource(frame))
	}
	return false
}

func (t *processorDurationTrack) compare(prev, frame overviewFrame, before, after classicHistogram) {
	delta, gap := before.interval(after)
	if gap != "" {
		t.gaps[gap] = true
		return
	}
	if delta.count == 0 {
		t.gaps["zero_histogram_operations"] = true
		return
	}
	p50, p95 := delta.estimate(50), delta.estimate(95)
	if p50 == nil {
		t.gaps["p50_unbounded_or_invalid"] = true
	}
	if p95 == nil {
		t.gaps["p95_unbounded_or_invalid"] = true
	}
	if p50 == nil && p95 == nil {
		return
	}
	t.series.Interval = &ProcessorDurationInterval{prev.CapturedAt.UTC(), frame.CapturedAt.UTC(), delta.count, p50, p95}
	t.lastPair = frame.Slot
}

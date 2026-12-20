package metrics

import (
	"maps"
	"slices"
	"time"

	dto "github.com/prometheus/client_model/go"
)

const (
	batchSizeFamily      = "otelcol_processor_batch_batch_send_size"
	batchSizeBytesFamily = batchSizeFamily + "_bytes"
)

var batchSizeProfiles = []struct {
	kind, unit, name, help string
}{
	{"items", "items", batchSizeFamily, "Number of units in the batch [Development]"},
	{"bytes", "bytes", batchSizeBytesFamily, "Number of bytes in batch that was sent. Only available on detailed level. [Development]"},
}

// BatchSizeGroup is one boundary/unit-specific histogram family. Batch
// processor metrics do not carry a signal or pipeline identity.
type BatchSizeGroup struct {
	Boundary string
	Unit     string
	Series   []BatchSizeSeries
	Gaps     []string
}

type BatchSizeSeries struct {
	Identity OverviewIdentity
	Metric   string
	Interval *BatchSizeInterval
	Gaps     []string
	labels   map[string]string
}

type BatchSizeInterval struct {
	From, Through time.Time
	Batches       uint64
	P50, P95      *float64 // bucket-interpolated estimates in the family's unit
}

func (s BatchSizeSeries) ComponentID(names *ComponentNameEvidence) string {
	if s.Interval == nil {
		return ""
	}
	return names.ID("processor", s.labels, s.Interval.From, s.Interval.Through)
}

type batchSizeReading struct {
	histogram classicHistogram
	labels    map[string]string
	gap       string
}

// ObserveBatchSizes projects item-count and byte-size histograms independently.
// A missing byte family does not suppress the item-count measurement.
func ObserveBatchSizes(result Result, cadence time.Duration, queues QueueData) []BatchSizeGroup {
	if !slices.ContainsFunc(queues.frames, func(f overviewFrame) bool {
		for _, p := range batchSizeProfiles {
			if f.Families[p.name] != nil {
				return true
			}
		}
		return false
	}) {
		return nil
	}
	lastSlot := overviewLastSlot(result)
	groups := make([]BatchSizeGroup, 0, len(batchSizeProfiles))
	for _, p := range batchSizeProfiles {
		groups = append(groups, observeBatchSize(p, queues.frames, cadence, lastSlot, len(result.Diagnostics) != 0))
	}
	return groups
}

func observeBatchSize(profile struct{ kind, unit, name, help string }, frames []overviewFrame, cadence time.Duration, lastSlot time.Time, collectionGap bool) BatchSizeGroup {
	family := overviewFamily{[]string{profile.name}, profile.help, dto.MetricType_HISTOGRAM}
	gaps := make(map[string]bool)
	if collectionGap {
		gaps["incomplete_collection"] = true
	}
	tracks := make(map[OverviewIdentity]*batchSizeTrack)
	var prev overviewFrame
	var previous map[OverviewIdentity]batchSizeReading
	for i, frame := range frames {
		if frame.gap == "" && len(frame.Families["target_info"].GetMetric()) > 1 {
			frame.gap = "ambiguous_source_identity"
		}
		var current map[OverviewIdentity]batchSizeReading
		if frame.gap != "" {
			gaps[frame.gap] = true
		} else {
			current = readBatchSize(frame, family, gaps)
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
				t = &batchSizeTrack{series: BatchSizeSeries{Identity: id, Metric: id.family, labels: reading.labels}, gaps: make(map[string]bool)}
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
	group := BatchSizeGroup{Boundary: "batch", Unit: profile.unit, Series: make([]BatchSizeSeries, 0, len(tracks)), Gaps: overviewGapCodes(gaps)}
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

func readBatchSize(f overviewFrame, profile overviewFamily, gaps map[string]bool) map[OverviewIdentity]batchSizeReading {
	family, gap := profile.resolve(f.Families)
	if gap != "" {
		gaps[gap] = true
		return nil
	}
	series := make(map[OverviewIdentity]batchSizeReading)
	resource := collectorResource(f)
	for _, m := range family.Metric {
		component := labelValue(m, "processor")
		key, ok := labelIdentity(m.GetLabel())
		if !ok || !validBatchSizeLabels(m, component) {
			gaps["unsupported_or_unattributed_series"] = true
			continue
		}
		labels := labelMap(m)
		if resource != nil && !CompatibleSharedLabels(labels, resource) ||
			labels["service_instance_id"] != "" && f.instance != "" && labels["service_instance_id"] != f.instance {
			gaps["conflicting_source_identity"] = true
			continue
		}
		id := OverviewIdentity{OverviewComponent{segment: f.segment, role: "processor", id: component,
			processorInstance: labels["service_instance_id"]}, family.GetName(), key}
		histogram, valid := readClassicHistogram(m)
		reading := batchSizeReading{histogram: histogram, labels: labels}
		if _, duplicate := series[id]; duplicate {
			reading.gap = "ambiguous_metric_series"
		} else if !valid {
			reading.gap = "invalid_histogram_sample"
		}
		series[id] = reading
	}
	if len(series) == 0 {
		gaps["no_compatible_series"] = true
	}
	return series
}

func validBatchSizeLabels(m *dto.Metric, component string) bool {
	if !validOverviewComponent(component) {
		return false
	}
	for _, label := range m.GetLabel() {
		switch label.GetName() {
		case "receiver", "exporter", "otel_signal", "data_type":
			if label.GetValue() != "" {
				return false
			}
		case "service_instance_id":
			if label.GetValue() == "" {
				return false
			}
		}
	}
	return true
}

type batchSizeTrack struct {
	series   BatchSizeSeries
	gaps     map[string]bool
	valid    int
	lastPair time.Time
}

func (t *batchSizeTrack) compare(prev, frame overviewFrame, before, after classicHistogram) {
	delta, gap := before.interval(after)
	if gap != "" {
		t.gaps[gap] = true
		return
	}
	if delta.count == 0 {
		t.gaps["zero_batch_observations"] = true
		t.series.Interval = &BatchSizeInterval{From: prev.CapturedAt.UTC(), Through: frame.CapturedAt.UTC()}
		t.lastPair = frame.Slot
		return
	}
	p50, p95 := delta.estimate(50), delta.estimate(95)
	if p50 == nil {
		t.gaps["p50_unbounded_or_invalid"] = true
	}
	if p95 == nil {
		t.gaps["p95_unbounded_or_invalid"] = true
	}
	t.series.Interval = &BatchSizeInterval{From: prev.CapturedAt.UTC(), Through: frame.CapturedAt.UTC(), Batches: delta.count, P50: p50, P95: p95}
	t.lastPair = frame.Slot
}

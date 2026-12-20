package metrics

import (
	"strings"
	"time"
)

// CollectorWindow is an adjacent interval backed by an explicit, compatible
// Collector identity at both captures. Observed metadata is not attestation.
type CollectorWindow struct {
	From, Through time.Time
	before, after map[string]string
}

// CollectorWindows is stricter than standalone measurement continuity. An
// endpoint presumed stable without metadata cannot establish shared context.
func (d QueueData) CollectorWindows(cadence time.Duration) []CollectorWindow {
	var windows []CollectorWindow
	var before map[string]string
	for i, frame := range d.frames {
		after := collectorResource(frame)
		if i > 0 && before != nil && after != nil {
			prev := d.frames[i-1]
			if prev.instance == frame.instance && CompatibleSharedLabels(before, after) &&
				overviewPairGap(prev, frame, cadence) == "" && !processResourceRestarted(prev, frame, before) {
				windows = append(windows, CollectorWindow{prev.CapturedAt.UTC(), frame.CapturedAt.UTC(), before, after})
			}
		}
		before = after
	}
	return windows
}

func collectorResource(frame overviewFrame) map[string]string {
	f := frame.Families["target_info"]
	if frame.gap != "" || strings.TrimSpace(frame.instance) == "" || f == nil || f.GetName() != "target_info" || f.Type == nil {
		return nil
	}
	resource := make(map[string]string)
	for _, label := range f.Metric[0].GetLabel() {
		if isProcessResourceKey(label.GetName()) {
			resource[label.GetName()] = label.GetValue()
		}
	}
	return resource
}

// MatchesSeriesLabels checks explicit resource dimensions without comparing
// receiver, exporter, or other series-specific dimensions to one another.
func (w CollectorWindow) MatchesSeriesLabels(labels map[string]string) bool {
	if w.before == nil || w.after == nil {
		return false
	}
	for key, value := range labels {
		if isProcessResourceKey(key) && (!resourceLabelMatches(w.before, key, value) || !resourceLabelMatches(w.after, key, value)) {
			return false
		}
	}
	return true
}

func resourceLabelMatches(resource map[string]string, key, value string) bool {
	observed, ok := resource[key]
	return ok && observed == value
}

func (s OverviewSeries) MatchesCollector(w CollectorWindow) bool {
	return w.MatchesSeriesLabels(s.labels)
}

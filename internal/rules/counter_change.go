package rules

import (
	"fmt"
	"slices"
	"time"

	"github.com/mvaldes14/otel-lens/internal/metrics"
)

type CounterReport struct {
	ID             ID
	Title          string
	Scope          string
	Family         string
	Recommendation string
	Outcome        Outcome
	Gaps           []string
	Targets        []CounterTarget

	kind   metrics.CounterKind
	signal string
}

type CounterTarget struct {
	Label          string        `json:"label"`
	Component      string        `json:"component,omitempty"` // rule- and signal-local component ordinal
	Outcome        Outcome       `json:"outcome"`
	ValidIntervals int           `json:"valid_intervals"`
	Evidence       *CounterDelta `json:"evidence,omitempty"`
	Gaps           []string      `json:"gaps"`

	exporterID             string
	labels                 map[string]string
	intervals              []CounterDelta
	investigationIntervals []CounterDelta
}

// ReceiverID returns the private label used for receiver ordinals.
func (t CounterTarget) ReceiverID() string { return t.labels["receiver"] }

// ComponentID returns the name candidate for this target's observed delta.
// The normalized counter's scope supplies the role, never a report ordinal.
func (t CounterTarget) ComponentID(names *metrics.ComponentNameEvidence, scope string, delta CounterDelta) string {
	return names.ID(scope, t.labels, delta.From, delta.Through)
}

// ObservedIncrease sums positive deltas across valid intervals for this
// series. Reset/missing intervals stay excluded; unrelated series stay separate.
func (t CounterTarget) ObservedIncrease() (float64, bool) {
	if len(t.intervals) == 0 {
		return 0, false
	}
	var total float64
	for _, delta := range t.intervals {
		if delta.Delta > 0 {
			total += delta.Delta
		}
	}
	return total, true
}

// ReceiverIncreases returns independently valid positive deltas, not just the
// primary evidence. Context may use a different interval than the finding.
func (t CounterTarget) ReceiverIncreases() []CounterDelta {
	if t.ReceiverID() == "" {
		return nil
	}
	var increases []CounterDelta
	for _, d := range t.intervals {
		if d.Delta > 0 {
			increases = append(increases, d)
		}
	}
	return increases
}

func (t CounterTarget) MatchesCollector(w metrics.CollectorWindow) bool {
	return w.MatchesSeriesLabels(t.labels)
}

type CounterDelta struct {
	From    time.Time `json:"from"`
	Through time.Time `json:"through"`
	Delta   float64   `json:"delta"`
}

// ExporterInterval joins one unambiguous exporter counter series to a queue
// interval with identical observed endpoints. Deltas are not summed or prorated.
func (r CounterReport) ExporterInterval(queue metrics.OverviewSeries, from, through time.Time) *CounterDelta {
	if (r.ID != "RUN002" && r.ID != "RUN003") || ambiguousCounterEvidence(r.Gaps) {
		return nil
	}
	var matched *CounterTarget
	for i := range r.Targets {
		target := &r.Targets[i]
		if target.exporterID == queue.Identity.Component().ID() {
			if matched != nil {
				return nil
			}
			matched = target
		}
	}
	if matched == nil || !queue.MatchesExporter(matched.labels) {
		return nil
	}
	for _, interval := range matched.intervals {
		if from.Equal(interval.From) && through.Equal(interval.Through) {
			return &interval
		}
	}
	return nil
}

type ExporterDelta struct {
	Target *CounterTarget
	CounterDelta
}

// ExporterInvestigationDeltas returns independently valid deltas for the same
// emitter and signal, with no competing counter at either endpoint. Callers
// still need to match both timestamps to an eligible queue pair.
func (r CounterReport) ExporterInvestigationDeltas(queue metrics.OverviewSeries, signal string) []ExporterDelta {
	if r.Scope != "exporter" || r.signal != signal {
		return nil
	}
	var deltas []ExporterDelta
	for i := range r.Targets {
		target := &r.Targets[i]
		if !queue.MatchesExporterFailure(target.labels, signal, r.kind) {
			continue
		}
		for _, interval := range target.investigationIntervals {
			deltas = append(deltas, ExporterDelta{Target: target, CounterDelta: interval})
		}
	}
	return deltas
}

func ambiguousCounterEvidence(gaps []string) bool {
	for _, gap := range gaps {
		switch gap {
		case "ambiguous_counter_series", "ambiguous_counter_aliases", "incompatible_counter_labels", "incompatible_counter_sample":
			return true
		}
	}
	return false
}

type counterTrack struct {
	CounterTarget
	gaps        map[string]bool
	seen, index int
	slot, at    time.Time
	value       float64
	spelling    string
	unique      bool
}

// EvaluateCounterChange reports independently observed deltas. It never
// bridges missing slots or resets, sums unrelated series, or infers delivery.
func EvaluateCounterChange(data metrics.CounterData, interval time.Duration) CounterReport {
	r := CounterReport{Family: data.Family, Outcome: Unknown, Gaps: []string{}, Targets: []CounterTarget{}, kind: data.Kind, signal: data.Signal}
	if r.signal == "" && data.Kind != metrics.ReceiverRefusals {
		r.signal = "logs"
	}
	switch data.Kind {
	case metrics.EnqueueFailures:
		r.ID, r.Title, r.Scope = "RUN002", "Exporter enqueue failures", "exporter"
		r.Recommendation = "Check exporter queue pressure, downstream responsiveness, and enqueue errors."
	case metrics.SendFailures:
		r.ID, r.Title, r.Scope = "RUN003", "Exporter send failures", "exporter"
		r.Recommendation = "Check exporter error logs and downstream connectivity or rejections; failed attempts do not establish final delivery."
	case metrics.ReceiverRefusals:
		r.ID, r.Title, r.Scope = "RUN004", "Receiver refusals", "receiver"
		r.Recommendation = "Check receiver errors and downstream pipeline backpressure before changing receiver limits."
	}
	if data.Gap != "" {
		r.Gaps = append(r.Gaps, data.Gap)
		return r
	}
	tracks := make(map[string]*counterTrack)
	frameGaps := make(map[string]bool)
	for i, frame := range data.Frames {
		for _, gap := range frame.Gaps {
			frameGaps[gap] = true
		}
		for id, value := range frame.Series {
			t := tracks[id]
			if t == nil {
				t = &counterTrack{CounterTarget: CounterTarget{
					Outcome: Unknown, exporterID: frame.ExporterIDs[id], labels: frame.Labels[id],
				}, gaps: make(map[string]bool), index: -1}
				tracks[id] = t
			}
			t.observe(i, interval, frame, value, frame.UniqueExporterSeries(id))
		}
	}
	r.Gaps = sortedGapCodes(frameGaps)
	ids := make([]string, 0, len(tracks))
	for id := range tracks {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	allPass := len(ids) != 0 && len(r.Gaps) == 0
	components := make(map[string]string)
	for i, id := range ids {
		t := tracks[id]
		if t.seen < len(data.Frames) {
			t.gaps["missing_counter_series"] = true
			allPass = false
		}
		if t.ValidIntervals == 0 {
			t.gaps["insufficient_counter_interval"] = true
		}
		t.Label = fmt.Sprintf("series#%d", i+1)
		t.Gaps = sortedGapCodes(t.gaps)
		if data.Signal != "" {
			componentID := t.exporterID
			if data.Kind == metrics.ReceiverRefusals {
				componentID = t.ReceiverID()
			}
			if componentID != "" {
				if components[componentID] == "" {
					components[componentID] = fmt.Sprintf("%s#%d", r.Scope, len(components)+1)
				}
				t.Component = components[componentID]
			}
			// A valid zero is still evidence, but cannot make an interrupted
			// series pass. Keep the legacy logs outcomes unchanged.
			if t.Outcome == Pass && len(t.Gaps) > 0 {
				t.Outcome = Unknown
			}
		}
		r.Targets = append(r.Targets, t.CounterTarget)
		if t.Outcome == Finding {
			r.Outcome = Finding
		}
		allPass = allPass && t.Outcome == Pass
	}
	if allPass {
		r.Outcome = Pass
	}
	return r
}

func (t *counterTrack) observe(index int, interval time.Duration, f metrics.CounterFrame, value float64, unique bool) {
	t.seen++
	if f.CaptureGap != "" || f.Slot.IsZero() || f.CapturedAt.Before(f.Slot) {
		t.gaps["incompatible_counter_sample"] = true
		return
	}
	if t.index >= 0 {
		switch {
		case !f.CapturedAt.After(t.at):
			t.gaps["non_monotonic_counter_time"] = true
			return
		case index != t.index+1 || interval <= 0 || f.Slot.Sub(t.slot) != interval:
			t.gaps["discontinuous_counter_samples"] = true
		case f.SourceBreak != "":
			t.gaps[f.SourceBreak] = true
		case f.Spelling != t.spelling:
			t.gaps["counter_spelling_changed"] = true
		case value < t.value:
			t.gaps["counter_reset"] = true
		default:
			t.ValidIntervals++
			delta := value - t.value
			interval := CounterDelta{From: t.at.UTC(), Through: f.CapturedAt.UTC(), Delta: delta}
			t.intervals = append(t.intervals, interval)
			if t.unique && unique {
				t.investigationIntervals = append(t.investigationIntervals, interval)
			}
			if t.Evidence == nil || delta > t.Evidence.Delta {
				t.Evidence = &interval
			}
			if delta > 0 {
				t.Outcome = Finding
			} else if t.Outcome == Unknown {
				t.Outcome = Pass
			}
		}
	}
	t.index, t.slot, t.at, t.value, t.spelling, t.unique = index, f.Slot, f.CapturedAt, value, f.Spelling, unique
}

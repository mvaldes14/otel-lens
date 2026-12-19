package rules

import (
	"fmt"
	"slices"
	"time"

	"github.com/mvaldes14/otel-lens/internal/metrics"
)

const MixedQueueEnqueueID ID = "MIX001"

type MixedReport struct {
	Outcome Outcome
	Targets []MixedTarget
	Gaps    []string
}

type MixedTarget struct {
	Exporter     string        `json:"exporter"`
	Outcome      Outcome       `json:"outcome"`
	QueueWindow  *QueueWindow  `json:"queue_pressure_window,omitempty"`
	EnqueueDelta *CounterDelta `json:"enqueue_failure_interval,omitempty"`
	Gaps         []string      `json:"gaps"`
}

// EvaluateMixedQueueEnqueue correlates only one unambiguous logs queue target
// and one enqueue-failure series for the same exporter component. Raw identity
// data remains internal and is never included in MixedTarget output.
func EvaluateMixedQueueEnqueue(queue QueuePressureReport, enqueue CounterReport) MixedReport {
	r := MixedReport{Outcome: Unknown, Targets: []MixedTarget{}, Gaps: append(append([]string{}, queue.Gaps...), enqueue.Gaps...)}
	if enqueue.ID != "RUN002" {
		r.Gaps = append(r.Gaps, "incompatible_enqueue_rule")
		r.Gaps = sortedGapCodes(toGapSet(r.Gaps))
		return r
	}
	if ambiguousCounterEvidence(enqueue.Gaps) || slices.Contains(queue.Gaps, "unattributed_queue_series") {
		r.Gaps = sortedGapCodes(toGapSet(append(r.Gaps, "ambiguous_correlation_identity")))
		return r
	}

	queues := make(map[string][]QueuePressureTarget)
	counters := make(map[string][]CounterTarget)
	for _, target := range queue.Targets {
		if target.signal == "logs" && target.exporterID != "" {
			queues[target.exporterID] = append(queues[target.exporterID], target)
		}
	}
	for _, target := range enqueue.Targets {
		if target.exporterID != "" {
			counters[target.exporterID] = append(counters[target.exporterID], target)
		}
	}

	ids := make([]string, 0, len(queues)+len(counters))
	seen := make(map[string]bool)
	for id := range queues {
		ids = append(ids, id)
		seen[id] = true
	}
	for id := range counters {
		if !seen[id] {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	if len(ids) == 0 {
		r.Gaps = append(r.Gaps, "missing_correlation_identity")
		r.Gaps = sortedGapCodes(toGapSet(r.Gaps))
		return r
	}

	found, unknown := false, false
	for i, id := range ids {
		target := MixedTarget{Exporter: fmt.Sprintf("exporter#%d", i+1), Outcome: Unknown, Gaps: []string{}}
		qs, cs := queues[id], counters[id]
		switch {
		case len(qs) == 0:
			target.Gaps = append(target.Gaps, "missing_queue_evidence")
		case len(qs) != 1:
			target.Gaps = append(target.Gaps, "ambiguous_queue_identity")
		case len(cs) == 0:
			target.Gaps = append(target.Gaps, "missing_enqueue_evidence")
		case len(cs) != 1:
			target.Gaps = append(target.Gaps, "ambiguous_enqueue_identity")
		default:
			evaluateMixedTarget(&target, qs[0], cs[0])
		}
		target.Gaps = sortedGapCodes(toGapSet(target.Gaps))
		r.Targets = append(r.Targets, target)
		if target.Outcome == Finding {
			found = true
		} else if target.Outcome == Unknown {
			unknown = true
		}
	}
	switch {
	case found:
		r.Outcome = Finding
	case unknown:
		r.Outcome = Unknown
	default:
		r.Outcome = Pass
	}
	r.Gaps = sortedGapCodes(toGapSet(r.Gaps))
	return r
}

func evaluateMixedTarget(out *MixedTarget, queue QueuePressureTarget, enqueue CounterTarget) {
	out.Gaps = append(out.Gaps, queue.Gaps...)
	out.Gaps = append(out.Gaps, enqueue.Gaps...)
	if !metrics.CompatibleSharedLabels(queue.labels, enqueue.labels) {
		out.Gaps = append(out.Gaps, "incompatible_exporter_labels")
		return
	}

	window := queue.validWindow
	if queue.Outcome == Finding {
		windows := queue.pressureWindows
		if len(windows) == 0 && queue.Window != nil {
			windows = []QueueWindow{*queue.Window}
		}
		window = nil
		if len(windows) != 0 {
			window = &windows[len(windows)-1]
		}
		for _, high := range windows {
			for _, interval := range enqueue.intervals {
				if interval.Delta > 0 && intervalsOverlap(high.From, high.Through, interval.From, interval.Through) {
					out.QueueWindow, out.EnqueueDelta, out.Outcome = &high, &interval, Finding
					return
				}
			}
		}
	}
	if window == nil {
		out.Gaps = append(out.Gaps, "insufficient_queue_window")
		return
	}
	copyWindow := *window
	out.QueueWindow = &copyWindow

	if queue.Outcome == Unknown || enqueue.Outcome == Unknown {
		out.Gaps = append(out.Gaps, "incomplete_source_evidence")
		return
	}
	if len(queue.Gaps) != 0 || len(enqueue.Gaps) != 0 {
		out.Gaps = append(out.Gaps, "incomplete_source_evidence")
		return
	}
	if !coversWindow(enqueue.intervals, window.From, window.Through) {
		out.Gaps = append(out.Gaps, "non_overlapping_valid_intervals")
		return
	}
	for _, interval := range enqueue.intervals {
		if interval.Delta > 0 && intervalsOverlap(window.From, window.Through, interval.From, interval.Through) {
			// Positive enqueue evidence outside a sustained RUN001 finding does
			// not establish MIX001, but it also cannot produce a false pass.
			if queue.Outcome != Pass {
				out.Gaps = append(out.Gaps, "queue_pressure_not_established")
				return
			}
		}
	}
	out.Outcome = Pass
}

func intervalsOverlap(aFrom, aThrough, bFrom, bThrough time.Time) bool {
	return aFrom.Before(bThrough) && bFrom.Before(aThrough)
}

func coversWindow(intervals []CounterDelta, from, through time.Time) bool {
	if !from.Before(through) {
		return false
	}
	cursor := from
	for _, interval := range intervals {
		if interval.Through.Before(cursor) || interval.Through.Equal(cursor) {
			continue
		}
		if interval.From.After(cursor) {
			return false
		}
		if interval.Through.After(cursor) {
			cursor = interval.Through
		}
		if !cursor.Before(through) {
			return true
		}
	}
	return false
}

func toGapSet(gaps []string) map[string]bool {
	out := make(map[string]bool, len(gaps))
	for _, gap := range gaps {
		if gap != "" {
			out[gap] = true
		}
	}
	return out
}

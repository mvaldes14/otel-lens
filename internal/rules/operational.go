package rules

import (
	"time"

	"github.com/mvaldes14/otel-lens/internal/metrics"
)

// OperationalCheck evaluates the same RUN conditions over stricter standalone
// inspect evidence. It is not input to the legacy severity gate or MIX001.
type OperationalCheck struct {
	ID                 ID
	Role, Transport    string
	Title, Limit, Next string
	Outcome            Outcome
	Targets            []OperationalTarget
	Gaps               []string
}

type OperationalTarget struct {
	Component metrics.OverviewComponent
	Series    int // one-based within this check; zero means no compatible series
	Outcome   Outcome
	Metric    string
	Delta     *CounterDelta
	Pressure  *QueueWindow
	Context   []OperationalContext
	Gaps      []string
}

// OperationalContext describes a separately observed rate or queue change in
// the selected counter interval. It is not a correlation rule.
type OperationalContext struct {
	Kind   metrics.OverviewKind
	Metric string
	Window metrics.OverviewWindow
}

func EvaluateOperational(groups []metrics.OverviewGroup) []OperationalCheck {
	byKind := make(map[metrics.OverviewKind]metrics.OverviewGroup)
	components := make(map[string][]metrics.OverviewComponent)
	seen := make(map[metrics.OverviewComponent]bool)
	for _, g := range groups {
		byKind[g.Kind] = g
		for _, s := range g.Series {
			id := s.Identity.Component()
			if !seen[id] {
				seen[id] = true
				components[g.Role] = append(components[g.Role], id)
			}
		}
	}
	related := indexOperationalContext(groups)
	var out []OperationalCheck
	for _, kind := range []metrics.OverviewKind{metrics.OverviewReceiverRefusals, metrics.ExporterQueue, metrics.OverviewEnqueueFailures, metrics.OverviewSendFailures} {
		g := byKind[kind]
		check := operationalCheck(kind)
		check.Gaps = sortedGapCodes(toGapSet(g.Gaps))
		check.Targets = []OperationalTarget{}
		check.Outcome = Unknown
		covered := make(map[metrics.OverviewComponent]bool)
		allPass := len(g.Series) > 0 && len(g.Gaps) == 0
		for i, s := range g.Series {
			component := s.Identity.Component()
			covered[component] = true
			t := OperationalTarget{Component: component, Series: i + 1, Metric: s.Metric, Outcome: Unknown}
			gaps := toGapSet(s.Gaps)
			switch kind {
			case metrics.ExporterQueue:
				pressure, valid := sustainedOperationalPressure(s.Windows)
				if pressure != nil {
					t.Pressure, t.Outcome = pressure, Finding
				} else if !valid {
					gaps["insufficient_sustained_window"] = true
				}
			default:
				for _, w := range s.Windows {
					if delta := w.Through.Value - w.From.Value; t.Delta == nil || delta > t.Delta.Delta {
						t.Delta = &CounterDelta{From: w.From.At, Through: w.Through.At, Delta: delta}
					}
				}
				if t.Delta != nil && t.Delta.Delta > 0 {
					t.Outcome = Finding
					t.Context = related.find(kind, s.Identity, *t.Delta, gaps)
				}
			}
			if t.Outcome == Finding {
				check.Outcome = Finding
			} else if len(gaps) == 0 && len(check.Gaps) == 0 {
				t.Outcome = Pass
			}
			allPass = allPass && t.Outcome == Pass
			t.Gaps = sortedGapCodes(gaps)
			check.Targets = append(check.Targets, t)
		}
		for _, component := range components[check.Role] {
			if !covered[component] {
				allPass = false
				check.Targets = append(check.Targets, OperationalTarget{
					Component: component, Outcome: Unknown, Gaps: []string{"no_compatible_series_for_component"},
				})
			}
		}
		if allPass {
			check.Outcome = Pass
		}
		out = append(out, check)
	}
	return out
}

func operationalCheck(kind metrics.OverviewKind) OperationalCheck {
	switch kind {
	case metrics.ExporterQueue:
		return OperationalCheck{ID: QueuePressureID, Role: "exporter", Title: "Sustained exporter queue pressure",
			Limit: "Sampled pressure does not establish continuous saturation, pipeline latency, or cause.",
			Next:  "Check this exporter's queue drain and downstream responsiveness before changing queue settings."}
	case metrics.OverviewEnqueueFailures:
		return OperationalCheck{ID: "RUN002", Role: "exporter", Title: "Exporter enqueue failures",
			Limit: "The enqueue delta does not establish cause or final delivery.",
			Next:  "Check this exporter's enqueue errors, queue admission, and downstream drain in this interval."}
	case metrics.OverviewSendFailures:
		return OperationalCheck{ID: "RUN003", Role: "exporter", Title: "Exporter failed send attempts",
			Limit: "Retries may succeed. Failed attempts do not establish permanent loss or sustained degradation.",
			Next:  "Check this exporter's error logs, retry outcomes, and downstream connectivity or rejections in this interval."}
	default:
		return OperationalCheck{ID: "RUN004", Role: "receiver", Transport: "http", Title: "Receiver refusals",
			Limit: "Refusals are distinct from receiver internal failures and do not establish cause or final delivery.",
			Next:  "Check this receiver's errors and limits, upstream retry behavior, and downstream backpressure in this interval."}
	}
}

func sustainedOperationalPressure(windows []metrics.OverviewWindow) (pressure *QueueWindow, valid bool) {
	var run, high QueueWindow
	var found QueueWindow
	for _, w := range windows {
		if !run.Through.Equal(w.From.At) {
			run, high = QueueWindow{}, QueueWindow{}
			growQueueWindow(&run, w.From.At, w.From.Value, w.From.Capacity)
		}
		growQueueWindow(&run, w.Through.At, w.Through.Value, w.Through.Capacity)
		valid = valid || qualifies(run)
		if !atQueuePressure(w.From.Value, w.From.Capacity) || !atQueuePressure(w.Through.Value, w.Through.Capacity) {
			high = QueueWindow{}
			continue
		}
		if high.Observations == 0 {
			growQueueWindow(&high, w.From.At, w.From.Value, w.From.Capacity)
		}
		growQueueWindow(&high, w.Through.At, w.Through.Value, w.Through.Capacity)
		if qualifies(high) && (found.Observations == 0 || found.From.Equal(high.From)) {
			found = high // retain first qualifying streak, including its later consecutive samples
			pressure = &found
		}
	}
	return pressure, valid
}

type operationalContextKey struct {
	kind          metrics.OverviewKind
	identity      metrics.OverviewContextKey
	from, through time.Time
}

type operationalContextIndex map[operationalContextKey]OperationalContext

func indexOperationalContext(groups []metrics.OverviewGroup) operationalContextIndex {
	index := make(operationalContextIndex)
	for _, g := range groups {
		if g.Kind != metrics.ExporterQueue && g.Kind != metrics.ExporterSent && g.Kind != metrics.ReceiverAccepted {
			continue
		}
		for _, s := range g.Series {
			if identity, ok := s.Identity.ContextKey(); ok {
				for _, w := range s.Windows {
					key := operationalContextKey{g.Kind, identity, w.From.At, w.Through.At}
					if _, ambiguous := index[key]; ambiguous {
						index[key] = OperationalContext{} // never choose between candidates
					} else {
						index[key] = OperationalContext{g.Kind, s.Metric, w}
					}
				}
			}
		}
	}
	return index
}

func (index operationalContextIndex) find(kind metrics.OverviewKind, series metrics.OverviewIdentity, delta CounterDelta, gaps map[string]bool) []OperationalContext {
	kinds := []metrics.OverviewKind{metrics.ExporterSent, metrics.ExporterQueue}
	if kind == metrics.OverviewReceiverRefusals {
		kinds = []metrics.OverviewKind{metrics.ReceiverAccepted}
	}
	var out []OperationalContext
	identity, valid := series.ContextKey()
	for _, k := range kinds {
		// All windows use the same ordered scrapes. Equal endpoints ensure
		// both adjacent intervals are valid and overlap in positive time.
		c := index[operationalContextKey{k, identity, delta.From, delta.Through}]
		if !valid || c.Metric == "" {
			gaps[string(k)+"_context_unavailable"] = true
		} else {
			out = append(out, c)
		}
	}
	return out
}

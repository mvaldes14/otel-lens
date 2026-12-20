package report

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/mvaldes14/otel-lens/internal/metrics"
	"github.com/mvaldes14/otel-lens/internal/rules"
)

// An investigation is evidence, not an additional finding. Its window is
// covered by each included counter, with individual deltas on exact queue pairs.
type exporterInvestigation struct {
	inspectWindow
	Component   string                 `json:"component"`
	QueueSeries string                 `json:"queue_series"`
	Scope       string                 `json:"scope"`
	Signal      string                 `json:"signal"`
	Pressure    *rules.QueueWindow     `json:"queue_pressure_window,omitempty"`
	Growth      *overviewInterval      `json:"net_rate_queue_units_per_second,omitempty"`
	Failures    []investigationFailure `json:"failures"`

	primaryPressure *rules.QueueWindow // original finding, for text recommendation deduplication
	componentName   string             // text opt-in only
}

type investigationFailure struct {
	Rule      rules.ID             `json:"rule"`
	Series    string               `json:"rule_series"`
	Unit      string               `json:"unit"`
	Intervals []rules.CounterDelta `json:"intervals"`

	target *rules.CounterTarget // proved series, not its display label
}

type investigationCounter struct {
	rules.CounterReport
	unit string
}

type investigationJoin struct {
	id     rules.ID
	unit   string
	deltas map[inspectWindow]rules.ExporterDelta
}

func projectExporterInvestigations(signal string, queue metrics.OverviewSeries, projected overviewSeries, pressure []rules.QueuePressureTarget, counters []investigationCounter,
	names *metrics.ComponentNameEvidence) []exporterInvestigation {
	pairs := queue.InvestigationQueuePairs()
	if len(pairs) == 0 {
		return nil
	}
	var joins []investigationJoin
	var enqueuePairs []metrics.OverviewWindow
	for _, counter := range counters {
		join := investigationJoin{id: counter.ID, unit: counter.unit, deltas: make(map[inspectWindow]rules.ExporterDelta)}
		for _, d := range counter.ExporterInvestigationDeltas(queue, signal) {
			join.deltas[inspectWindow{d.From, d.Through}] = d
		}
		joins = append(joins, join)
		if counter.ID == "RUN002" {
			// Consecutive matches share an endpoint. Since the counter is
			// unique there, they must come from the same normalized series.
			for _, pair := range pairs {
				if _, ok := join.deltas[queuePairWindow(pair)]; ok {
					enqueuePairs = append(enqueuePairs, pair)
				}
			}
		}
	}
	newGroup := func(window inspectWindow) exporterInvestigation {
		group := exporterInvestigation{inspectWindow: window, Component: projected.Component, QueueSeries: projected.Label, Scope: "exporter", Signal: signal,
			componentName: validComponentName(queue.ComponentID(names, window.From, window.Through))}
		for _, join := range joins {
			if failure, ok := join.failure(window, pairs); ok {
				group.Failures = append(group.Failures, failure)
			}
		}
		return group
	}
	var groups []exporterInvestigation
	for _, target := range pressure {
		for _, w := range target.PressureWindowsForSeries(queue, enqueuePairs) {
			group := newGroup(inspectWindow{w.From, w.Through})
			// Send failures may add context but don't replace the pressure anchor.
			if slices.ContainsFunc(group.Failures, func(f investigationFailure) bool {
				return f.Rule == "RUN002" && f.hasIncrease()
			}) {
				group.Pressure, group.primaryPressure = &w, target.Window
				groups = append(groups, group)
			}
		}
	}
	if growth := projected.Queue.NetRate; growth != nil && growth.Value > 0 {
		group := newGroup(growth.inspectWindow)
		if slices.ContainsFunc(group.Failures, investigationFailure.hasIncrease) {
			// Keep one investigation when the growth pair and all of its failure
			// evidence are already covered by the pressure investigation.
			for i := range groups {
				if groups[i].covers(group.inspectWindow) && groups[i].includesFailures(group.Failures) {
					groups[i].Growth = growth
					return groups
				}
			}
			group.Growth = growth
			groups = append(groups, group)
		}
	}
	return groups
}

func queuePairWindow(pair metrics.OverviewWindow) inspectWindow {
	return inspectWindow{pair.From.At, pair.Through.At}
}

func (j investigationJoin) failure(window inspectWindow, pairs []metrics.OverviewWindow) (investigationFailure, bool) {
	f := investigationFailure{Rule: j.id, Unit: j.unit}
	cursor := window.From
	for _, pair := range pairs {
		p := queuePairWindow(pair)
		if !p.Through.After(window.From) {
			continue
		}
		d, ok := j.deltas[p]
		if !ok || !p.From.Equal(cursor) || p.Through.After(window.Through) || (f.target != nil && f.target != d.Target) {
			break
		}
		f.target, f.Series = d.Target, d.Target.Label
		f.Intervals = append(f.Intervals, d.CounterDelta)
		cursor = p.Through
		if cursor.Equal(window.Through) {
			return f, true
		}
	}
	return investigationFailure{}, false
}

func (f investigationFailure) hasIncrease() bool {
	return slices.ContainsFunc(f.Intervals, func(d rules.CounterDelta) bool { return d.Delta > 0 })
}

func (g exporterInvestigation) covers(window inspectWindow) bool {
	return !g.From.After(window.From) && !g.Through.Before(window.Through)
}

func (g exporterInvestigation) includesFailures(failures []investigationFailure) bool {
	for _, f := range failures {
		// The builder invokes this only after matching the same queue, scope,
		// signal and covering window to the same unique normalized counters.
		if !slices.ContainsFunc(g.Failures, func(included investigationFailure) bool { return included.target == f.target }) {
			return false
		}
	}
	return true
}

func (r InspectOverview) pressureInvestigation(e inspectExporter) int {
	return 1 + slices.IndexFunc(r.ExporterInvestigations, func(g exporterInvestigation) bool {
		return g.primaryPressure == e.Window && g.covers(inspectWindow{e.Window.From, e.Window.Through})
	})
}

func (r InspectOverview) failureInvestigation(s *rules.CounterTarget) int {
	return 1 + slices.IndexFunc(r.ExporterInvestigations, func(g exporterInvestigation) bool {
		return slices.ContainsFunc(g.Failures, func(f investigationFailure) bool {
			return f.target == s && slices.ContainsFunc(f.Intervals, func(d rules.CounterDelta) bool {
				return d.From.Equal(s.Evidence.From) && d.Through.Equal(s.Evidence.Through) && d.Delta == s.Evidence.Delta
			})
		})
	})
}

func writeTerminalInvestigations(out io.Writer, groups []exporterInvestigation) {
	if len(groups) == 0 {
		return
	}
	fmt.Fprintln(out, "\nEXPORTER INVESTIGATIONS")
	for i, g := range groups {
		fmt.Fprintf(out, "  Exporter investigation %d: %s [%s] (exporter scope); %s.\n", i+1, withComponentName(g.Component+" "+g.QueueSeries, g.componentName), g.Signal, terminalWindow(g.inspectWindow))
		if w := g.Pressure; w != nil {
			size := terminalNumber(w.MinSize)
			if w.MinSize != w.MaxSize {
				size += "–" + terminalNumber(w.MaxSize)
			}
			fmt.Fprintf(out, "    Sustained queue pressure (RUN001): %s / %s queue units at %d observations.\n",
				size, terminalNumber(w.Capacity), w.Observations)
		}
		if w := g.Growth; w != nil {
			window := ""
			if !w.From.Equal(g.From) || !w.Through.Equal(g.Through) {
				window = "; " + terminalWindow(w.inspectWindow)
			}
			fmt.Fprintf(out, "    Net queue growth: %s queue units/s%s.\n", terminalSigned(w.Value), window)
		}
		var checks []string
		for _, failure := range g.Failures {
			verb, check := "failed to enqueue", "enqueue errors"
			if failure.Rule == "RUN003" {
				verb, check = "in failed send attempts", "failed send attempts"
			}
			d := failure.Intervals[0]
			qualifier := ""
			if len(failure.Intervals) > 1 {
				for _, other := range failure.Intervals[1:] {
					if other.Delta > d.Delta {
						d = other
					}
				}
				qualifier = " (largest matched interval delta); " + terminalWindow(inspectWindow{d.From, d.Through})
			}
			if d.Delta > 0 {
				checks = append(checks, check)
			}
			fmt.Fprintf(out, "    %s %s %s (%s)%s.\n", terminalNumber(d.Delta), humanCodes([]string{failure.Unit}), verb, failure.Rule, qualifier)
		}
		fmt.Fprintf(out, "    Next: Check exporter throughput and downstream responsiveness; review exporter logs for %s.\n", strings.Join(checks, " and "))
	}
	fmt.Fprintln(out, "  Matched observations do not establish cause or final delivery.")
}

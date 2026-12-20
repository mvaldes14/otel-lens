package report

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/mvaldes14/otel-lens/internal/rules"
)

type terminalLimit struct {
	scope, state, reason string
}

type coverageTarget struct {
	label, signal string
}

func formatCoverageTargets(targets []coverageTarget) string {
	var labels []string
	signals := make(map[string][]string)
	for _, target := range targets {
		if _, ok := signals[target.label]; !ok {
			labels = append(labels, target.label)
		}
		signals[target.label] = append(signals[target.label], target.signal)
	}
	for i, label := range labels {
		group := strings.Join(signals[label], ", ")
		switch {
		case label == "":
			labels[i] = group
		case group != "":
			labels[i] += " (" + group + ")"
		}
	}
	return strings.Join(labels, "; ")
}

// Keep rule coverage separate from observed measurements. A check can have a
// finding and still have unmeasured targets or interrupted intervals.
func (r InspectOverview) writeTerminalCoverage(out io.Writer, verbose bool) {
	fmt.Fprintln(out, "\nCOVERAGE LIMITATIONS")
	if verbose {
		fmt.Fprintf(out, "  Observed: %s.\n", terminalWindow(r.Window))
		fmt.Fprintf(out, "  Source: %s", humanCodes([]string{r.Source.Metadata}))
		if r.Source.Release != "" {
			fmt.Fprintf(out, " (%s)", r.Source.Release)
		}
		fmt.Fprintf(out, "; release claim %s.\n", humanCodes([]string{r.Source.Claim}))
	}
	if len(r.Coverage.CollectionGaps) != 0 {
		var gaps []string
		for _, status := range slices.Sorted(maps.Keys(r.Coverage.CollectionGaps)) {
			gaps = append(gaps, fmt.Sprintf("%s: %d", humanCodes([]string{string(status)}), r.Coverage.CollectionGaps[status]))
		}
		fmt.Fprintf(out, "  Partial collection; scrape gaps: %s.\n", strings.Join(gaps, ", "))
	}

	checks := slices.Concat(r.CounterRules, r.ExporterFailureRules, r.ReceiverRefusalRules)
	limits := make(map[terminalLimit][]coverageTarget)
	var order []terminalLimit
	add := func(scope string, target coverageTarget, state string, gaps []string) {
		for _, gap := range gaps {
			key := terminalLimit{scope, state, gap}
			if len(limits[key]) == 0 {
				order = append(order, key)
			}
			if !slices.Contains(limits[key], target) {
				limits[key] = append(limits[key], target)
			}
		}
	}
	addCheck := func(scope string, target coverageTarget, outcome rules.Outcome, gaps []string) {
		state := "partial"
		if outcome == rules.Unknown {
			state = "unknown"
			if len(gaps) == 0 {
				gaps = []string{"insufficient_evidence"}
			}
		}
		add(scope, target, state, gaps)
	}
	for _, check := range r.terminalPressureChecks() {
		label := coverageTarget{signal: check.Signal}
		if len(check.Gaps) != 0 || len(check.Exporters) == 0 {
			addCheck("Queue pressure check", label, check.Rule.Outcome, check.Gaps)
		}
		for _, target := range check.Exporters {
			if len(target.Gaps) != 0 {
				addCheck("Queue pressure check", label, check.Rule.Outcome, target.Gaps)
			}
		}
	}
	for _, check := range checks {
		target := coverageTarget{strings.ToLower(check.Title), counterSignal(check)}
		if len(check.Gaps) != 0 || len(check.Series) == 0 {
			addCheck("Counter checks", target, check.Outcome, check.Gaps)
		}
		for _, s := range check.Series {
			if len(s.Gaps) != 0 {
				addCheck("Counter checks", target, check.Outcome, s.Gaps)
			}
		}
	}
	var stale, unverified bool
	groups := slices.Concat(r.OperationalOverview.Groups, r.OperationalOverview.ProcessorItemRates, r.OperationalOverview.BatchObservations)
	for _, g := range groups {
		scope, label := measurementScope(g)
		target := coverageTarget{strings.TrimSpace(strings.TrimPrefix(label, g.Signal)), g.Signal}
		state := "unknown"
		if slices.ContainsFunc(g.Series, observedTerminalSeries) {
			state = "partial"
		}
		for _, gap := range g.Gaps {
			switch gap {
			case "source_continuity_unverified":
				unverified = true
			case "incomplete_collection":
				// Shown once above; exact scope remains in verbose detail.
			case "no_compatible_series":
				if slices.Contains(g.Gaps, "missing_metric_family") || slices.Contains(g.Gaps, "missing_signal_series") {
					continue // Prefer the more specific reason.
				}
				fallthrough
			default:
				add(scope, target, state, []string{gap})
			}
		}
		for _, s := range g.Series {
			for _, gap := range s.Gaps {
				if gap == "newer_evidence_unavailable" {
					stale = true
					continue // Shown on the measurement, if present.
				}
				add(scope, target, state, []string{gap})
			}
		}
	}
	durationNext, durationStale, durationUnverified := processorDurationLimits(r.OperationalOverview.ProcessorDuration, add)
	batchNext, batchStale, batchUnverified := batchSizeLimits(r.OperationalOverview.BatchSizeDistributions, add)
	stale, unverified = stale || durationStale || batchStale, unverified || durationUnverified || batchUnverified
	for _, key := range order {
		fmt.Fprintf(out, "  %s %s (%s): %s.\n", key.scope, key.state, humanCodes([]string{key.reason}), formatCoverageTargets(limits[key]))
	}
	if stale {
		fmt.Fprintln(out, "  * Older evidence; newer compatible measurements were unavailable.")
	}
	if unverified {
		fmt.Fprintln(out, "  Source continuity unverified. Sample a single Collector directly.")
	}
	fmt.Fprintln(out, "  — means unavailable, not zero. Enforced resource limits are unknown.")
	fmt.Fprintln(out, "  Pipeline identity unverified.")
	fmt.Fprintln(out, "  Other stage latency and request/batch/wire size not measured.")
	if durationNext {
		fmt.Fprintln(out, "  "+processorDurationNext)
	}
	if batchNext {
		fmt.Fprintln(out, "  "+batchSizeNext)
	}
	if verbose {
		r.writeTerminalCoverageDetail(out, checks, groups)
		writeTerminalProcessorDurationCoverageDetail(out, r.OperationalOverview.ProcessorDuration)
		writeTerminalBatchSizeCoverageDetail(out, r.OperationalOverview.BatchSizeDistributions)
	} else {
		fmt.Fprintln(out, "  Use --verbose for exact windows and per-series coverage.")
	}
}

func (r InspectOverview) terminalPressureChecks() []inspectSignalQueuePressure {
	checks := []inspectSignalQueuePressure{{Signal: "logs", Rule: r.Rule, Gaps: r.Coverage.Gaps, Exporters: r.Exporters}}
	for _, signal := range []string{"metrics", "traces"} {
		i := slices.IndexFunc(r.QueuePressureBySignal, func(c inspectSignalQueuePressure) bool { return c.Signal == signal })
		if i >= 0 {
			checks = append(checks, r.QueuePressureBySignal[i])
		} else {
			checks = append(checks, inspectSignalQueuePressure{Signal: signal, Rule: inspectRule{ID: rules.QueuePressureID, Outcome: rules.Unknown},
				Gaps: []string{"no_queue_target_identified"}})
		}
	}
	return checks
}

func (r InspectOverview) writeTerminalCoverageDetail(out io.Writer, counters []inspectCounterRule, groups []overviewGroup) {
	fmt.Fprintln(out, "\nCHECK COVERAGE DETAILS (pass is specific to the sampled check)")
	for _, c := range r.terminalPressureChecks() {
		writeTerminalCheck(out, "  ", fmt.Sprintf("Queue pressure [%s] (%s)", c.Signal, c.Rule.ID), string(c.Rule.Outcome), c.Gaps)
		for _, e := range c.Exporters {
			label := "rule-local target " + strings.TrimPrefix(e.Label, "exporter#")
			writeTerminalCheck(out, "    ", label, string(e.Outcome), e.Gaps)
		}
	}
	for _, c := range counters {
		writeTerminalCheck(out, "  ", fmt.Sprintf("%s [%s] (%s)", c.Title, counterSignal(c), c.ID), string(c.Outcome), c.Gaps)
		for _, s := range c.Series {
			writeTerminalCheck(out, "    ", terminalCounterTarget(c, s, r.componentNames), string(s.Outcome), s.Gaps)
		}
	}
	fmt.Fprintln(out, "\nMEASUREMENT COVERAGE DETAILS")
	for _, g := range groups {
		scope, label := measurementScope(g)
		if len(g.Gaps) != 0 {
			writeTerminalCheck(out, "  ", scope+" / "+label, "", g.Gaps)
		}
		for _, s := range g.Series {
			if len(s.Gaps) != 0 || !observedTerminalSeries(s) {
				writeTerminalCheck(out, "    ", scope+" / "+label+" / "+terminalSeriesLabel(s), s.State, s.Gaps)
			}
		}
	}
}

func writeTerminalCheck(out io.Writer, indent, label, state string, gaps []string) {
	fmt.Fprintf(out, "%s%s:", indent, label)
	if state != "" {
		fmt.Fprintf(out, " %s", state)
	}
	if len(gaps) != 0 {
		if state != "" {
			fmt.Fprint(out, ";")
		}
		fmt.Fprintf(out, " %s", humanCodes(gaps))
	}
	fmt.Fprintln(out)
}

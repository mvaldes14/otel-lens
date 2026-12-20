package report

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/mvaldes14/otel-lens/internal/metrics"
	"github.com/mvaldes14/otel-lens/internal/rules"
)

const (
	queueScope      = "Exporter queues"
	inFlightScope   = "In-flight requests"
	throughputScope = "Throughput"
	processorScope  = "Processor helper rates"
	processScope    = "Process (instance scope)"
)

func measurementScope(g overviewGroup) (scope, label string) {
	switch g.Kind {
	case metrics.ExporterQueue, metrics.ExporterMetricsQueue, metrics.ExporterTracesQueue:
		return queueScope, g.Signal
	case metrics.ExporterInFlight, metrics.ExporterMetricsInFlight, metrics.ExporterTracesInFlight:
		return inFlightScope, g.Signal
	case metrics.ReceiverAccepted, metrics.ReceiverAcceptedPoints, metrics.ReceiverAcceptedSpans:
		return throughputScope, g.Signal + " accepted"
	case metrics.ExporterSent, metrics.ExporterSentPoints, metrics.ExporterSentSpans:
		return throughputScope, g.Signal + " sent"
	case metrics.ProcessorIncoming:
		return processorScope, g.Signal + " incoming"
	case metrics.ProcessorOutgoing:
		return processorScope, g.Signal + " outgoing"
	case metrics.BatchTimeoutTrigger:
		return batchScope, "Timeout-path sends"
	case metrics.BatchSizeTrigger:
		return batchScope, "Size-path sends"
	case metrics.BatchMetadataCardinality:
		return batchScope, "Metadata cardinality"
	case metrics.ProcessCPU:
		return processScope, "CPU"
	case metrics.ProcessRSS:
		return processScope, "RSS"
	case metrics.ProcessHeap:
		return processScope, "Go heap"
	case metrics.ProcessUptime:
		return processScope, "Uptime"
	case metrics.ProcessAllocRate:
		return processScope, "Heap allocation"
	default:
		name, _ := overviewDescription(g.Kind)
		return processScope, name
	}
}

func (r InspectOverview) writeTerminalMeasurements(out io.Writer, verbose bool) bool {
	groups := slices.Concat(r.OperationalOverview.Groups, r.OperationalOverview.ProcessorItemRates, r.OperationalOverview.BatchObservations)
	hasObservation := r.QueueContext != nil || len(r.ExporterInvestigations) != 0
	for _, scope := range []string{queueScope, inFlightScope, throughputScope, processorScope, batchScope, processScope} {
		opened := false
		for _, g := range groups {
			section, label := measurementScope(g)
			if scope != section || !slices.ContainsFunc(g.Series, observedTerminalSeries) {
				continue
			}
			if !opened {
				fmt.Fprintf(out, "\n%s\n", scope)
				opened, hasObservation = true, true
			}
			switch scope {
			case throughputScope, processorScope:
				writeTerminalRates(out, g, label, verbose)
			default:
				for _, s := range g.Series {
					if !observedTerminalSeries(s) {
						continue // Unknown series are accounted for under coverage.
					}
					switch scope {
					case queueScope:
						writeTerminalQueue(out, g, s, verbose)
					case inFlightScope:
						fmt.Fprintf(out, "  %s [%s]: %s%s\n", terminalSeriesLabel(s), g.Signal,
							formatOverviewValue(s.Instant.Value, g.Unit)+staleMark(s), terminalAt(s.Instant.At, verbose))
					case batchScope:
						writeTerminalBatch(out, label, s, verbose)
					case processScope:
						name := label
						if len(g.Series) > 1 || verbose {
							name += " " + s.Label
						}
						writeTerminalProcess(out, name, g, s, verbose, r.OperationalOverview.ProcessBudgets != nil)
					}
				}
			}
		}
		if opened {
			switch scope {
			case queueScope:
				fmt.Fprintln(out, "  Queue units do not identify the configured sizer.")
			case inFlightScope:
				fmt.Fprintln(out, "  Separate gauge; includes retry backoff.")
			case throughputScope:
				fmt.Fprintln(out, "  Rates are independent; accepted and sent are not paired.")
			case processorScope:
				fmt.Fprintln(out, "  Directions are independent. Unlisted processors are unmeasured.")
			case batchScope:
				writeTerminalBatchGuide(out)
			}
		}
		if scope == processorScope {
			hasObservation = writeTerminalProcessorDuration(out, r.OperationalOverview.ProcessorDuration, verbose) || hasObservation
		}
	}
	hasObservation = writeTerminalBatchSizes(out, r.OperationalOverview.BatchSizeDistributions, verbose) || hasObservation
	if !verbose && r.writeTerminalZeroCounters(out) {
		hasObservation = true
	}
	if b := r.OperationalOverview.ProcessBudgets; b != nil {
		if b.CPUCores > 0 {
			writeTerminalBudgetInput(out, "CPU", formatOverviewValue(b.CPUCores, "cores"), b.CPUGap)
		}
		if b.MemoryBytes > 0 {
			writeTerminalBudgetInput(out, "RSS", formatOverviewValue(float64(b.MemoryBytes), "bytes"), b.MemoryGap)
		}
	}
	return hasObservation
}

func observedTerminalSeries(s overviewSeries) bool {
	return s.Queue != nil || s.Instant != nil || s.Rate != nil || s.Delta != nil
}

func writeTerminalQueue(out io.Writer, g overviewGroup, s overviewSeries, verbose bool) {
	q := s.Queue
	fmt.Fprintf(out, "  %s [%s]: %s (%s/%s)%s%s", terminalSeriesLabel(s), g.Signal, terminalPercent(q.OccupancyPercent),
		terminalNumber(q.Size), terminalNumber(q.Capacity), staleMark(s), terminalAt(q.At, verbose))
	if !verbose {
		if q.NetRate != nil {
			fmt.Fprintf(out, "; net %s queue units/s%s\n", terminalSigned(q.NetRate.Value), staleMark(s))
		} else {
			fmt.Fprintf(out, "; net change %s\n", unavailable)
		}
	} else if q.NetRate != nil {
		fmt.Fprintln(out)
		fmt.Fprintf(out, "    Net change: %s queue units/s%s%s\n", terminalSigned(q.NetRate.Value), staleMark(s),
			terminalIntervalSpan(q.NetRate.inspectWindow, verbose))
	} else {
		fmt.Fprintf(out, "\n    Net change: %s\n", unavailable)
	}
	if verbose && q.Trend != nil {
		fmt.Fprintf(out, "    Occupancy change: %s percentage points%s%s\n", terminalSigned(q.Trend.Value), staleMark(s),
			terminalIntervalSpan(q.Trend.inspectWindow, true))
	}
	if f := q.Failures; f != nil {
		fmt.Fprintf(out, "    Log records in same interval: %s enqueue failed; %s in failed sends\n", terminalDelta(f.Enqueue), terminalDelta(f.Send))
	}
	if q.SecondsToFull != nil {
		fmt.Fprintf(out, "    Estimated full in %ss from sample, if growth continues.\n", terminalNumber(*q.SecondsToFull))
	}
}

func writeTerminalRates(out io.Writer, g overviewGroup, label string, verbose bool) {
	if !verbose && len(g.Series) > 1 && !slices.ContainsFunc(g.Series, func(s overviewSeries) bool { return s.componentName != "" }) {
		// Counts describe evidence availability, not combined rates. Do not
		// choose a representative series or combine independent observations.
		var measured, zero, stale int
		for _, s := range g.Series {
			if s.Rate != nil {
				measured++
				if s.Rate.Value == 0 {
					zero++
				}
				if s.stale() {
					stale++
				}
			}
		}
		fmt.Fprintf(out, "  %s: %d measured series (%d with zero rate", label, measured, zero)
		if stale > 0 {
			fmt.Fprintf(out, "; %d older*", stale)
		}
		fmt.Fprintln(out, "); see --verbose")
		return
	}
	for _, s := range g.Series {
		if s.Rate == nil {
			continue
		}
		fmt.Fprintf(out, "  %s (%s): %s %s%s%s\n", label, terminalSeriesLabel(s), terminalNumber(s.Rate.Value), humanCodes([]string{g.Unit}),
			staleMark(s), terminalIntervalSpan(s.Rate.inspectWindow, verbose))
	}
}

func writeTerminalProcess(out io.Writer, name string, g overviewGroup, s overviewSeries, verbose, hasBudgets bool) {
	mark := staleMark(s)
	if !verbose && !hasBudgets && (g.Kind == metrics.ProcessCPU || g.Kind == metrics.ProcessRSS) {
		if g.Kind == metrics.ProcessCPU {
			fmt.Fprintf(out, "  %s: %s%s latest", name, formatOverviewValue(s.Rate.Value, g.Unit), mark)
			if avg := s.CPUAverage; avg != nil {
				fmt.Fprintf(out, "; %s%s average", formatOverviewValue(avg.Value, g.Unit), mark)
			}
			if peak := s.CPUPeak; peak != nil {
				fmt.Fprintf(out, "; %s%s sampled interval peak", formatOverviewValue(peak.Value, g.Unit), mark)
			}
		} else {
			fmt.Fprintf(out, "  %s: %s%s", name, formatOverviewValue(s.Instant.Value, g.Unit), mark)
			if change := s.RSSGrowth; change != nil {
				fmt.Fprintf(out, "; %s%s net change over %s", terminalSignedResource(change.Value, g.Unit), mark, terminalSpan(change.inspectWindow))
			}
			if peak := s.RSSPeak; peak != nil {
				fmt.Fprintf(out, "; %s%s sampled peak", formatOverviewValue(peak.Value, g.Unit), mark)
			}
		}
		fmt.Fprintln(out)
		return
	}
	latest := ""
	if g.Kind == metrics.ProcessCPU {
		latest = " latest"
	}
	if s.Rate != nil {
		fmt.Fprintf(out, "  %s: %s%s%s%s\n", name, formatOverviewValue(s.Rate.Value, g.Unit), mark, latest, terminalIntervalSpan(s.Rate.inspectWindow, verbose))
	} else {
		fmt.Fprintf(out, "  %s: %s%s%s\n", name, formatOverviewValue(s.Instant.Value, g.Unit), mark, terminalAt(s.Instant.At, verbose))
	}
	writeTerminalProcessWindow(out, "Average", s.CPUAverage, g.Unit, mark, false, verbose)
	writeTerminalProcessWindow(out, "Sampled interval peak", s.CPUPeak, g.Unit, mark, false, verbose)
	writeTerminalProcessWindow(out, "Change", s.RSSGrowth, g.Unit, mark, true, verbose)
	if s.RSSPeak != nil {
		writeTerminalProcessWindow(out, "Sampled peak", &s.RSSPeak.overviewInterval, g.Unit, mark, false, verbose)
		if verbose && !s.RSSPeak.From.Equal(s.RSSPeak.Through) {
			fmt.Fprintf(out, "      Peak captured at %s\n", overviewTime(s.RSSPeak.At))
		}
	}
}

func writeTerminalProcessWindow(out io.Writer, name string, observation *overviewInterval, unit, mark string, signed, verbose bool) {
	if observation == nil {
		return
	}
	value := formatOverviewValue(observation.Value, unit)
	if signed {
		value = terminalSignedResource(observation.Value, unit)
	}
	fmt.Fprintf(out, "    %s: %s%s%s\n", name, value, mark, terminalIntervalSpan(observation.inspectWindow, verbose))
	if budget := observation.Budget; budget != nil {
		percent, headroom := unavailable, unavailable
		if budget.UsedPercent != nil {
			percent = terminalPercent(*budget.UsedPercent)
			if percent == "100%" {
				if strings.HasPrefix(budget.Headroom.String(), "-") {
					percent = ">100%"
				} else if budget.Headroom != "0" {
					percent = "<100%"
				}
			}
		}
		if value, err := budget.Headroom.Float64(); err == nil {
			headroom = terminalSignedResource(value, unit)
		}
		fmt.Fprintf(out, "      %s of budget · %s headroom\n", percent, headroom)
	}
}

func terminalSignedResource(value float64, unit string) string {
	if value < 0 {
		return "-" + formatOverviewValue(-value, unit)
	}
	if value > 0 {
		return "+" + formatOverviewValue(value, unit)
	}
	return formatOverviewValue(0, unit)
}

func writeTerminalBudgetInput(out io.Writer, name, value, gap string) {
	fmt.Fprintf(out, "  %s process budget (user-supplied): %s", name, value)
	if gap != "" {
		fmt.Fprintf(out, "; comparison unavailable (%s)", humanCodes([]string{gap}))
	}
	fmt.Fprintln(out)
}

func terminalDelta(delta *rules.CounterDelta) string {
	if delta == nil {
		return unavailable
	}
	return terminalNumber(delta.Delta)
}

func terminalAt(at time.Time, verbose bool) string {
	if verbose {
		return " · at " + overviewTime(at)
	}
	return ""
}

func terminalIntervalSpan(w inspectWindow, verbose bool) string {
	if w.From.Equal(w.Through) {
		return terminalAt(w.Through, verbose)
	}
	if verbose {
		return " · " + terminalWindow(w)
	}
	return " · over " + terminalSpan(w)
}

func (r InspectOverview) writeTerminalZeroCounters(out io.Writer) bool {
	var zero []coverageTarget
	for _, c := range slices.Concat(r.CounterRules, r.ExporterFailureRules, r.ReceiverRefusalRules) {
		if slices.ContainsFunc(c.Series, func(s rules.CounterTarget) bool { return s.Evidence != nil && s.Evidence.Delta == 0 }) {
			zero = append(zero, coverageTarget{strings.ToLower(c.Title), counterSignal(c)})
		}
	}
	if len(zero) == 0 {
		return false
	}
	fmt.Fprintf(out, "\n  Zero counter change (some series): %s.\n", formatCoverageTargets(zero))
	return true
}

func (r InspectOverview) writeTerminalCheckEvidence(out io.Writer) bool {
	var details strings.Builder
	writeTerminalCheckWindows(&details, r)
	if details.Len() == 0 {
		return false
	}
	fmt.Fprintln(out, "\nSampled check evidence")
	fmt.Fprint(out, details.String())
	return true
}

func writeTerminalCheckWindows(out io.Writer, r InspectOverview) {
	for _, c := range r.terminalPressureChecks() {
		for _, e := range c.Exporters {
			label := strings.TrimPrefix(e.Label, "exporter#")
			fmt.Fprintf(out, "  Queue pressure [%s], rule-local target %s (%s): %d valid %s\n", c.Signal, label, c.Rule.ID,
				e.Valid, plural(e.Valid, "observation"))
			if p := e.Latest; p != nil {
				fmt.Fprintf(out, "    Latest: %s/%s queue units at %s\n", terminalNumber(p.Size), terminalNumber(p.Capacity), overviewTime(p.At))
			}
			if w := e.Window; w != nil {
				fmt.Fprintf(out, "    Evaluated: %s–%s / %s queue units at %d observations; %s\n",
					terminalNumber(w.MinSize), terminalNumber(w.MaxSize), terminalNumber(w.Capacity), w.Observations,
					terminalWindow(inspectWindow{w.From, w.Through}))
			}
		}
	}
	for _, c := range slices.Concat(r.CounterRules, r.ExporterFailureRules, r.ReceiverRefusalRules) {
		for _, s := range c.Series {
			if d := s.Evidence; d != nil {
				fmt.Fprintf(out, "  %s [%s], rule-local %s (%s): %d valid %s\n", c.Title, counterSignal(c), terminalCounterTarget(c, s, r.componentNames), c.ID,
					s.ValidIntervals, plural(s.ValidIntervals, "interval"))
				change := terminalSigned(d.Delta)
				if d.Delta == 0 {
					change = "observed zero change in"
				}
				fmt.Fprintf(out, "    %s %s; %s\n", change, humanCodes([]string{c.Units}), terminalWindow(inspectWindow{d.From, d.Through}))
			}
		}
	}
	for i, g := range r.ExporterInvestigations {
		for _, f := range g.Failures {
			if len(f.Intervals) <= 1 {
				continue // Exact interval already displayed with the investigation.
			}
			fmt.Fprintf(out, "  Exporter investigation %d (%s), matched %s deltas:\n", i+1, f.Rule, humanCodes([]string{f.Unit}))
			for _, d := range f.Intervals {
				fmt.Fprintf(out, "    %s; %s\n", terminalSigned(d.Delta), terminalWindow(inspectWindow{d.From, d.Through}))
			}
		}
	}
}

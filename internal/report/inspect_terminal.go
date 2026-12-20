package report

import (
	"bytes"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/mvaldes14/otel-lens/internal/metrics"
	"github.com/mvaldes14/otel-lens/internal/rules"
)

const unavailable = "—"

// Text is the triage-first projection of standalone inspect. The legacy
// Inspect projection remains the runtime section of diagnose.
func (r InspectOverview) Text() []byte {
	var out bytes.Buffer
	findings := r.terminalFindings()
	fmt.Fprintf(&out, "OTEL LENS / INSPECT    %s observed · %d usable %s\n", terminalSpan(r.Window), r.Coverage.UsableSamples,
		plural(r.Coverage.UsableSamples, "sample"))
	if len(findings) == 0 {
		fmt.Fprintln(&out, "No findings in sampled evidence; this is not a health assessment.")
	} else {
		if len(findings) == 1 {
			fmt.Fprintln(&out, "1 finding requires attention")
		} else {
			fmt.Fprintf(&out, "%d findings require attention\n", len(findings))
		}
		writeTerminalInvestigations(&out, r.ExporterInvestigations)
		fmt.Fprintln(&out, "\nFINDINGS")
		for _, f := range findings {
			fmt.Fprintf(&out, "  %s  %s\n    %s\n", f.rule, f.title, f.evidence)
			if f.next != "" {
				fmt.Fprintf(&out, "    Next: %s\n", f.next)
			}
		}
	}

	writeTerminalQueueContext(&out, r.QueueContext)
	groups := make(map[metrics.OverviewKind]overviewGroup)
	for _, g := range r.OperationalOverview.Groups {
		groups[g.Kind] = g
	}
	writeTerminalExporters(&out, groups)
	writeTerminalThroughput(&out, groups)
	writeTerminalProcessors(&out, r.OperationalOverview.ProcessorItemRates)
	writeTerminalProcess(&out, groups, r.OperationalOverview.ProcessBudgets)
	r.writeTerminalCoverage(&out)
	return out.Bytes()
}

type terminalFinding struct {
	rule, title, evidence, next string
}

func (r InspectOverview) terminalFindings() []terminalFinding {
	findings := r.appendQueueFindings(nil, r.Rule, r.Exporters)
	for _, check := range r.QueuePressureBySignal {
		findings = r.appendQueueFindings(findings, check.Rule, check.Exporters)
	}
	for _, rule := range slices.Concat(r.CounterRules, r.ExporterFailureRules, r.ReceiverRefusalRules) {
		for i := range rule.Series {
			s := &rule.Series[i]
			if s.Outcome != rules.Finding || s.Evidence == nil {
				continue
			}
			verb := "refused"
			switch rule.ID {
			case "RUN002":
				verb = "failed to enqueue"
			case "RUN003":
				verb = "in failed send attempts"
			}
			title := rule.Title
			if rule.Signal != "" {
				title += " [" + rule.Signal + "]"
			}
			target := terminalCounterTarget(rule, *s)
			d := s.Evidence
			next := rule.Recommendation
			if r.groupedFailure(s) {
				next = ""
			}
			findings = append(findings, terminalFinding{
				rule: string(rule.ID), title: fmt.Sprintf("%s (%s scope; rule-local %s)", title, rule.Scope, target),
				evidence: fmt.Sprintf("%s %s %s; %s.", terminalNumber(d.Delta), strings.ReplaceAll(rule.Units, "_", " "), verb,
					terminalWindow(inspectWindow{d.From, d.Through})),
				next: next,
			})
		}
	}
	return findings
}

func terminalCounterTarget(rule inspectCounterRule, target rules.CounterTarget) string {
	if rule.Signal == "" {
		return target.Label
	}
	label := target.Component + " " + target.Label
	if name := rule.componentNames[target.Component]; name != "" {
		label += fmt.Sprintf(" (%q)", name)
	}
	return label
}

func (r InspectOverview) appendQueueFindings(findings []terminalFinding, rule inspectRule, exporters []inspectExporter) []terminalFinding {
	for _, e := range exporters {
		if e.Outcome != rules.Finding || e.Window == nil {
			continue
		}
		target := "Exporter queue (RUN001 target " + strings.TrimPrefix(e.Label, "exporter#") + ")"
		if s, ok := r.queueFindingSeries[queueFindingKey{e.Signal, e.Label}]; ok {
			target = s.Component + " " + s.Label
		}
		w := e.Window
		occupancy := terminalPercent(100 * (w.MinSize / w.Capacity))
		if w.MinSize != w.MaxSize {
			occupancy += "–" + terminalPercent(100*(w.MaxSize/w.Capacity))
		}
		occupancy += " occupied"
		if e.Signal != "logs" {
			sizes := terminalNumber(w.MinSize)
			if w.MinSize != w.MaxSize {
				sizes += "–" + terminalNumber(w.MaxSize)
			}
			occupancy += fmt.Sprintf(" (%s/%s %s)", sizes, terminalNumber(w.Capacity), rule.Units)
		}
		window := inspectWindow{w.From, w.Through}
		next := rule.Recommendation
		if r.groupedPressure(e) {
			next = ""
		}
		findings = append(findings, terminalFinding{
			rule: string(rule.ID), title: target + " [" + e.Signal + "]: sustained queue pressure",
			evidence: fmt.Sprintf("%s at %d observations over %s (threshold ≥%d%% for ≥%ds); %s.", occupancy,
				w.Observations, terminalSpan(window), rule.ThresholdPct, rule.MinSeconds, terminalWindow(window)),
			next: next,
		})
	}
	return findings
}

func writeTerminalExporters(out io.Writer, groups map[metrics.OverviewKind]overviewGroup) {
	fmt.Fprintln(out, "\nEXPORTERS")
	w := tabwriter.NewWriter(out, 0, 0, 3, ' ', 0)
	fmt.Fprintln(w, "  Component / series\tSignal\tQueue\tNet units/s\tEnqueue fail¹\tSend fail¹")
	var estimated []string
	for _, kind := range []metrics.OverviewKind{metrics.ExporterQueue, metrics.ExporterMetricsQueue, metrics.ExporterTracesQueue} {
		g := groups[kind]
		if len(g.Series) == 0 {
			fmt.Fprintf(w, "  %s\t%s\t%s\t%s\t%s\t%s\n", unavailable, g.Signal, unavailable, unavailable, unavailable, unavailable)
		}
		for _, s := range g.Series {
			queue, trend, enqueue, send := unavailable, unavailable, unavailable, unavailable
			if q := s.Queue; q != nil {
				queue = fmt.Sprintf("%s (%s/%s)%s", terminalPercent(q.OccupancyPercent), terminalNumber(q.Size), terminalNumber(q.Capacity), staleMark(s))
				if q.NetRate != nil {
					trend = terminalSigned(q.NetRate.Value)
				}
				if q.Failures != nil {
					enqueue, send = terminalDelta(q.Failures.Enqueue), terminalDelta(q.Failures.Send)
				}
				if q.SecondsToFull != nil {
					estimated = append(estimated, fmt.Sprintf("  %s %s [%s]: estimated full in %ss from sample, if growth continues.",
						s.Component, s.Label, g.Signal, terminalNumber(*q.SecondsToFull)))
				}
			}
			fmt.Fprintf(w, "  %s %s\t%s\t%s\t%s\t%s\t%s\n", s.Component, s.Label, g.Signal, queue, trend, enqueue, send)
		}
	}
	_ = w.Flush()
	fmt.Fprintln(out, "  ¹ Log-record deltas over the same queue interval; not summed or evidence of final delivery.")
	for _, note := range estimated {
		fmt.Fprintln(out, note)
	}
	fmt.Fprintln(out, "  In flight (separate gauge; includes retry backoff):")
	var missing []string
	for _, kind := range []metrics.OverviewKind{metrics.ExporterInFlight, metrics.ExporterMetricsInFlight, metrics.ExporterTracesInFlight} {
		g := groups[kind]
		if len(g.Series) == 0 {
			missing = append(missing, g.Signal)
			continue
		}
		for _, s := range g.Series {
			fmt.Fprintf(out, "    %s %s [%s]: %s\n", s.Component, s.Label, g.Signal, terminalInstant(s, g.Unit))
		}
	}
	if len(missing) > 0 {
		fmt.Fprintf(out, "    %s: %s\n", strings.Join(missing, ", "), unavailable)
	}
}

func writeTerminalThroughput(out io.Writer, groups map[metrics.OverviewKind]overviewGroup) {
	fmt.Fprintln(out, "\nTHROUGHPUT")
	w := tabwriter.NewWriter(out, 0, 0, 3, ' ', 0)
	fmt.Fprintln(w, "  Signal\tAccepted/s\tSent/s")
	var details []string
	for _, pair := range []struct {
		signal string
		a, b   metrics.OverviewKind
	}{
		{"Logs (records)", metrics.ReceiverAccepted, metrics.ExporterSent},
		{"Metrics (points)", metrics.ReceiverAcceptedPoints, metrics.ExporterSentPoints},
		{"Traces (spans)", metrics.ReceiverAcceptedSpans, metrics.ExporterSentSpans},
	} {
		fmt.Fprintf(w, "  %s\t%s\t%s\n", pair.signal, terminalRateCell(groups[pair.a]), terminalRateCell(groups[pair.b]))
		for _, kind := range []metrics.OverviewKind{pair.a, pair.b} {
			g := groups[kind]
			if len(g.Series) < 2 {
				continue
			}
			title, _ := overviewDescription(kind)
			for _, s := range g.Series {
				value := unavailable
				if s.Rate != nil {
					value = formatOverviewValue(s.Rate.Value, g.Unit) + staleMark(s)
				}
				details = append(details, fmt.Sprintf("  %s · %s %s: %s", title, s.Component, s.Label, value))
			}
		}
	}
	_ = w.Flush()
	for _, detail := range details {
		fmt.Fprintln(out, detail)
	}
	fmt.Fprintln(out, "  Rates use independent scrape intervals; accepted and sent are not paired.")
}

func terminalRateCell(g overviewGroup) string {
	if n := len(g.Series); n > 1 {
		return fmt.Sprintf("%d series", n)
	}
	if len(g.Series) == 1 && g.Series[0].Rate != nil {
		return terminalNumber(g.Series[0].Rate.Value) + staleMark(g.Series[0])
	}
	return unavailable
}

func writeTerminalProcess(out io.Writer, groups map[metrics.OverviewKind]overviewGroup, budgets *overviewProcessBudgets) {
	fmt.Fprintln(out, "\nPROCESS (instance scope)")
	w := tabwriter.NewWriter(out, 0, 0, 3, ' ', 0)
	for _, field := range []struct {
		kind metrics.OverviewKind
		name string
	}{
		{metrics.ProcessCPU, "CPU"}, {metrics.ProcessRSS, "RSS"}, {metrics.ProcessHeap, "Go heap"},
		{metrics.ProcessUptime, "Uptime"}, {metrics.ProcessAllocRate, "Heap allocation"},
	} {
		g := groups[field.kind]
		if len(g.Series) == 0 {
			fmt.Fprintf(w, "  %s\t%s\n", field.name, unavailable)
		}
		for _, s := range g.Series {
			value := terminalInstant(s, g.Unit)
			if s.Rate != nil {
				value = formatOverviewValue(s.Rate.Value, g.Unit) + staleMark(s)
				if field.kind == metrics.ProcessCPU {
					value += " latest"
				}
			}
			name := field.name
			if len(g.Series) > 1 {
				name += " " + s.Label
			}
			fmt.Fprintf(w, "  %s\t%s\n", name, value)
			mark := staleMark(s)
			writeTerminalProcessWindow(w, "Average", s.CPUAverage, g.Unit, mark, false)
			writeTerminalProcessWindow(w, "Sampled interval peak", s.CPUPeak, g.Unit, mark, false)
			writeTerminalProcessWindow(w, "Change", s.RSSGrowth, g.Unit, mark, true)
			if s.RSSPeak != nil {
				writeTerminalProcessWindow(w, "Sampled peak", &s.RSSPeak.overviewInterval, g.Unit, mark, false)
			}
		}
	}
	_ = w.Flush()
	if budgets != nil {
		if budgets.CPUCores > 0 {
			writeTerminalBudgetInput(out, "CPU", formatOverviewValue(budgets.CPUCores, "cores"), budgets.CPUGap)
		}
		if budgets.MemoryBytes > 0 {
			writeTerminalBudgetInput(out, "RSS", formatOverviewValue(float64(budgets.MemoryBytes), "bytes"), budgets.MemoryGap)
		}
	}
}

func writeTerminalProcessWindow(w io.Writer, name string, observation *overviewInterval, unit, mark string, signed bool) {
	if observation == nil {
		return
	}
	value := formatOverviewValue(observation.Value, unit)
	if signed {
		value = terminalSignedResource(observation.Value, unit)
	}
	window := "at " + overviewTime(observation.Through)
	if !observation.From.Equal(observation.Through) {
		window = terminalSpan(observation.inspectWindow) + " to " + overviewTime(observation.Through)
	}
	fmt.Fprintf(w, "    %s\t%s%s · %s\n", name, value, mark, window)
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
		fmt.Fprintf(w, "    \t%s of budget · %s headroom\n", percent, headroom)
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

func (r InspectOverview) writeTerminalCoverage(out io.Writer) {
	fmt.Fprintln(out, "\nCOVERAGE")
	fmt.Fprintf(out, "  Observed: %s.\n", terminalWindow(r.Window))
	fmt.Fprintf(out, "  Source: %s", humanCodes([]string{r.Source.Metadata}))
	if r.Source.Release != "" {
		fmt.Fprintf(out, " (%s)", r.Source.Release)
	}
	fmt.Fprintf(out, "; release claim %s.\n", humanCodes([]string{r.Source.Claim}))
	if len(r.Coverage.CollectionGaps) != 0 {
		var gaps []string
		for _, status := range slices.Sorted(maps.Keys(r.Coverage.CollectionGaps)) {
			gaps = append(gaps, fmt.Sprintf("%s: %d", humanCodes([]string{string(status)}), r.Coverage.CollectionGaps[status]))
		}
		fmt.Fprintf(out, "  Scrape gaps: %s.\n", strings.Join(gaps, ", "))
	}
	logsRule := string(r.Rule.ID)
	if len(r.QueuePressureBySignal) != 0 {
		logsRule += " [logs]"
	}
	fmt.Fprintf(out, "  Rules: %s %s", logsRule, r.Rule.Outcome)
	for _, check := range r.QueuePressureBySignal {
		fmt.Fprintf(out, " · %s [%s] %s", check.Rule.ID, check.Signal, check.Rule.Outcome)
	}
	for _, rule := range r.CounterRules {
		fmt.Fprintf(out, " · %s %s", rule.ID, rule.Outcome)
	}
	fmt.Fprintln(out, ".")
	writeRuleGaps(out, logsRule, r.Coverage.Gaps)
	for _, e := range r.Exporters {
		writeRuleGaps(out, logsRule+" target "+strings.TrimPrefix(e.Label, "exporter#"), e.Gaps)
	}
	for _, check := range r.QueuePressureBySignal {
		name := fmt.Sprintf("%s [%s]", check.Rule.ID, check.Signal)
		writeRuleGaps(out, name, check.Gaps)
		for _, e := range check.Exporters {
			writeRuleGaps(out, name+" target "+strings.TrimPrefix(e.Label, "exporter#"), e.Gaps)
		}
	}
	for _, rule := range r.CounterRules {
		writeRuleGaps(out, string(rule.ID), rule.Gaps)
		for _, s := range rule.Series {
			writeRuleGaps(out, fmt.Sprintf("%s %s", rule.ID, s.Label), s.Gaps)
		}
	}
	for _, rule := range slices.Concat(r.ExporterFailureRules, r.ReceiverRefusalRules) {
		label := fmt.Sprintf("%s [%s]", rule.ID, rule.Signal)
		fmt.Fprintf(out, "  %s: %s", label, rule.Outcome)
		if len(rule.Gaps) > 0 {
			fmt.Fprintf(out, " (%s)", humanCodes(rule.Gaps))
		}
		fmt.Fprintln(out, ".")
		for _, s := range rule.Series {
			target := label + " " + terminalCounterTarget(rule, s)
			if d := s.Evidence; d != nil && d.Delta == 0 {
				fmt.Fprintf(out, "  %s: observed zero change in %s; %s.\n", target, humanCodes([]string{rule.Units}),
					terminalWindow(inspectWindow{d.From, d.Through}))
			}
			writeRuleGaps(out, target, s.Gaps)
		}
	}

	var missing []string
	var unverified, stale bool
	names := make(map[string]string)
	for _, g := range r.OperationalOverview.Groups {
		title, _ := overviewDescription(g.Kind)
		if g.Kind.IsQueue() || g.Kind.IsInFlight() {
			title += " (" + g.Signal + ")"
		}
		var groupGaps []string
		for _, gap := range g.Gaps {
			switch gap {
			case "source_continuity_unverified":
				unverified = true
			case "missing_metric_family", "no_compatible_series", "incomplete_collection":
				// Unavailable groups and collection gaps are summarized separately.
				if gap == "missing_metric_family" && len(g.Series) > 0 {
					groupGaps = append(groupGaps, gap)
				}
			default:
				groupGaps = append(groupGaps, gap)
			}
		}
		if len(g.Series) == 0 {
			missing = append(missing, title)
		}
		writeRuleGaps(out, title, groupGaps)
		for _, s := range g.Series {
			stale = stale || staleMark(s) != ""
			if s.componentName != "" {
				names[s.Component] = s.componentName
			}
			name := title + " " + strings.TrimSpace(s.Component+" "+s.Label)
			var gaps []string
			for _, gap := range s.Gaps {
				if gap != "newer_evidence_unavailable" {
					gaps = append(gaps, gap)
				}
			}
			writeRuleGaps(out, name, gaps)
			if staleMark(s) != "" {
				if at := terminalLatest(s); !at.IsZero() && at.Before(r.Window.Through) {
					fmt.Fprintf(out, "  %s: last usable evidence ended at %s.\n", name, overviewTime(at))
				}
			}
		}
	}
	if len(missing) > 0 {
		fmt.Fprintf(out, "  No compatible series: %s.\n", strings.Join(missing, "; "))
	}
	if stale {
		fmt.Fprintln(out, "  * Older evidence; newer compatible measurements were unavailable.")
	}
	if unverified {
		fmt.Fprintln(out, "  Source continuity unverified. Sample a single Collector directly to avoid mixing sources.")
	}
	if r.OperationalOverview.ProcessBudgets == nil {
		fmt.Fprintln(out, "  — means unavailable, not zero. Queue sizer and resource limits/headroom are unknown.")
	} else {
		fmt.Fprintln(out, "  — means unavailable, not zero. Queue sizer and enforced resource limits are unknown.")
	}
	fmt.Fprintln(out, "  Pipeline identity unverified. Direct stage latency and request/batch/wire size not measured.")
	for _, g := range r.OperationalOverview.ProcessorItemRates {
		for _, s := range g.Series {
			if s.componentName != "" {
				names[s.Component] = s.componentName
			}
		}
	}
	if len(names) > 0 {
		fmt.Fprintln(out, "  Component names (opt-in; review before sharing):")
		for _, key := range slices.Sorted(maps.Keys(names)) {
			fmt.Fprintf(out, "    %s: %q\n", key, names[key])
		}
	}
}

func terminalLatest(s overviewSeries) time.Time {
	switch {
	case s.Rate != nil:
		return s.Rate.Through
	case s.Instant != nil:
		return s.Instant.At
	case s.Queue != nil:
		return s.Queue.At
	default:
		return time.Time{}
	}
}

func writeRuleGaps(out io.Writer, title string, gaps []string) {
	if len(gaps) > 0 {
		fmt.Fprintf(out, "  %s: %s.\n", title, humanCodes(gaps))
	}
}

func humanCodes(codes []string) string {
	return strings.ReplaceAll(strings.Join(codes, ", "), "_", " ")
}

func staleMark(s overviewSeries) string {
	if s.stale() {
		return "*"
	}
	return ""
}

func terminalInstant(s overviewSeries, unit string) string {
	if s.Instant == nil {
		return unavailable
	}
	return formatOverviewValue(s.Instant.Value, unit) + staleMark(s)
}

func terminalDelta(delta *rules.CounterDelta) string {
	if delta == nil {
		return unavailable
	}
	return terminalNumber(delta.Delta)
}

func terminalSpan(w inspectWindow) string {
	return w.Through.Sub(w.From).Round(time.Millisecond).String()
}

func terminalWindow(w inspectWindow) string {
	return overviewTime(w.From) + " to " + overviewTime(w.Through)
}

func terminalSigned(v float64) string {
	if v > 0 {
		return "+" + terminalNumber(v)
	}
	return terminalNumber(v)
}

func terminalPercent(v float64) string {
	if v < 100 && terminalNumber(v) == "100" {
		return "<100%"
	}
	return terminalNumber(v) + "%"
}

func terminalNumber(v float64) string { return strconv.FormatFloat(v, 'g', 6, 64) }

func plural(n int, noun string) string {
	if n == 1 {
		return noun
	}
	return noun + "s"
}

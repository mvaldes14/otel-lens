package report

import (
	"bytes"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mvaldes14/otel-lens/internal/metrics"
	"github.com/mvaldes14/otel-lens/internal/rules"
)

type inspectSummaryModel struct {
	findings    []terminalFinding
	resources   []string
	limitations []string
}

func (r InspectOverview) terminalSummary(width int) []byte {
	model := r.buildInspectSummary()
	var out bytes.Buffer
	fmt.Fprintf(&out, "OTEL LENS / INSPECT                 %s · %d %s\n", terminalSpan(r.Window), r.Coverage.UsableSamples, plural(r.Coverage.UsableSamples, "sample"))
	fmt.Fprintln(&out, "\nFINDINGS")
	if len(model.findings) == 0 {
		if len(model.limitations) == 0 {
			fmt.Fprintln(&out, "  No supported findings")
		} else {
			fmt.Fprintln(&out, "  No supported findings · Partial coverage")
		}
	} else {
		for _, finding := range model.findings {
			title := stripRedundantOrdinals(strings.ReplaceAll(finding.title, " (rule-local)", ""))
			evidence := finding.summary
			if evidence == "" {
				evidence = finding.evidence
			}
			fmt.Fprintf(&out, "  %s %s [%s]\n    %s\n", findingSeverity(r, finding.rule), title, finding.rule, evidence)
			next := finding.next
			if finding.investigation != 0 {
				next = "Check affected exporter queue and downstream responsiveness."
			}
			if next != "" {
				fmt.Fprintf(&out, "    Next: %s\n", next)
			}
		}
	}
	writeSummarySection(&out, "RESOURCES", model.resources)
	writeCompactThroughput(&out, "RECEIVERS", r, "receiver")
	writeCompactThroughput(&out, "PROCESSORS", r, "processor")
	writeCompactThroughput(&out, "EXPORTERS", r, "exporter")
	writeCompactBackpressure(&out, r)
	if len(model.limitations) > 0 {
		fmt.Fprintln(&out, "\nCOVERAGE")
		for _, limitation := range model.limitations {
			fmt.Fprintf(&out, "  %s\n", strings.TrimSuffix(strings.TrimPrefix(limitation, "- "), "."))
		}
	}
	fmt.Fprintln(&out, "\n  Rates are independent window averages. — Unavailable. Use --verbose for details.")
	return wrapInspectText(out.String(), width)
}

func writeCompactThroughput(out *bytes.Buffer, title string, r InspectOverview, role string) {
	kindSet := map[metrics.OverviewKind]bool{}
	switch role {
	case "receiver":
		kindSet[metrics.ReceiverAccepted] = true
		kindSet[metrics.ReceiverAcceptedPoints] = true
		kindSet[metrics.ReceiverAcceptedSpans] = true
	case "processor":
		kindSet[metrics.ProcessorIncoming] = true
	case "exporter":
		kindSet[metrics.ExporterSent] = true
		kindSet[metrics.ExporterSentPoints] = true
		kindSet[metrics.ExporterSentSpans] = true
	}
	groups := slices.Concat(r.OperationalOverview.Groups, r.OperationalOverview.ProcessorItemRates)
	type row struct {
		label  string
		values [3]string
	}
	rows := map[string]*row{}
	counts := map[string]int{}
	for _, g := range groups {
		if kindSet[g.Kind] {
			for _, s := range g.Series {
				counts[g.Signal+"\x00"+s.Component]++
			}
		}
	}
	for _, g := range groups {
		if !kindSet[g.Kind] {
			continue
		}
		col, ok := map[string]int{"logs": 0, "metrics": 1, "traces": 2}[g.Signal]
		if !ok {
			continue
		}
		for _, s := range g.Series {
			if s.Rate == nil {
				continue
			}
			base := s.Component
			key := base
			if counts[g.Signal+"\x00"+base] > 1 || base == "" {
				key += "\x00" + s.Label
			}
			current := rows[key]
			if current == nil {
				label := base
				if label == "" {
					label = s.Label
				}
				if s.componentName != "" {
					label = fmt.Sprintf("%q", s.componentName)
				}
				if counts[g.Signal+"\x00"+base] > 1 {
					label = terminalSeriesLabel(s)
				}
				current = &row{label: label}
				rows[key] = current
			}
			value := s.stats.rateAverage
			if !s.stats.hasRate {
				value = s.Rate.Value
			}
			current.values[col] = terminalNumber(value)
		}
	}
	if len(rows) == 0 {
		return
	}
	fmt.Fprintf(out, "\n%-22s Logs/s  Points/s  Spans/s\n", title)
	keys := slices.Sorted(maps.Keys(rows))
	maxName := 20
	for _, key := range keys {
		maxName = max(maxName, len([]rune(rows[key].label)))
	}
	for _, key := range keys {
		item := rows[key]
		fmt.Fprintf(out, "  %-*s %7s %9s %8s\n", maxName, item.label, cell(item.values[0]), cell(item.values[1]), cell(item.values[2]))
	}
}
func findingSeverity(r InspectOverview, id string) string {
	if string(r.Rule.ID) == id && r.Rule.Severity != "" {
		return strings.ToUpper(r.Rule.Severity)
	}
	for _, check := range r.QueuePressureBySignal {
		if string(check.Rule.ID) == id && check.Rule.Severity != "" {
			return strings.ToUpper(check.Rule.Severity)
		}
	}
	for _, rule := range slices.Concat(r.CounterRules, r.ExporterFailureRules, r.ReceiverRefusalRules) {
		if string(rule.ID) == id && rule.Severity != "" {
			return strings.ToUpper(rule.Severity)
		}
	}
	return "FINDING"
}

func cell(s string) string {
	if s == "" {
		return unavailable
	}
	return s
}

func writeCompactBackpressure(out *bytes.Buffer, r InspectOverview) {
	queues := 0
	peak := 0.0
	for _, g := range r.OperationalOverview.Groups {
		if !g.Kind.IsQueue() {
			continue
		}
		for _, s := range g.Series {
			if s.Queue != nil {
				queues++
				if s.stats.queuePeak > peak {
					peak = s.stats.queuePeak
				}
			}
		}
	}
	fmt.Fprintln(out, "\nBACKPRESSURE")
	if queues > 0 {
		fmt.Fprintf(out, "  Queues %d observed · %s peak utilization\n", queues, summaryPercent(peak))
	} else {
		fmt.Fprintln(out, "  Queues unavailable")
	}
	for _, scope := range []struct{ label string }{{"Refusals"}, {"Send failures"}, {"Enqueue failures"}} {
		id := map[string]string{"Refusals": "RUN004", "Send failures": "RUN003", "Enqueue failures": "RUN002"}[scope.label]
		known, increased, incomplete := false, false, false
		for _, rule := range slices.Concat(r.CounterRules, r.ExporterFailureRules, r.ReceiverRefusalRules) {
			if string(rule.ID) != id {
				continue
			}
			if rule.Outcome == rules.Unknown || len(rule.Series) == 0 {
				incomplete = true
			}
			for _, series := range rule.Series {
				if total, ok := series.ObservedIncrease(); ok {
					known = true
					increased = increased || total > 0
				} else {
					incomplete = true
				}
			}
		}
		if increased {
			fmt.Fprintf(out, "  %-14s Observed increases\n", scope.label)
		} else if known && !incomplete {
			fmt.Fprintf(out, "  %-14s No observed increases\n", scope.label)
		} else if known {
			fmt.Fprintf(out, "  %-14s Partly unavailable\n", scope.label)
		} else {
			fmt.Fprintf(out, "  %-14s Unavailable\n", scope.label)
		}
	}
}

func writeSummarySection(out *bytes.Buffer, title string, lines []string) {
	if len(lines) == 0 {
		return
	}
	fmt.Fprintf(out, "\n%s\n", title)
	for _, line := range lines {
		fmt.Fprintln(out, line)
	}
}

func (r InspectOverview) buildInspectSummary() inspectSummaryModel {
	return inspectSummaryModel{
		findings: r.terminalFindings(), resources: r.summaryResources(), limitations: r.summaryLimitations(),
	}
}

func (r InspectOverview) summaryResources() []string {
	var lines []string
	for _, kind := range []metrics.OverviewKind{metrics.ProcessCPU, metrics.ProcessRSS, metrics.ProcessHeap, metrics.ProcessAllocRate, metrics.ProcessUptime} {
		group, ok := r.overviewGroup(kind, "")
		if !ok {
			continue
		}
		for _, s := range group.Series {
			if s.State != "observed" {
				continue
			}
			name := "CPU"
			switch kind {
			case metrics.ProcessRSS:
				name = "Memory"
			case metrics.ProcessHeap:
				name = "Go heap"
			case metrics.ProcessAllocRate:
				name = "Heap allocation"
			case metrics.ProcessUptime:
				name = "Uptime"
			}
			if len(group.Series) > 1 {
				name += " " + s.Label
			}
			switch kind {
			case metrics.ProcessCPU:
				avg, peak := s.CPUAverage, s.CPUPeak
				if avg == nil {
					avg = s.Rate
				}
				if avg == nil {
					continue
				}
				line := fmt.Sprintf("  %-14s %s", name, summaryAvgPeak(avg.Value, peakValue(peak), "cores", peak != nil))
				if b := avg.Budget; b != nil {
					line += " · " + summaryBudget("average", b, "cores")
				}
				if peak != nil && peak.Budget != nil {
					line += " · " + summaryBudget("peak", peak.Budget, "cores")
				}
				lines = append(lines, line)
			case metrics.ProcessRSS:
				if s.Instant == nil {
					continue
				}
				line := fmt.Sprintf("  %-14s %s current", name, summaryValue(s.Instant.Value, "bytes"))
				if s.RSSPeak != nil {
					line += " / " + summaryValue(s.RSSPeak.Value, "bytes") + " peak"
					if s.RSSPeak.Budget != nil {
						line += " · " + summaryBudget("peak", s.RSSPeak.Budget, "bytes")
					}
				}
				lines = append(lines, line)
			case metrics.ProcessHeap:
				if s.Instant != nil {
					lines = append(lines, fmt.Sprintf("  %-14s %s", name, summaryValue(s.Instant.Value, "bytes")))
				}
			case metrics.ProcessAllocRate:
				if s.stats.hasRate {
					lines = append(lines, fmt.Sprintf("  %-14s %s", name, summaryValue(s.stats.rateAverage, "bytes/s")))
				} else if s.Rate != nil {
					lines = append(lines, fmt.Sprintf("  %-14s %s", name, summaryValue(s.Rate.Value, "bytes/s")))
				}
			case metrics.ProcessUptime:
				if s.Instant != nil {
					lines = append(lines, fmt.Sprintf("  %-14s %s", name, summaryValue(s.Instant.Value, "seconds")))
				}
			}
		}
	}
	return lines
}

func (r InspectOverview) summaryReceivers() ([]string, int) {
	omitted := 0
	var lines []string
	if names := r.identifiedComponents("receiver"); len(names) > 0 {
		lines = append(lines, "  Identified: "+strings.Join(names, ", "))
	}
	var zeroSignals []string
	for _, signal := range []string{"logs", "metrics", "traces"} {
		group, ok := r.overviewGroup(metrics.ReceiverAccepted, signal)
		if !ok {
			continue
		}
		duplicates := duplicateComponents(group.Series)
		observed := false
		active := false
		for _, s := range group.Series {
			if !s.stats.hasRate {
				continue
			}
			observed = true
			if s.stats.rateAverage == 0 && s.stats.ratePeak == 0 {
				omitted++
				continue
			}
			active = true
			lines = append(lines, fmt.Sprintf("  %s [%s]: %s", summarySeriesLabel(s, duplicates), signal,
				summaryAvgPeak(s.stats.rateAverage, s.stats.ratePeak, group.Unit)))
		}
		if observed && !active {
			zeroSignals = append(zeroSignals, signal)
		}
	}
	if len(zeroSignals) > 0 {
		lines = append(lines, "  No traffic increases: "+strings.Join(zeroSignals, ", ")+".")
	}
	counterLines, zero := r.summaryCounters("receiver", "No increases in available refusal counters.")
	lines = append(lines, counterLines...)
	omitted += zero
	return lines, omitted
}

func (r InspectOverview) summaryProcessors() ([]string, int) {
	omitted := 0
	var lines []string
	if names := r.identifiedComponents("processor"); len(names) > 0 {
		lines = append(lines, "  Identified: "+strings.Join(names, ", "))
	}
	for _, signal := range []string{"logs", "metrics", "traces"} {
		inGroup, inOK := r.processorGroup(metrics.ProcessorIncoming, signal)
		outGroup, outOK := r.processorGroup(metrics.ProcessorOutgoing, signal)
		if !inOK && !outOK {
			continue
		}
		inCounts := duplicateComponents(inGroup.Series)
		outCounts := duplicateComponents(outGroup.Series)
		usedOut := make(map[int]bool)
		for i := range inGroup.Series {
			in := &inGroup.Series[i]
			if !in.stats.hasRate {
				continue
			}
			var out *overviewSeries
			if inCounts[in.Component] == 1 && outCounts[in.Component] == 1 {
				for j := range outGroup.Series {
					candidate := &outGroup.Series[j]
					if !usedOut[j] && candidate.Component == in.Component && candidate.stats.hasRate && sameRateWindow(in, candidate) {
						out = candidate
						usedOut[j] = true
						break
					}
				}
			}
			if in.stats.rateAverage == 0 && in.stats.ratePeak == 0 && (out == nil || out.stats.rateAverage == 0 && out.stats.ratePeak == 0) {
				omitted++
				continue
			}
			line := fmt.Sprintf("  %s [%s]: in %s", summarySeriesLabel(*in, inCounts), signal, summaryAvgPeak(in.stats.rateAverage, in.stats.ratePeak, inGroup.Unit))
			if out != nil {
				line += " / out " + summaryAvgPeak(out.stats.rateAverage, out.stats.ratePeak, outGroup.Unit)
			} else {
				line += " / out unavailable"
			}
			lines = append(lines, line)
		}
		for j := range outGroup.Series {
			out := &outGroup.Series[j]
			if usedOut[j] || !out.stats.hasRate {
				continue
			}
			if out.stats.rateAverage == 0 && out.stats.ratePeak == 0 {
				omitted++
				continue
			}
			lines = append(lines, fmt.Sprintf("  %s [%s]: out %s", summarySeriesLabel(*out, outCounts), signal,
				summaryAvgPeak(out.stats.rateAverage, out.stats.ratePeak, outGroup.Unit)))
		}
	}
	for _, group := range r.OperationalOverview.ProcessorDuration {
		for _, s := range group.Series {
			if s.Interval == nil {
				continue
			}
			lines = append(lines, fmt.Sprintf("  %s [%s]: P50 %s / P95 %s (%d %s)", s.terminalLabel(), group.Signal,
				terminalDurationEstimate(s.Interval.EstimatedP50), terminalDurationEstimate(s.Interval.EstimatedP95),
				s.Interval.Operations, plural(int(s.Interval.Operations), "operation")))
		}
	}
	return lines, omitted
}

func (r InspectOverview) summaryExporters() ([]string, int) {
	omitted := 0
	var lines []string
	if names := r.identifiedComponents("exporter"); len(names) > 0 {
		lines = append(lines, "  Identified: "+strings.Join(names, ", "))
	}
	sent := make(map[string]overviewGroup)
	for _, group := range r.OperationalOverview.Groups {
		switch group.Kind {
		case metrics.ExporterSent, metrics.ExporterSentPoints, metrics.ExporterSentSpans:
			sent[group.Signal] = group
		}
	}
	usedSent := make(map[string]bool)
	for _, signal := range []string{"logs", "metrics", "traces"} {
		group, ok := r.queueGroup(signal)
		if !ok {
			continue
		}
		duplicates := duplicateComponents(group.Series)
		sentCounts := duplicateComponents(sent[signal].Series)
		for _, s := range group.Series {
			if s.Queue == nil {
				continue
			}
			var sentSeries *overviewSeries
			if duplicates[s.Component] == 1 && sentCounts[s.Component] == 1 {
				for i := range sent[signal].Series {
					candidate := &sent[signal].Series[i]
					if candidate.Component == s.Component && candidate.stats.hasRate {
						sentSeries = candidate
						usedSent[signal+"\x00"+s.Component] = true
						break
					}
				}
			}
			failureActive := s.Queue.Failures != nil && (s.Queue.Failures.Enqueue != nil && s.Queue.Failures.Enqueue.Delta > 0 ||
				s.Queue.Failures.Send != nil && s.Queue.Failures.Send.Delta > 0)
			active := s.Queue.Size > 0 || s.stats.hasQueuePeak && s.stats.queuePeak > 0 ||
				s.Queue.NetRate != nil && s.Queue.NetRate.Value != 0 || failureActive ||
				sentSeries != nil && (sentSeries.stats.rateAverage > 0 || sentSeries.stats.ratePeak > 0)
			if !active {
				omitted++
				if sentSeries != nil {
					omitted++
				}
				continue
			}
			line := fmt.Sprintf("  %s [%s]", summarySeriesLabel(s, duplicates), signal)
			if sentSeries != nil {
				line += ": sent " + summaryAvgPeak(sentSeries.stats.rateAverage, sentSeries.stats.ratePeak, sent[signal].Unit)
			} else {
				line += ": queue evidence"
			}
			line += fmt.Sprintf(" · queue %s/%s (%s, peak %s)", summaryCount(s.Queue.Size), summaryCount(s.Queue.Capacity),
				terminalPercent(s.Queue.OccupancyPercent), summaryPercent(s.stats.queuePeak))
			if s.Queue.NetRate != nil && s.Queue.NetRate.Value != 0 {
				line += " · net " + summarySigned(s.Queue.NetRate.Value) + " queue units/s"
			}
			if f := s.Queue.Failures; f != nil && (f.Enqueue != nil && f.Enqueue.Delta > 0 || f.Send != nil && f.Send.Delta > 0) {
				var parts []string
				if f.Enqueue != nil && f.Enqueue.Delta > 0 {
					parts = append(parts, "enqueue +"+summaryCount(f.Enqueue.Delta))
				}
				if f.Send != nil && f.Send.Delta > 0 {
					parts = append(parts, "failed sends +"+summaryCount(f.Send.Delta))
				}
				line += " · last interval: " + strings.Join(parts, ", ")
			}
			lines = append(lines, line)
		}
	}
	for _, signal := range []string{"logs", "metrics", "traces"} {
		group, ok := sent[signal]
		if !ok {
			continue
		}
		duplicates := duplicateComponents(group.Series)
		for _, s := range group.Series {
			if usedSent[signal+"\x00"+s.Component] || !s.stats.hasRate {
				continue
			}
			if s.stats.rateAverage == 0 && s.stats.ratePeak == 0 {
				omitted++
				continue
			}
			lines = append(lines, fmt.Sprintf("  %s [%s]: sent %s; queue unavailable", summarySeriesLabel(s, duplicates), signal,
				summaryAvgPeak(s.stats.rateAverage, s.stats.ratePeak, group.Unit)))
		}
	}
	for _, kind := range []metrics.OverviewKind{metrics.ExporterInFlight, metrics.ExporterMetricsInFlight, metrics.ExporterTracesInFlight} {
		group, ok := r.overviewGroup(kind, "")
		if !ok {
			continue
		}
		duplicates := duplicateComponents(group.Series)
		for _, s := range group.Series {
			if s.Instant == nil {
				continue
			}
			if s.Instant.Value == 0 {
				omitted++
				continue
			}
			lines = append(lines, fmt.Sprintf("  %s [%s]: %s in flight", summarySeriesLabel(s, duplicates), group.Signal, summaryCount(s.Instant.Value)))
		}
	}
	counterLines, zero := r.summaryCounters("exporter", "No increases in available failure counters.")
	lines = append(lines, counterLines...)
	omitted += zero
	return lines, omitted
}

func (r InspectOverview) summaryBatch() ([]string, int) {
	omitted := 0
	var lines []string
	type aggregate struct {
		label                      string
		timeout, size, cardinality *float64
	}
	aggregates := make(map[string]*aggregate)
	ambiguous := make(map[string]bool)
	for _, group := range r.OperationalOverview.BatchObservations {
		counts := duplicateComponents(group.Series)
		for _, series := range group.Series {
			if series.Component == "" || counts[series.Component] > 1 {
				ambiguous[series.Component] = true
			}
		}
	}
	for _, group := range r.OperationalOverview.BatchObservations {
		for _, s := range group.Series {
			key := s.Component
			if ambiguous[key] {
				key += "\x00" + s.Label
			}
			a := aggregates[key]
			if a == nil {
				a = &aggregate{}
				aggregates[key] = a
			}
			if ambiguous[key] {
				a.label = summarySeriesLabel(s, map[string]int{s.Component: 2})
			} else if s.componentName != "" {
				a.label = fmt.Sprintf("%q", s.componentName)
			} else {
				a.label = s.Component
			}
			switch group.Kind {
			case metrics.BatchTimeoutTrigger:
				if s.stats.hasIncrease {
					a.timeout = &s.stats.totalIncrease
				}
			case metrics.BatchSizeTrigger:
				if s.stats.hasIncrease {
					a.size = &s.stats.totalIncrease
				}
			case metrics.BatchMetadataCardinality:
				if s.Instant != nil {
					a.cardinality = &s.Instant.Value
				}
			}
		}
	}
	for _, key := range slices.Sorted(maps.Keys(aggregates)) {
		a := aggregates[key]
		var parts []string
		if a.timeout != nil {
			parts = append(parts, summaryCount(*a.timeout)+" timeout-path "+pluralWord(int(*a.timeout), "send"))
		}
		if a.size != nil {
			parts = append(parts, summaryCount(*a.size)+" size-path "+pluralWord(int(*a.size), "send"))
		}
		if a.cardinality != nil && *a.cardinality > 0 {
			parts = append(parts, summaryCount(*a.cardinality)+" "+pluralWord(int(*a.cardinality), "metadata combination"))
		}
		if len(parts) == 0 {
			continue
		}
		lines = append(lines, "  "+a.label+": "+strings.Join(parts, " · "))
	}
	item := make(map[string]batchSizeSeries)
	bytes := make(map[string]batchSizeSeries)
	itemCounts := make(map[string]int)
	byteCounts := make(map[string]int)
	for _, group := range r.OperationalOverview.BatchSizeDistributions {
		for _, s := range group.Series {
			if s.Interval == nil {
				continue
			}
			key := s.Component + "\x00" + s.Label
			if group.Unit == "items" {
				item[key] = s
				itemCounts[s.Component]++
			} else if group.Unit == "bytes" {
				bytes[key] = s
				byteCounts[s.Component]++
			}
		}
	}
	for component := range itemCounts {
		if itemCounts[component] > 1 {
			delete(itemCounts, component)
		}
	}
	for component := range byteCounts {
		if byteCounts[component] > 1 {
			delete(byteCounts, component)
		}
	}
	usedBytes := make(map[string]bool)
	for _, itemKey := range slices.Sorted(maps.Keys(item)) {
		itemSeries := item[itemKey]
		byteKey := itemSeries.Component + "\x00" + itemSeries.Label
		byteSeries, both := bytes[byteKey]
		_, itemUnique := itemCounts[itemSeries.Component]
		_, byteUnique := byteCounts[itemSeries.Component]
		if !itemUnique || !byteUnique {
			both = false
		}
		if both && (!itemSeries.Interval.From.Equal(byteSeries.Interval.From) || !itemSeries.Interval.Through.Equal(byteSeries.Interval.Through)) {
			both = false
		}
		if both {
			usedBytes[byteKey] = true
		}
		if itemSeries.Interval.Batches == 0 && (!both || byteSeries.Interval.Batches == 0) {
			omitted++
			if both {
				omitted++
			}
			continue
		}
		line := "  " + itemSeries.terminalLabel() + ": "
		if both {
			line += batchDistributionText(itemSeries, "items") + " · " + batchDistributionText(byteSeries, "bytes")
		} else {
			line += batchDistributionText(itemSeries, "items")
		}
		lines = append(lines, line)
	}
	for _, byteKey := range slices.Sorted(maps.Keys(bytes)) {
		byteSeries := bytes[byteKey]
		if usedBytes[byteKey] {
			continue
		}
		if byteSeries.Interval.Batches == 0 {
			omitted++
			continue
		}
		lines = append(lines, "  "+byteSeries.terminalLabel()+": "+batchDistributionText(byteSeries, "bytes"))
	}
	if len(lines) == 0 && len(r.OperationalOverview.BatchObservations)+len(r.OperationalOverview.BatchSizeDistributions) > 0 {
		lines = append(lines, "  No batch send increases observed.")
	}
	return lines, omitted
}

func batchDistributionText(s batchSizeSeries, unit string) string {
	return fmt.Sprintf("P50 %s / P95 %s (%s)",
		terminalBatchEstimate(s.Interval.EstimatedP50, unit), terminalBatchEstimate(s.Interval.EstimatedP95, unit),
		batchCount(s.Interval.Batches))
}

func pluralWord(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}

func batchCount(n uint64) string {
	if n == 1 {
		return "1 batch"
	}
	return fmt.Sprintf("%d batches", n)
}

func (r InspectOverview) identifiedComponents(role string) []string {
	var names []string
	for _, group := range slices.Concat(r.OperationalOverview.Groups, r.OperationalOverview.ProcessorItemRates, r.OperationalOverview.BatchObservations) {
		if group.Role != role {
			continue
		}
		for _, s := range group.Series {
			if s.componentName != "" {
				names = append(names, fmt.Sprintf("%q", s.componentName))
			}
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

func (r InspectOverview) summaryCounterTarget(rule inspectCounterRule, target rules.CounterTarget) string {
	if target.Evidence != nil {
		if name := validComponentName(target.ComponentID(r.componentNames, rule.Scope, *target.Evidence)); name != "" {
			return fmt.Sprintf("%q", name)
		}
	}
	return terminalCounterTarget(rule, target, r.componentNames)
}

func (r InspectOverview) summaryCounters(scope, zeroMessage string) ([]string, int) {
	var lines []string
	zero := 0
	known := false
	for _, rule := range slices.Concat(r.CounterRules, r.ExporterFailureRules, r.ReceiverRefusalRules) {
		if rule.Scope != scope {
			continue
		}
		for _, target := range rule.Series {
			total, ok := target.ObservedIncrease()
			if !ok {
				continue
			}
			known = true
			if total == 0 {
				zero++
				continue
			}
			lines = append(lines, fmt.Sprintf("  %s [%s]: +%s %s (%s)", rule.Title, counterSignal(rule), summaryCount(total),
				humanCodes([]string{rule.Units}), r.summaryCounterTarget(rule, target)))
		}
	}
	if len(lines) == 0 && known {
		lines = append(lines, "  "+zeroMessage)
	}
	return lines, zero
}

func (r InspectOverview) anyObserved(kinds ...metrics.OverviewKind) bool {
	for _, group := range slices.Concat(r.OperationalOverview.Groups, r.OperationalOverview.ProcessorItemRates, r.OperationalOverview.BatchObservations) {
		if !slices.Contains(kinds, group.Kind) {
			continue
		}
		if slices.ContainsFunc(group.Series, observedTerminalSeries) {
			return true
		}
	}
	return false
}

func (r InspectOverview) summaryLimitations() []string {
	var limitations []string
	seen := make(map[string]bool)
	add := func(text string) {
		if text != "" && !seen[text] {
			seen[text] = true
			limitations = append(limitations, text)
		}
	}
	if len(r.Coverage.CollectionGaps) > 0 {
		var parts []string
		for _, status := range slices.Sorted(maps.Keys(r.Coverage.CollectionGaps)) {
			parts = append(parts, fmt.Sprintf("%s ×%d", humanCodes([]string{string(status)}), r.Coverage.CollectionGaps[status]))
		}
		add("Scrape gaps: " + strings.Join(parts, ", ") + ".")
	}
	missing := make(map[string][]string)
	partial := make(map[string][]string)
	addSignal := func(target map[string][]string, category, signal string) {
		if signal == "" {
			signal = "instance"
		}
		if !slices.Contains(target[category], signal) {
			target[category] = append(target[category], signal)
		}
	}
	groups := slices.Concat(r.OperationalOverview.Groups, r.OperationalOverview.ProcessorItemRates, r.OperationalOverview.BatchObservations)
	for _, g := range groups {
		category := ""
		switch g.Kind {
		case metrics.ReceiverAccepted, metrics.ReceiverAcceptedPoints, metrics.ReceiverAcceptedSpans:
			category = "Receiver throughput"
		case metrics.ExporterSent, metrics.ExporterSentPoints, metrics.ExporterSentSpans:
			category = "Exporter throughput"
		case metrics.ExporterQueue, metrics.ExporterMetricsQueue, metrics.ExporterTracesQueue:
			category = "Exporter queues"
		case metrics.ExporterInFlight, metrics.ExporterMetricsInFlight, metrics.ExporterTracesInFlight:
			category = "In-flight requests"
		case metrics.ProcessorIncoming, metrics.ProcessorOutgoing:
			category = "Processor helper rates"
		case metrics.BatchTimeoutTrigger, metrics.BatchSizeTrigger, metrics.BatchMetadataCardinality:
			category = "Batch trigger/cardinality evidence"
		case metrics.ProcessCPU, metrics.ProcessRSS, metrics.ProcessHeap, metrics.ProcessUptime, metrics.ProcessAllocRate:
			category = "Process resources"
		}
		if category == "" {
			continue
		}
		if !slices.ContainsFunc(g.Series, observedTerminalSeries) {
			addSignal(missing, category, g.Signal)
			continue
		}
		if slices.ContainsFunc(g.Series, func(s overviewSeries) bool {
			for _, gap := range s.Gaps {
				switch gap {
				case "newer_evidence_unavailable", "insufficient_interval", "counter_reset", "histogram_reset", "process_restart_observed", "discontinuous_scrape_slots", "incompatible_source_or_capture":
					return true
				}
			}
			return false
		}) {
			addSignal(partial, category, g.Signal)
		}
	}
	unknownRules := make(map[string][]string)
	for _, rule := range slices.Concat(r.CounterRules, r.ExporterFailureRules, r.ReceiverRefusalRules) {
		if rule.Outcome != rules.Unknown {
			continue
		}
		signal := counterSignal(rule)
		if !slices.Contains(unknownRules[rule.Title], signal) {
			unknownRules[rule.Title] = append(unknownRules[rule.Title], signal)
		}
	}
	receiverObserved := r.anyObserved(metrics.ReceiverAccepted, metrics.ReceiverAcceptedPoints, metrics.ReceiverAcceptedSpans)
	exporterObserved := r.anyObserved(metrics.ExporterSent, metrics.ExporterSentPoints, metrics.ExporterSentSpans,
		metrics.ExporterQueue, metrics.ExporterMetricsQueue, metrics.ExporterTracesQueue,
		metrics.ExporterInFlight, metrics.ExporterMetricsInFlight, metrics.ExporterTracesInFlight)
	processorObserved := r.anyObserved(metrics.ProcessorIncoming, metrics.ProcessorOutgoing) ||
		slices.ContainsFunc(r.OperationalOverview.ProcessorDuration, func(g processorDurationGroup) bool {
			return slices.ContainsFunc(g.Series, func(s processorDurationSeries) bool { return s.Interval != nil })
		})
	// Combine related missing evidence only when the affected signals match,
	// so a logs-only gap is never presented as missing for every signal.
	type limitationGroup struct {
		category string
		reasons  []string
		signals  []string
	}
	limitationGroups := make(map[string]*limitationGroup)
	addReason := func(category, reason string, signals []string) {
		signals = uniqueStrings(signals)
		if len(signals) == 0 {
			return
		}
		key := category + "\x00" + strings.Join(signals, "\x00")
		group := limitationGroups[key]
		if group == nil {
			group = &limitationGroup{category: category, signals: signals}
			limitationGroups[key] = group
		}
		if !slices.Contains(group.reasons, reason) {
			group.reasons = append(group.reasons, reason)
		}
	}
	if !receiverObserved {
		add("Receiver evidence unavailable.")
	} else {
		addReason("Receiver", "throughput", missing["Receiver throughput"])
		addReason("Receiver", "refusal counters", unknownRules["Receiver refusals"])
	}
	if !exporterObserved {
		add("Exporter evidence unavailable.")
	} else {
		addReason("Exporter", "throughput", missing["Exporter throughput"])
		addReason("Exporter", "queues", missing["Exporter queues"])
		addReason("Exporter", "in-flight requests", missing["In-flight requests"])
		addReason("Exporter", "enqueue failure counters", unknownRules["Exporter enqueue failures"])
		addReason("Exporter", "send failure counters", unknownRules["Exporter send failures"])
	}
	if !processorObserved {
		add("Processor evidence unavailable.")
	} else {
		addReason("Processor", "helper rates", missing["Processor helper rates"])
	}
	var latencySignals []string
	for _, group := range r.OperationalOverview.ProcessorDuration {
		if !slices.ContainsFunc(group.Series, func(s processorDurationSeries) bool { return s.Interval != nil }) {
			latencySignals = append(latencySignals, group.Signal)
		}
	}
	if processorObserved {
		addReason("Processor", "latency", latencySignals)
	}
	for _, key := range slices.Sorted(maps.Keys(limitationGroups)) {
		group := limitationGroups[key]
		add(group.category + " " + joinReasons(group.reasons) + " unavailable: " + formatSignalList(group.signals) + ".")
	}
	if !r.anyObserved(metrics.ProcessCPU, metrics.ProcessRSS, metrics.ProcessHeap, metrics.ProcessUptime, metrics.ProcessAllocRate) {
		add("Process resource measurements unavailable.")
	} else if len(missing["Process resources"]) > 0 {
		add("Process resource coverage incomplete.")
	}
	if len(missing["Batch trigger/cardinality evidence"]) > 0 {
		add("Batch trigger and cardinality evidence unavailable.")
	}
	for _, group := range r.OperationalOverview.BatchSizeDistributions {
		if !slices.ContainsFunc(group.Series, func(s batchSizeSeries) bool { return s.Interval != nil }) {
			add("Batch " + group.Unit + " distribution unavailable.")
		}
	}
	if len(partial) > 0 {
		var parts []string
		for _, category := range slices.Sorted(maps.Keys(partial)) {
			parts = append(parts, category+" ("+strings.Join(partial[category], ", ")+")")
		}
		add("Stale or interrupted intervals: " + strings.Join(parts, "; ") + ".")
	}
	var pressureSignals []string
	for _, check := range r.terminalPressureChecks() {
		if check.Rule.Outcome != rules.Unknown {
			continue
		}
		if group, ok := r.queueGroup(check.Signal); ok && slices.ContainsFunc(group.Series, func(s overviewSeries) bool { return s.Queue != nil }) {
			pressureSignals = append(pressureSignals, check.Signal)
		}
	}
	if len(pressureSignals) > 0 {
		add("Queue pressure evidence incomplete: " + strings.Join(pressureSignals, ", ") + ".")
	}
	for _, group := range groups {
		if slices.Contains(group.Gaps, "source_continuity_unverified") {
			add("Source continuity unverified; sample a single Collector directly.")
			break
		}
	}
	if r.OperationalOverview.ProcessBudgets == nil {
		add("Resource limits and pipeline identity unknown; request/wire size not measured.")
	} else {
		if r.OperationalOverview.ProcessBudgets.CPUGap != "" || r.OperationalOverview.ProcessBudgets.MemoryGap != "" {
			add("Some budget comparisons are unavailable.")
		}
		add("Pipeline identity unverified; request/wire size not measured.")
	}
	return limitations
}

func formatSignalList(signals []string) string {
	signals = uniqueStrings(signals)
	if len(signals) == 3 && slices.Contains(signals, "logs") && slices.Contains(signals, "metrics") && slices.Contains(signals, "traces") {
		return "all signals"
	}
	return strings.Join(signals, ", ")
}

func joinReasons(reasons []string) string {
	switch len(reasons) {
	case 0:
		return "evidence"
	case 1:
		return reasons[0]
	default:
		return strings.Join(reasons[:len(reasons)-1], ", ") + " and " + reasons[len(reasons)-1]
	}
}

func uniqueStrings(values []string) []string {
	var out []string
	for _, value := range values {
		if value != "" && !slices.Contains(out, value) {
			out = append(out, value)
		}
	}
	slices.Sort(out)
	return out
}

func (r InspectOverview) queueGroup(signal string) (overviewGroup, bool) {
	for _, kind := range []metrics.OverviewKind{metrics.ExporterQueue, metrics.ExporterMetricsQueue, metrics.ExporterTracesQueue} {
		if group, ok := r.overviewGroup(kind, signal); ok {
			return group, true
		}
	}
	return overviewGroup{}, false
}

func (r InspectOverview) overviewGroup(kind metrics.OverviewKind, signal string) (overviewGroup, bool) {
	for _, group := range r.OperationalOverview.Groups {
		if group.Kind == kind && (signal == "" || group.Signal == signal) {
			return group, true
		}
	}
	return overviewGroup{}, false
}

func (r InspectOverview) processorGroup(kind metrics.OverviewKind, signal string) (overviewGroup, bool) {
	for _, group := range r.OperationalOverview.ProcessorItemRates {
		if group.Kind == kind && group.Signal == signal {
			return group, true
		}
	}
	return overviewGroup{}, false
}

func duplicateComponents(series []overviewSeries) map[string]int {
	counts := make(map[string]int)
	for _, s := range series {
		counts[s.Component]++
	}
	return counts
}

func summarySeriesLabel(s overviewSeries, duplicates map[string]int) string {
	if s.componentName != "" {
		if duplicates[s.Component] > 1 {
			return fmt.Sprintf("%q %s", s.componentName, s.Label)
		}
		return fmt.Sprintf("%q", s.componentName)
	}
	if s.Component != "" {
		return s.Component + " " + s.Label
	}
	return s.Label
}

func stripRedundantOrdinals(s string) string {
	if index := strings.Index(s, `("`); index >= 0 {
		return s[index:]
	}
	return s
}

func sameRateWindow(a, b *overviewSeries) bool {
	if a.Rate == nil || b.Rate == nil {
		return false
	}
	return a.Rate.From.Equal(b.Rate.From) && a.Rate.Through.Equal(b.Rate.Through)
}

func summaryNumber(value float64) string {
	if value == 0 {
		return "0"
	}
	abs := math.Abs(value)
	decimals := 6
	switch {
	case abs >= 100:
		decimals = 0
	case abs >= 10:
		decimals = 1
	case abs >= 1:
		decimals = 2
	case abs >= 0.1:
		decimals = 3
	case abs >= 0.01:
		decimals = 4
	}
	out := strconv.FormatFloat(value, 'f', decimals, 64)
	if strings.Contains(out, ".") {
		out = strings.TrimRight(strings.TrimRight(out, "0"), ".")
	}
	return out
}

func summarySigned(value float64) string {
	if value > 0 {
		return "+" + summaryNumber(value)
	}
	return summaryNumber(value)
}

func summaryCount(value float64) string {
	return strconv.FormatFloat(value, 'f', 0, 64)
}

func summaryPercent(value float64) string {
	if value == 100 {
		return "100%"
	}
	if value > 0 && value < 1 {
		return "<1%"
	}
	return summaryNumber(value) + "%"
}

func summaryValue(value float64, unit string) string {
	switch unit {
	case "bytes", "bytes/s":
		units := [...]string{"B", "KiB", "MiB", "GiB", "TiB", "PiB", "EiB"}
		i := 0
		for ; i < len(units)-1 && math.Abs(value) >= 1024; i++ {
			value /= 1024
		}
		suffix := units[i]
		if unit == "bytes/s" {
			suffix += "/s"
		}
		return summaryNumber(value) + " " + suffix
	case "cores":
		if value > 0 && value < 1 {
			return summaryNumber(value*1000) + " mCPU"
		}
		if value == 1 {
			return "1 core"
		}
		return summaryNumber(value) + " cores"
	case "seconds":
		return summaryDuration(time.Duration(value) * time.Second)
	case "requests":
		if value == 1 {
			return "1 request"
		}
		return summaryNumber(value) + " requests"
	default:
		return strings.TrimSpace(summaryNumber(value) + " " + humanCodes([]string{unit}))
	}
}

func summaryDuration(d time.Duration) string {
	if d >= 24*time.Hour {
		days := d / (24 * time.Hour)
		hours := (d % (24 * time.Hour)) / time.Hour
		if hours > 0 {
			return fmt.Sprintf("%dd %dh", days, hours)
		}
		return fmt.Sprintf("%dd", days)
	}
	if d >= time.Hour {
		hours := d / time.Hour
		minutes := (d % time.Hour) / time.Minute
		if minutes > 0 {
			return fmt.Sprintf("%dh %dm", hours, minutes)
		}
		return fmt.Sprintf("%dh", hours)
	}
	if d >= time.Minute {
		minutes := d / time.Minute
		seconds := (d % time.Minute) / time.Second
		if seconds > 0 {
			return fmt.Sprintf("%dm %ds", minutes, seconds)
		}
		return fmt.Sprintf("%dm", minutes)
	}
	return fmt.Sprintf("%ds", int(d/time.Second))
}

func summaryAvgPeak(avg, peak float64, unit string, hasPeak ...bool) string {
	if len(hasPeak) > 0 && !hasPeak[0] {
		return summaryValue(avg, unit)
	}
	return "avg " + summaryValue(avg, unit) + " / peak " + summaryValue(peak, unit)
}

func peakValue(interval *overviewInterval) float64 {
	if interval == nil {
		return 0
	}
	return interval.Value
}

func summaryBudget(name string, budget *budgetComparison, unit string) string {
	percent := unavailable
	if budget.UsedPercent != nil {
		percent = terminalPercent(*budget.UsedPercent)
		if *budget.UsedPercent > 100 {
			percent = ">100%"
		}
	}
	headroom := unavailable
	if value, err := budget.Headroom.Float64(); err == nil {
		headroom = terminalSignedResource(value, unit)
	}
	return fmt.Sprintf("%s budget: %s used · %s headroom", name, percent, headroom)
}

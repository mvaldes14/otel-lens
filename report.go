package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

func report(r result) string {
	var b strings.Builder
	fmt.Fprintf(&b, "OTEL LENS                         %s · %d samples\n", durationText(r.elapsed), r.samples)
	if r.attempted > r.samples {
		fmt.Fprintf(&b, "Scrapes: %d/%d successful (%d failed)\n", r.samples, r.attempted, r.attempted-r.samples)
	}
	writeStatus(&b, r)
	writeIssueMeasurements(&b, r.issues)
	writeFailureMeasurements(&b, r.components)
	b.WriteString("\nRESOURCES\n")
	if r.hasCPU {
		fmt.Fprintf(&b, "  CPU       %.0fm avg     %.0fm peak\n", r.cpuAvg*1000, r.cpuPeak*1000)
	} else {
		fmt.Fprintln(&b, "  CPU       — (insufficient samples)")
	}
	if r.hasRSS {
		if r.hasRSSPeak {
			fmt.Fprintf(&b, "  Memory    %s      %s peak\n", bytesText(r.rss), bytesText(r.rssPeak))
		} else {
			fmt.Fprintf(&b, "  Memory    %s\n", bytesText(r.rss))
		}
	} else if r.hasRSSPeak {
		fmt.Fprintf(&b, "  Memory    —           %s peak\n", bytesText(r.rssPeak))
	} else {
		fmt.Fprintln(&b, "  Memory    —")
	}
	if r.hasHeap {
		fmt.Fprintf(&b, "  Heap      %s\n", bytesText(r.heap))
	} else {
		fmt.Fprintln(&b, "  Heap      —")
	}
	if r.hasUptime {
		fmt.Fprintf(&b, "  Uptime    %s\n", uptimeText(r.uptime))
	} else {
		fmt.Fprintln(&b, "  Uptime    —")
	}
	for _, role := range []string{"receiver", "processor", "exporter"} {
		rows := rowsForRole(r.components, role)
		names := uniqueNames(rows)
		width := 20
		for _, name := range names {
			if len(name) > width {
				width = len(name)
			}
		}
		fmt.Fprintf(&b, "\n%-*s %9s %9s %8s", width+2, strings.ToUpper(role)+"S", "Logs/s", "Points/s", "Spans/s")
		b.WriteByte('\n')
		if len(rows) == 0 {
			b.WriteString("  (no supported measurements)\n")
			continue
		}
		for i, m := range rows {
			fmt.Fprintf(&b, "  %-*s %9s %9s %8s", width, names[i], rateCell(m, "logs"), rateCell(m, "metrics"), rateCell(m, "traces"))
			b.WriteByte('\n')
		}
	}
	writeQueueMeasurements(&b, r.components)
	writeCoverageNote(&b, r)
	return b.String()
}
func rowsForRole(all []measurement, role string) []measurement {
	var rows []measurement
	for _, m := range all {
		if m.role == role {
			rows = append(rows, m)
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.component != b.component {
			return a.component < b.component
		}
		if a.signal != b.signal {
			return a.signal < b.signal
		}
		return a.identity < b.identity
	})
	return rows
}
func uniqueNames(rows []measurement) []string {
	counts := map[string]int{}
	for _, m := range rows {
		counts[m.component]++
	}
	seen := map[string]int{}
	out := make([]string, len(rows))
	for i, m := range rows {
		seen[m.component]++
		out[i] = m.component
		if counts[m.component] > 1 {
			suffix := m.signal
			if suffix == "" {
				suffix = "series"
			}
			out[i] += fmt.Sprintf(" [%s #%d]", suffix, seen[m.component])
		}
	}
	return out
}
func writeStatus(out *strings.Builder, r result) {
	if len(r.issues) == 0 && !r.hasDiagnosticEvidence {
		if r.hasValidInterval {
			fmt.Fprintln(out, "STATUS: Insufficient diagnostic evidence: no valid failure-counter or queue evaluation.")
		} else {
			fmt.Fprintln(out, "STATUS: Insufficient collection intervals: need two consecutive valid scrapes.")
		}
		return
	}
	if len(r.issues) == 0 {
		fmt.Fprintln(out, "STATUS: No issues detected in available measurements.")
		return
	}
	unit := "issues"
	if len(r.issues) == 1 {
		unit = "issue"
	}
	fmt.Fprintf(out, "STATUS: %d %s detected; details below.\n", len(r.issues), unit)
}

func writeIssueMeasurements(out *strings.Builder, issues []issue) {
	var visible []issue
	for _, i := range issues {
		if !isFailureIssue(i) {
			visible = append(visible, i)
		}
	}
	if len(visible) == 0 {
		return
	}
	fmt.Fprintln(out, "\nISSUES")
	for _, i := range visible {
		sig := ""
		if i.signal != "" {
			sig = " " + i.signal
		}
		fmt.Fprintf(out, "  %-8s %s%s %s %s\n", i.severity, i.component, sig, i.text, i.value)
	}
}

func isFailureIssue(i issue) bool {
	return i.text == "refused" || i.text == "send failures" || i.text == "enqueue failures"
}

func writeFailureMeasurements(out *strings.Builder, components []measurement) {
	type failureRow struct {
		component, signal, kind string
		failure                 failureMeasurement
	}
	var rowsOut []failureRow
	for _, role := range []string{"receiver", "exporter"} {
		rows := rowsForRole(components, role)
		names := uniqueNames(rows)
		kinds := []string{"refused"}
		if role == "exporter" {
			kinds = []string{"send", "enqueue"}
		}
		for i, row := range rows {
			for _, signal := range []string{"logs", "metrics", "traces"} {
				for _, kind := range kinds {
					failure, ok := row.failures[counterViewKey(signal, kind)]
					if ok && failure.total > 0 {
						rowsOut = append(rowsOut, failureRow{names[i], signal, kind, failure})
					}
				}
			}
		}
	}
	if len(rowsOut) == 0 {
		return
	}
	width := len("COMPONENT")
	for _, row := range rowsOut {
		if len(row.component) > width {
			width = len(row.component)
		}
	}
	fmt.Fprintln(out, "\nFAILURES")
	fmt.Fprintf(out, "  %-*s %-8s %-10s %8s %12s\n", width, "COMPONENT", "SIGNAL", "TYPE", "RATE/S", "WINDOW TOTAL")
	for _, row := range rowsOut {
		fmt.Fprintf(out, "  %-*s %-8s %-10s %8s %12.0f\n", width, row.component, row.signal, row.kind, rateText(row.failure.rate), row.failure.total)
	}
}

func writeCoverageNote(out *strings.Builder, r result) {
	var unavailable []string
	if !r.hasReceiverRefusalEvaluation {
		unavailable = append(unavailable, "receiver refusals")
	}
	if !r.hasExporterSendFailureEvaluation {
		unavailable = append(unavailable, "exporter send failures")
	}
	if !r.hasExporterEnqueueFailureEvaluation {
		unavailable = append(unavailable, "exporter enqueue failures")
	}
	if !r.hasQueueEvaluation {
		unavailable = append(unavailable, "queue evaluation")
	}
	if len(unavailable) > 0 {
		fmt.Fprintf(out, "\nCOVERAGE: unavailable — %s.\n", strings.Join(unavailable, "; "))
	}
}

func writeQueueMeasurements(out *strings.Builder, components []measurement) {
	var lines []string
	rows := rowsForRole(components, "exporter")
	names := uniqueNames(rows)
	for i, row := range rows {
		if row.signal != "" {
			if row.queueSignals[row.signal] {
				lines = append(lines, queueLine(row, names[i], row.signal))
			}
			continue
		}
		for _, signal := range []string{"logs", "metrics", "traces"} {
			if row.queueSignals[signal] {
				lines = append(lines, queueLine(row, names[i], signal))
			}
		}
	}
	if len(lines) == 0 {
		return
	}
	fmt.Fprintln(out, "\nQUEUES (current size/capacity · utilization · peak · growth/s)")
	for _, line := range lines {
		fmt.Fprintln(out, line)
	}
}

func queueLine(m measurement, name, signal string) string {
	current, utilization, peak, growth := "—", "—", "—", "—"
	if m.hasQueue {
		current = fmt.Sprintf("%.0f/%.0f", m.queueSize, m.queueCapacity)
		utilization = fmt.Sprintf("%.0f%%", m.queue)
	}
	if m.hasQueuePeak {
		peak = fmt.Sprintf("%.0f%%", m.queuePeak)
	}
	if m.hasQueueGrowth {
		growth = fmt.Sprintf("%+.1f", m.queueGrowth)
		if math.Abs(m.queueGrowth) >= 10 {
			growth = fmt.Sprintf("%+.0f", m.queueGrowth)
		}
	}
	return fmt.Sprintf("  %s %s %s · %s · %s · %s", name, signal, current, utilization, peak, growth)
}

func rateCell(m measurement, signal string) string {
	if !m.available[signal] {
		return "-"
	}
	return rateText(m.rates[signal])
}

func rateText(v float64) string {
	if v > 0 && v < 0.1 {
		return "<0.1"
	}
	if math.Abs(v) < 10 {
		return fmt.Sprintf("%.1f", v)
	}
	return fmt.Sprintf("%.0f", v)
}
func bytesText(v float64) string {
	if v >= 1<<30 {
		return fmt.Sprintf("%.0f GiB", v/(1<<30))
	}
	return fmt.Sprintf("%.0f MiB", v/(1<<20))
}
func durationText(v float64) string {
	if v < 0 {
		v = 0
	}
	return fmt.Sprintf("%.0fs", v)
}
func uptimeText(seconds float64) string {
	mins := int64(seconds / 60)
	days := mins / 1440
	hours := mins % 1440 / 60
	minutes := mins % 60
	if days > 0 {
		return fmt.Sprintf("%dd %dh %dm", days, hours, minutes)
	}
	if hours > 0 {
		return fmt.Sprintf("%dh %dm", hours, minutes)
	}
	return fmt.Sprintf("%dm", minutes)
}

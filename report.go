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
	b.WriteString("\nISSUES\n")
	if len(r.issues) == 0 && !r.hasDiagnosticEvidence {
		if r.hasValidInterval {
			b.WriteString("  Insufficient diagnostic evidence: no valid failure-counter or queue evaluation.\n")
		} else {
			b.WriteString("  Insufficient collection intervals: need two consecutive valid scrapes.\n")
		}
	} else if len(r.issues) == 0 {
		b.WriteString("  No issues detected in available measurements.\n")
	} else {
		for _, i := range r.issues {
			sig := ""
			if i.signal != "" {
				sig = " " + i.signal
			}
			fmt.Fprintf(&b, "  %-8s %s%s %s %s\n", i.severity, i.component, sig, i.text, i.value)
		}
	}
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
	if len(r.issues) > 0 {
		unit := "issues"
		if len(r.issues) == 1 {
			unit = "issue"
		}
		fmt.Fprintf(&b, "\n%d %s detected.\n", len(r.issues), unit)
	}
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
func writeFailureMeasurements(out *strings.Builder, components []measurement) {
	var lines []string
	for _, role := range []string{"receiver", "exporter"} {
		rows := rowsForRole(components, role)
		names := uniqueNames(rows)
		for i, row := range rows {
			name := names[i]
			for _, signal := range []string{"logs", "metrics", "traces"} {
				seen := row.throughputSignals[signal]
				if role == "receiver" {
					seen = seen || row.failureSeen[counterViewKey(signal, "refused")]
					if seen {
						lines = append(lines, fmt.Sprintf("  %s %s refused %s", name, signal, counterCell(row, signal, "refused")))
					}
					continue
				}
				seen = seen || row.failureSeen[counterViewKey(signal, "send")] || row.failureSeen[counterViewKey(signal, "enqueue")]
				if seen {
					lines = append(lines, fmt.Sprintf("  %s %s send %s · enqueue %s", name, signal, counterCell(row, signal, "send"), counterCell(row, signal, "enqueue")))
				}
			}
		}
	}
	if len(lines) == 0 {
		return
	}
	fmt.Fprintln(out, "\nFAILURES (rate/s · window total)")
	for _, line := range lines {
		fmt.Fprintln(out, line)
	}
}

func counterCell(m measurement, signal, kind string) string {
	failure, ok := m.failures[counterViewKey(signal, kind)]
	if !ok {
		return "—"
	}
	return fmt.Sprintf("%s/s · %.0f", rateText(failure.rate), failure.total)
}

func writeQueueMeasurements(out *strings.Builder, components []measurement) {
	var lines []string
	rows := rowsForRole(components, "exporter")
	names := uniqueNames(rows)
	for i, row := range rows {
		if row.signal != "" {
			if row.throughputSignals[row.signal] || row.queueSignals[row.signal] {
				lines = append(lines, queueLine(row, names[i], row.signal))
			}
			continue
		}
		for _, signal := range []string{"logs", "metrics", "traces"} {
			if row.throughputSignals[signal] || row.queueSignals[signal] {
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

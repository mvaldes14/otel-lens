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
	writeIssueMeasurements(&b, r.issues)
	for _, signal := range []string{"logs", "metrics", "traces"} {
		writeSignal(&b, r.components, r.issues, signal)
	}
	var resources []string
	if r.hasCPU {
		resources = append(resources, fmt.Sprintf("  CPU       %.0fm avg     %.0fm peak", r.cpuAvg*1000, r.cpuPeak*1000))
	}
	if r.hasRSS {
		if r.hasRSSPeak {
			resources = append(resources, fmt.Sprintf("  Memory    %s      %s peak", bytesText(r.rss), bytesText(r.rssPeak)))
		} else {
			resources = append(resources, fmt.Sprintf("  Memory    %s", bytesText(r.rss)))
		}
	} else if r.hasRSSPeak {
		resources = append(resources, fmt.Sprintf("  Memory    %s peak", bytesText(r.rssPeak)))
	}
	if r.hasHeap {
		resources = append(resources, fmt.Sprintf("  Heap      %s", bytesText(r.heap)))
	}
	if r.hasUptime {
		resources = append(resources, fmt.Sprintf("  Uptime    %s", uptimeText(r.uptime)))
	}
	if len(resources) > 0 {
		b.WriteString("\nRESOURCES\n")
		for _, line := range resources {
			b.WriteString(line + "\n")
		}
	}
	return b.String()
}

func writeSignal(out *strings.Builder, all []measurement, issues []issue, signal string) {
	var rows []measurement
	for _, m := range all {
		if m.signal == signal && (m.throughputObserved || m.queueSignals[signal] || hasFailure(m, signal)) {
			rows = append(rows, m)
			continue
		}
		if m.signal == "" && (m.available[signal] || m.queueSignals[signal] || hasFailure(m, signal)) {
			rows = append(rows, m)
		}
	}
	if len(rows) == 0 {
		return
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].role != rows[j].role {
			return rows[i].role < rows[j].role
		}
		if rows[i].component != rows[j].component {
			return rows[i].component < rows[j].component
		}
		return rows[i].identity < rows[j].identity
	})
	fmt.Fprintf(out, "\n%s\n", strings.ToUpper(signal))
	for _, role := range []string{"receiver", "processor", "exporter"} {
		var group []measurement
		for _, m := range rows {
			if m.role == role {
				group = append(group, m)
			}
		}
		if len(group) == 0 {
			continue
		}
		fmt.Fprintf(out, "  %s\n", strings.Title(role)+"s")
		for _, m := range group {
			value := ""
			if m.available[signal] {
				value = rateText(m.rates[signal])
			}
			fmt.Fprintf(out, "    %-30s %s\n", m.component, value)
			if role == "exporter" && m.queueSignals[signal] {
				fmt.Fprintf(out, "      %s\n", queueLine(m, "", signal))
			}
			for _, kind := range []string{"refused", "send", "enqueue"} {
				f, ok := m.failures[counterViewKey(signal, kind)]
				if !ok || f.total <= 0 {
					continue
				}
				label := kind
				if kind == "refused" {
					label = "Refused"
				} else if kind == "send" {
					label = "Send failures"
				} else {
					label = "Enqueue failures"
				}
				severity := ""
				for _, issue := range issues {
					if issue.component == m.component && issue.signal == signal && (issue.text == "refused" && kind == "refused" || issue.text == "send failures" && kind == "send" || issue.text == "enqueue failures" && kind == "enqueue") {
						severity = issue.severity + " "
					}
				}
				fmt.Fprintf(out, "      %s%s %s/s · %.0f total\n", severity, label, rateText(f.rate), f.total)
			}
		}
	}
}
func rowsForRole(all []measurement, role string) []measurement {
	var rows []measurement
	for _, m := range all {
		if m.role == role {
			rows = append(rows, m)
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].component != rows[j].component {
			return rows[i].component < rows[j].component
		}
		if rows[i].signal != rows[j].signal {
			return rows[i].signal < rows[j].signal
		}
		return rows[i].identity < rows[j].identity
	})
	return rows
}
func uniqueNames(rows []measurement) []string {
	out := make([]string, len(rows))
	counts := map[string]int{}
	for _, m := range rows {
		counts[m.component]++
	}
	seen := map[string]int{}
	for i, m := range rows {
		seen[m.component]++
		out[i] = m.component
		if counts[m.component] > 1 {
			out[i] += fmt.Sprintf(" [%s #%d]", m.signal, seen[m.component])
		}
	}
	return out
}
func hasFailure(m measurement, signal string) bool {
	for _, k := range []string{"refused", "send", "enqueue"} {
		if f, ok := m.failures[counterViewKey(signal, k)]; ok && f.total > 0 {
			return true
		}
	}
	return false
}
func writeIssueMeasurements(out *strings.Builder, issues []issue) {
	for _, i := range issues {
		if isFailureIssue(i) {
			continue
		}
		fmt.Fprintf(out, "\nISSUES\n  %s %s %s %s\n", i.severity, i.component, i.text, i.value)
	}
}
func isFailureIssue(i issue) bool {
	return i.text == "refused" || i.text == "send failures" || i.text == "enqueue failures"
}
func queueLine(m measurement, name, signal string) string {
	if !m.hasQueue {
		return ""
	}
	line := fmt.Sprintf("Queue %.0f/%.0f · %.0f%%", m.queueSize, m.queueCapacity, m.queue)
	if m.hasQueuePeak {
		line += fmt.Sprintf(" · peak %.0f%%", m.queuePeak)
	}
	if m.hasQueueGrowth && math.Abs(m.queueGrowth) >= 0.1 {
		line += fmt.Sprintf(" · growth %+.1f/s", m.queueGrowth)
	}
	return line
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

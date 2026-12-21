package main

import (
	"fmt"
	"strings"
)

func report(r result) string {
	if len(r.issues) == 0 {
		return fmt.Sprintf("OTEL LENS  %s · %d samples\nNo issues detected; measurements are observational, not a health check.\n", durationText(r.elapsed), r.samples)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "OTEL LENS                        %s · %d samples\n\nISSUES\n", durationText(r.elapsed), r.samples)
	for _, i := range r.issues {
		signal := ""
		if i.signal != "" {
			signal = " " + i.signal
		}
		fmt.Fprintf(&b, "  %-8s %s%s %s %s\n", i.severity, i.component, signal, i.text, i.value)
	}
	fmt.Fprintf(&b, "\nRESOURCES\n")
	if r.hasCPU {
		fmt.Fprintf(&b, "  CPU       %.0fm avg     %.0fm peak\n", r.cpuAvg*1000, r.cpuPeak*1000)
	} else {
		fmt.Fprintln(&b, "  CPU       insufficient samples")
	}
	if r.hasRSS {
		fmt.Fprintf(&b, "  Memory    %s      %s peak\n", bytesText(r.rss), bytesText(r.rssPeak))
	}
	if r.hasHeap {
		fmt.Fprintf(&b, "  Heap      %s\n", bytesText(r.heap))
	}
	if r.hasUptime {
		fmt.Fprintf(&b, "  Uptime    %s\n", durationText(r.uptime))
	}
	for _, role := range []string{"receiver", "processor", "exporter"} {
		title := strings.ToUpper(role) + "S"
		fmt.Fprintf(&b, "\n%s\n", title)
		for _, m := range r.components {
			if m.role != role {
				continue
			}
			if role == "exporter" && m.hasQueue {
				fmt.Fprintf(&b, "  %-22s Queue %4.0f%%\n", m.component, m.queue)
			} else {
				fmt.Fprintf(&b, "  %s\n", m.component)
			}
		}
	}
	fmt.Fprintf(&b, "\n%d issues detected.\n", len(r.issues))
	return b.String()
}
func bytesText(v float64) string {
	if v >= 1<<30 {
		return fmt.Sprintf("%.0f GiB", v/(1<<30))
	}
	return fmt.Sprintf("%.0f MiB", v/(1<<20))
}
func durationText(v float64) string {
	if v < 60 {
		return fmt.Sprintf("%.0fs", v)
	}
	return fmt.Sprintf("%.0fm", v/60)
}

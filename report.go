package main

import (
	"embed"
	"fmt"
	"math"
	"sort"
	"strings"
	"text/template"
)

//go:embed templates/report.tmpl
var reportTemplates embed.FS

var terminalReport = template.Must(template.ParseFS(reportTemplates, "templates/report.tmpl"))

type reportView struct {
	Header, Scrapes, Error string
	Issues                 []issueView
	Signals                []signalView
	Resources              []string
}
type issueView struct{ Severity, Component, Text, Value string }
type signalView struct {
	Name   string
	Groups []componentGroupView
}
type componentGroupView struct {
	Name       string
	Components []componentView
}
type componentView struct {
	Name, Value, Queue, QueueSeverity string
	Failures                          []failureView
}
type failureView struct{ Severity, Label, Rate, Total string }

type failureID struct{ component, signal, kind string }

func report(r result) string {
	view := prepareReport(r)
	var out strings.Builder
	if err := terminalReport.ExecuteTemplate(&out, "report.tmpl", view); err != nil {
		panic(fmt.Errorf("render report: %w", err))
	}
	return out.String()
}

func prepareReport(r result) reportView {
	view := reportView{
		Header: fmt.Sprintf("OTEL LENS                         %s · %d samples", durationText(r.elapsed), r.samples),
	}
	if r.attempted > r.samples {
		view.Scrapes = fmt.Sprintf("Scrapes: %d/%d successful (%d failed)", r.samples, r.attempted, r.attempted-r.samples)
	}
	if r.samples > 0 && !r.hasValidInterval {
		view.Error = "Insufficient collection intervals: need two consecutive valid scrapes."
	}

	severity := make(map[failureID]string)
	for _, finding := range r.issues {
		kind := finding.kind
		if kind != "" {
			severity[failureID{finding.component, finding.signal, kind}] = finding.severity
			if kind != "queue" {
				continue
			}
		}
		view.Issues = append(view.Issues, issueView{finding.severity, finding.component, finding.text, finding.value})
	}

	groups := map[string]map[string][]measurement{}
	for _, m := range r.components {
		for _, signal := range []string{"logs", "metrics", "traces"} {
			if (m.signal != "" && m.signal != signal) || !observedForSignal(m, signal) {
				continue
			}
			if groups[signal] == nil {
				groups[signal] = map[string][]measurement{}
			}
			groups[signal][m.role] = append(groups[signal][m.role], m)
		}
	}
	for _, signal := range []string{"logs", "metrics", "traces"} {
		roles := groups[signal]
		if len(roles) == 0 {
			continue
		}
		section := signalView{Name: strings.ToUpper(signal)}
		for _, role := range []string{"receiver", "processor", "exporter"} {
			rows := roles[role]
			if len(rows) == 0 {
				continue
			}
			sort.Slice(rows, func(i, j int) bool {
				if rows[i].component != rows[j].component {
					return rows[i].component < rows[j].component
				}
				return rows[i].identity < rows[j].identity
			})
			group := componentGroupView{Name: roleName(role)}
			counts := make(map[string]int)
			for _, m := range rows {
				counts[m.component]++
			}
			seen := make(map[string]int)
			for _, m := range rows {
				seen[m.component]++
				name := m.component
				if counts[m.component] > 1 {
					name = fmt.Sprintf("%s [series %d]", name, seen[m.component])
				}
				value := ""
				if m.available[signal] {
					value = rateText(m.rates[signal])
				}
				component := componentView{Name: name, Value: value}
				if role == "exporter" && m.queueSignals[signal] {
					component.Queue = queueText(m)
					component.QueueSeverity = severity[failureID{m.component, signal, "queue"}]
				}
				for _, kind := range []string{"refused", "send", "enqueue"} {
					failure, ok := m.failures[counterViewKey(signal, kind)]
					if !ok || failure.total <= 0 {
						continue
					}
					component.Failures = append(component.Failures, failureView{
						Severity: severity[failureID{m.component, signal, kind}],
						Label:    failureName(kind), Rate: rateText(failure.rate), Total: fmt.Sprintf("%.0f", failure.total),
					})
				}
				group.Components = append(group.Components, component)
			}
			section.Groups = append(section.Groups, group)
		}
		if len(section.Groups) > 0 {
			view.Signals = append(view.Signals, section)
		}
	}
	view.Resources = resourceLines(r)
	return view
}

func observedForSignal(m measurement, signal string) bool {
	if m.available[signal] || m.queueSignals[signal] {
		return true
	}
	for _, kind := range []string{"refused", "send", "enqueue"} {
		if failure, ok := m.failures[counterViewKey(signal, kind)]; ok && failure.total > 0 {
			return true
		}
	}
	return false
}
func roleName(role string) string {
	switch role {
	case "receiver":
		return "Receivers"
	case "processor":
		return "Processors"
	case "exporter":
		return "Exporters"
	default:
		return role
	}
}
func failureName(kind string) string {
	switch kind {
	case "refused":
		return "Refused"
	case "send":
		return "Send failures"
	case "enqueue":
		return "Enqueue failures"
	default:
		return kind
	}
}
func queueText(m measurement) string {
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
func resourceLines(r result) []string {
	var lines []string
	if r.hasCPU {
		lines = append(lines, fmt.Sprintf("CPU       %.0fm avg     %.0fm peak", r.cpuAvg*1000, r.cpuPeak*1000))
	}
	if r.hasRSS {
		if r.hasRSSPeak {
			lines = append(lines, fmt.Sprintf("Memory    %s      %s peak", bytesText(r.rss), bytesText(r.rssPeak)))
		} else {
			lines = append(lines, fmt.Sprintf("Memory    %s", bytesText(r.rss)))
		}
	} else if r.hasRSSPeak {
		lines = append(lines, fmt.Sprintf("Memory    %s peak", bytesText(r.rssPeak)))
	}
	if r.hasHeap {
		lines = append(lines, fmt.Sprintf("Heap      %s", bytesText(r.heap)))
	}
	if r.hasUptime {
		lines = append(lines, fmt.Sprintf("Uptime    %s", uptimeText(r.uptime)))
	}
	return lines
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
	days, hours, minutes := mins/1440, mins%1440/60, mins%60
	if days > 0 {
		return fmt.Sprintf("%dd %dh %dm", days, hours, minutes)
	}
	if hours > 0 {
		return fmt.Sprintf("%dh %dm", hours, minutes)
	}
	return fmt.Sprintf("%dm", minutes)
}

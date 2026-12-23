package otellens

import (
	"embed"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"text/template"
)

//go:embed templates/report.tmpl
var reportTemplates embed.FS

var terminalReport = template.Must(template.New("report.tmpl").Funcs(template.FuncMap{
	"number":           formatNumber,
	"column":           componentColumnWidth,
	"heading":          signalColumnWidth,
	"count":            formatCount,
	"rate":             formatRate,
	"percent":          formatPercent,
	"growth":           formatGrowth,
	"bytes":            bytesText,
	"duration":         durationText,
	"uptime":           uptimeText,
	"milli":            formatMilli,
	"hasProcessorPair": hasProcessorPair,
}).ParseFS(reportTemplates, "templates/report.tmpl"))

type reportView struct {
	Samples               int
	ElapsedSeconds        float64
	Scrapes               scrapeView
	InsufficientIntervals bool
	Resources             resourceView
	Signals               []signalView
}
type scrapeView struct{ Attempted, Successful, Failed int }
type resourceView struct {
	HasAny, HasCPU, HasRSS, HasRSSPeak, HasHeap, HasUptime bool
	CPUAvg, CPUPeak, RSS, RSSPeak, Heap, Uptime            float64
}
type signalView struct {
	Name, Unit string
	// ColumnWidth is shared with component rows and grows as rows are prepared.
	ColumnWidth *int
	Groups      []componentGroupView
}
type componentGroupView struct {
	Name       string
	Components []componentView
}
type componentView struct {
	Name               string
	ColumnWidth        *int
	HasRate            bool
	Rate               float64
	HasProcessorPair   bool
	Incoming, Outgoing float64
	Queue              *queueView
	Failures           []failureView
}
type queueView struct {
	Current, Ongoing, HasPeak, HasGrowth bool
	Severity                             string
	Size, Capacity, Utilization          float64
	Peak, Growth                         float64
}
type failureView struct {
	Kind, Severity string
	Rate, Total    float64
}
type findingID struct{ component, signal, identity, kind string }
type componentGroupKey struct{ signal, role string }

var reportSignals = []struct{ name, heading, unit string }{
	{"logs", "LOGS", "records/s"},
	{"metrics", "METRICS", "points/s"},
	{"traces", "TRACES", "spans/s"},
}
var reportRoles = []struct{ name, heading string }{
	{"receiver", "Receivers"},
	{"processor", "Processors"},
	{"exporter", "Exporters"},
}

func report(r result) string {
	view := prepareReport(r)
	var output strings.Builder
	aligned := tabwriter.NewWriter(&output, 0, 4, 2, ' ', 0)
	if err := terminalReport.ExecuteTemplate(aligned, "report", view); err != nil {
		panic(fmt.Errorf("render report: %w", err))
	}
	if err := aligned.Flush(); err != nil {
		panic(fmt.Errorf("align report: %w", err))
	}
	return output.String()
}

func prepareReport(r result) reportView {
	view := reportView{
		ElapsedSeconds:        r.elapsed,
		Samples:               r.samples,
		Scrapes:               scrapeView{Attempted: r.attempted, Successful: r.samples, Failed: r.attempted - r.samples},
		InsufficientIntervals: r.samples > 0 && !r.hasValidInterval,
		Resources: resourceView{
			HasAny: r.hasCPU || r.hasRSS || r.hasRSSPeak || r.hasHeap || r.hasUptime,
			HasCPU: r.hasCPU, HasRSS: r.hasRSS, HasRSSPeak: r.hasRSSPeak,
			HasHeap: r.hasHeap, HasUptime: r.hasUptime,
			CPUAvg: r.cpuAvg, CPUPeak: r.cpuPeak, RSS: r.rss, RSSPeak: r.rssPeak,
			Heap: r.heap, Uptime: r.uptime,
		},
	}
	if r.attempted <= r.samples {
		view.Scrapes.Attempted = 0
	}

	findings := make(map[findingID]issue, len(r.issues))
	for _, finding := range r.issues {
		findings[findingID{finding.component, finding.signal, finding.identity, finding.kind}] = finding
	}
	groups := groupMeasurements(r.components, findings)
	for _, signal := range reportSignals {
		section := signalView{Name: signal.heading, Unit: signal.unit, ColumnWidth: new(int)}
		for _, role := range reportRoles {
			rows := groups[componentGroupKey{signal.name, role.name}]
			if len(rows) == 0 {
				continue
			}
			sort.Slice(rows, func(i, j int) bool {
				if rows[i].component != rows[j].component {
					return rows[i].component < rows[j].component
				}
				return rows[i].identity < rows[j].identity
			})
			group := componentGroupView{Name: role.heading}
			counts, seen := countDisplayNames(rows), make(map[string]int)
			for _, m := range rows {
				name := displayComponentName(m)
				seen[name]++
				if counts[name] > 1 {
					name = fmt.Sprintf("%s [series %d]", name, seen[displayComponentName(m)])
				}
				component := makeComponent(m, signal.name, name, findings)
				component.ColumnWidth = section.ColumnWidth
				if len(name) > *section.ColumnWidth {
					*section.ColumnWidth = len(name)
				}
				group.Components = append(group.Components, component)
			}
			section.Groups = append(section.Groups, group)
		}
		if len(section.Groups) > 0 {
			view.Signals = append(view.Signals, section)
		}
	}
	return view
}

func groupMeasurements(measurements []measurement, findings map[findingID]issue) map[componentGroupKey][]measurement {
	groups := make(map[componentGroupKey][]measurement)
	for _, m := range measurements {
		for _, signal := range reportSignals {
			if m.signal != "" && m.signal != signal.name {
				continue
			}
			if !observedForSignal(m, signal.name, findings) {
				continue
			}
			key := componentGroupKey{signal.name, m.role}
			groups[key] = append(groups[key], m)
		}
	}
	return groups
}

func observedForSignal(m measurement, signal string, findings map[findingID]issue) bool {
	if m.available[signal] || m.queueSignals[signal] {
		return true
	}
	for _, kind := range []string{"refused", "send", "enqueue"} {
		if failure, ok := m.failures[counterViewKey(signal, kind)]; ok && failure.total > 0 {
			return true
		}
	}
	_, historicalQueueFinding := findings[findingID{m.component, signal, m.identity, "queue"}]
	return historicalQueueFinding
}

func makeComponent(m measurement, signal, name string, findings map[findingID]issue) componentView {
	component := componentView{Name: name, HasRate: m.available[signal], Rate: m.rates[signal]}
	if m.role == "processor" && m.processorIncomingAvailable[signal] && m.processorOutgoingAvailable[signal] && m.processorIncomingWindow[signal] == m.processorOutgoingWindow[signal] {
		component.HasProcessorPair = true
		component.Incoming = m.processorIncoming[signal]
		component.Outgoing = m.processorOutgoing[signal]
	}
	queueFinding, hasQueueFinding := findings[findingID{m.component, signal, m.identity, "queue"}]
	if m.queueSignals[signal] && m.hasQueue {
		component.Queue = &queueView{
			Current: true, Ongoing: m.queue > queueWarningThreshold,
			HasPeak: m.hasQueuePeak, HasGrowth: m.hasQueueGrowth && math.Abs(m.queueGrowth) >= 0.1,
			Severity: queueFinding.severity,
			Size:     m.queueSize, Capacity: m.queueCapacity, Utilization: m.queue,
			Peak: m.queuePeak, Growth: m.queueGrowth,
		}
	} else if hasQueueFinding {
		component.Queue = &queueView{Severity: queueFinding.severity, HasPeak: true, Peak: queueFinding.value}
	}
	for _, kind := range []string{"refused", "send", "enqueue"} {
		failure, ok := m.failures[counterViewKey(signal, kind)]
		if !ok || failure.total <= 0 {
			continue
		}
		finding := findings[findingID{m.component, signal, m.identity, kind}]
		component.Failures = append(component.Failures, failureView{Kind: kind, Severity: finding.severity, Rate: failure.rate, Total: failure.total})
	}
	return component
}

func displayComponentName(m measurement) string {
	name := m.component
	if m.role == "receiver" {
		if transport := verifiedTransport(m.identity); transport != "" {
			name += "/" + transport
		}
	}
	return name
}

func countDisplayNames(rows []measurement) map[string]int {
	counts := make(map[string]int, len(rows))
	for _, m := range rows {
		counts[displayComponentName(m)]++
	}
	return counts
}

func verifiedTransport(identity string) string {
	for _, label := range strings.Split(identity, ",") {
		name, value, ok := strings.Cut(label, "=")
		if !ok || name != "transport" {
			continue
		}
		value = strings.Trim(value, `"`)
		switch value {
		case "grpc", "http":
			return value
		}
	}
	return ""
}

func hasProcessorPair(components []componentView) bool {
	for _, component := range components {
		if component.HasProcessorPair {
			return true
		}
	}
	return false
}

func componentColumnWidth(width *int) int { return *width }
func signalColumnWidth(width *int) int    { return *width + 4 }
func formatNumber(value float64) string {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return "0"
	}
	return commaInteger(int64(math.Round(value)))
}
func formatCount(value int) string {
	return commaInteger(int64(value))
}
func formatRate(value float64) string {
	if value > 0 && value < 0.1 {
		return "<0.1"
	}
	if math.Abs(value) < 10 {
		return fmt.Sprintf("%.1f", value)
	}
	return formatNumber(value)
}
func formatPercent(value float64) string { return formatNumber(value) + "%" }
func formatGrowth(value float64) string  { return fmt.Sprintf("%+.1f", value) }
func formatMilli(value float64) string   { return formatNumber(value*1000) + "m" }
func commaInteger(value int64) string {
	negative := value < 0
	if negative {
		value = -value
	}
	text := strconv.FormatInt(value, 10)
	for i := len(text) - 3; i > 0; i -= 3 {
		text = text[:i] + "," + text[i:]
	}
	if negative {
		return "-" + text
	}
	return text
}
func bytesText(value float64) string {
	if value >= 1<<30 {
		return formatNumber(value/(1<<30)) + " GiB"
	}
	return formatNumber(value/(1<<20)) + " MiB"
}
func durationText(value float64) string {
	if value < 0 {
		value = 0
	}
	return fmt.Sprintf("%.0fs", value)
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

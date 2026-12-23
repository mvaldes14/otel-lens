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
	CollectorName         string
	CollectorIdentityKind string
	Summary               string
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
	Name                         string
	Components                   []componentView
	RateWidth, InWidth, OutWidth int
}
type componentView struct {
	Name                         string
	ColumnWidth                  *int
	HasRate                      bool
	Rate                         float64
	HasProcessorPair             bool
	ShowProcessorPair            bool
	Incoming, Outgoing           float64
	DimIdle                      bool
	RateWidth, InWidth, OutWidth int
	Queue                        *queueView
	Failures                     []failureView
}
type queueView struct {
	Current, Ongoing, HasPeak, HasGrowth, Inline bool
	Severity                                     string
	Size, Capacity, Utilization                  float64
	Peak, Growth                                 float64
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
	return reportWithStyle(r, false)
}

func reportWithStyle(r result, dimIdle bool) string {
	view := prepareReport(r, dimIdle)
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

func prepareReport(r result, dimIdle bool) reportView {
	view := reportView{
		ElapsedSeconds:        r.elapsed,
		Samples:               r.samples,
		CollectorName:         r.collectorName,
		CollectorIdentityKind: r.collectorIdentityKind,
		Summary:               operationalSummary(r),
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
				component.DimIdle = dimIdle && component.HasRate && component.Rate == 0
				if component.HasProcessorPair {
					component.DimIdle = dimIdle && component.Incoming == 0 && component.Outgoing == 0
				}
				if len(name) > *section.ColumnWidth {
					*section.ColumnWidth = len(name)
				}
				group.Components = append(group.Components, component)
			}
			groupHasPair := role.name == "processor" && hasProcessorPair(group.Components)
			if groupHasPair {
				group.InWidth, group.OutWidth = len("In/s"), len("Out/s")
			}
			for i := range group.Components {
				component := &group.Components[i]
				component.ShowProcessorPair = groupHasPair
				if component.HasProcessorPair {
					if width := len(formatRate(component.Incoming)); width > group.InWidth {
						group.InWidth = width
					}
					if width := len(formatRate(component.Outgoing)); width > group.OutWidth {
						group.OutWidth = width
					}
				} else if component.HasRate {
					if width := len(formatRate(component.Rate)); width > group.InWidth {
						group.InWidth = width
					}
				}
				if component.HasRate && len(formatRate(component.Rate)) > group.RateWidth {
					group.RateWidth = len(formatRate(component.Rate))
				}
			}
			for i := range group.Components {
				group.Components[i].RateWidth = group.RateWidth
				group.Components[i].InWidth = group.InWidth
				group.Components[i].OutWidth = group.OutWidth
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
	if m.available[signal] || (m.role == "processor" && m.processors[signal].incoming.available) || m.queueSignals[signal] {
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
	processor := m.processors[signal]
	component := componentView{Name: name, HasRate: m.available[signal], Rate: m.rates[signal]}
	if m.role == "processor" && processor.incoming.available {
		component.HasRate = true
		component.Rate = processor.incoming.rate
	}
	if m.role == "processor" && processor.incoming.available && processor.outgoing.available && sameIntervals(processor.incoming.intervals, processor.outgoing.intervals) {
		component.HasProcessorPair = true
		component.Incoming = processor.incoming.rate
		component.Outgoing = processor.outgoing.rate
	}
	queueFinding, hasQueueFinding := findings[findingID{m.component, signal, m.identity, "queue"}]
	if m.queueSignals[signal] && m.hasQueue {
		component.Queue = &queueView{
			Current: true, Ongoing: m.queue > queueWarningThreshold,
			HasPeak: m.hasQueuePeak, HasGrowth: m.hasQueueGrowth && math.Abs(m.queueGrowth) >= 0.1,
			Inline:   m.queueSize == 0 && m.queuePeak == 0 && !hasQueueFinding && (!m.hasQueueGrowth || math.Abs(m.queueGrowth) < 0.1),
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
	if m.role == "receiver" && m.component == "otlp" && (m.transport == "grpc" || m.transport == "http") {
		name += "/" + m.transport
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

func operationalSummary(r result) string {
	if !r.hasReceiverRefusalEvaluation && !r.hasExporterSendFailureEvaluation && !r.hasExporterEnqueueFailureEvaluation && !r.hasQueueEvaluation {
		return ""
	}
	severity := ""
	receivers, exporters := map[findingKey]bool{}, map[findingKey]bool{}
	ongoing, recovered, historical := map[findingKey]bool{}, map[findingKey]bool{}, map[findingKey]bool{}
	for _, finding := range r.issues {
		if severityRank(finding.severity) > severityRank(severity) {
			severity = finding.severity
		}
		key := findingKey{component: finding.component, identity: finding.identity}
		if finding.kind == "queue" {
			key.signal = finding.signal
		}
		switch finding.kind {
		case "refused":
			receivers[key] = true
		case "send", "enqueue":
			exporters[key] = true
		case "queue":
			if current, active := queueObservation(r.components, finding); !current {
				historical[key] = true
			} else if active {
				ongoing[key] = true
			} else {
				recovered[key] = true
			}
		}
	}
	parts := []string{}
	if severity == "" {
		parts = append(parts, "No issues observed")
	} else {
		parts = append(parts, severity)
	}
	if len(receivers) > 0 {
		parts = append(parts, fmt.Sprintf("%d receiver refusal%s observed in window", len(receivers), plural(len(receivers))))
	}
	if len(exporters) > 0 {
		parts = append(parts, fmt.Sprintf("%d exporter%s with failures observed in window", len(exporters), plural(len(exporters))))
	}
	if len(ongoing) > 0 {
		parts = append(parts, fmt.Sprintf("%d queue%s under pressure", len(ongoing), plural(len(ongoing))))
	}
	if len(recovered) > 0 {
		parts = append(parts, fmt.Sprintf("%d queue%s recovered", len(recovered), plural(len(recovered))))
	}
	if len(historical) > 0 {
		parts = append(parts, fmt.Sprintf("%d historical queue finding%s", len(historical), plural(len(historical))))
	}
	queueCount, peak := 0, 0.0
	for _, m := range r.components {
		if !m.hasQueuePeak {
			continue
		}
		count := m.queueSeriesCount
		if count == 0 {
			count = 1
		}
		queueCount += count
		if m.queuePeak > peak {
			peak = m.queuePeak
		}
	}
	if severity == "" && queueCount > 0 {
		parts = append(parts, fmt.Sprintf("%d queue%s", queueCount, plural(queueCount)))
	}
	if queueCount > 0 {
		parts = append(parts, formatPercent(peak)+" peak occupancy")
	}
	return strings.Join(parts, " · ")
}

func queueObservation(components []measurement, finding issue) (current, active bool) {
	for _, component := range components {
		if component.role != "exporter" || component.component != finding.component || component.identity != finding.identity || !component.hasQueue {
			continue
		}
		if component.signal == finding.signal || component.signal == "" && component.queueSignals[finding.signal] {
			return true, component.queue > queueWarningThreshold
		}
	}
	return false, false
}

func plural(count int) string {
	if count == 1 {
		return ""
	}
	return "s"
}

func sameIntervals(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return len(a) > 0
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
	decimal := fmt.Sprintf("%.1f", value)
	integer, fraction, _ := strings.Cut(decimal, ".")
	whole, err := strconv.ParseInt(integer, 10, 64)
	if err != nil {
		return decimal
	}
	if whole == 0 && strings.HasPrefix(integer, "-") {
		return "-0." + fraction
	}
	return commaInteger(whole) + "." + fraction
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

package otellens

import (
	"embed"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"text/template"
)

//go:embed templates/report.tmpl
var reportTemplates embed.FS

var terminalReport = template.Must(template.New("report.tmpl").Funcs(template.FuncMap{
	"count":    formatCount,
	"duration": durationText,
}).ParseFS(reportTemplates, "templates/report.tmpl"))

type reportView struct {
	Samples               int
	ElapsedSeconds        float64
	CollectorName         string
	CollectorIdentityKind string
	Summary               string
	Scrapes               scrapeView
	InsufficientIntervals bool
	Layout                reportLayout
	Resources             []reportRow
	Signals               []signalView
}
type scrapeView struct{ Attempted, Successful, Failed int }
type signalView struct {
	Name   string
	Groups []componentGroupView
}
type componentGroupView struct {
	Header     reportRow
	Components []componentView
}
type componentView struct {
	Row     reportRow
	DimIdle bool
	Details []reportRow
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
	if err := terminalReport.ExecuteTemplate(&output, "report", view); err != nil {
		panic(fmt.Errorf("render report: %w", err))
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
		Resources:             resourceRows(r),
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
		section := signalView{Name: signal.heading}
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
			group := componentGroupView{Header: reportRow{Indent: reportGroupIndent, Label: role.heading, Values: []string{signal.unit}}}
			counts, seen := countDisplayNames(rows), make(map[string]int)
			for _, m := range rows {
				name := displayComponentName(m)
				seen[name]++
				if counts[name] > 1 {
					name = fmt.Sprintf("%s [series %d]", name, seen[displayComponentName(m)])
				}
				component := makeComponent(m, signal.name, name, findings, dimIdle)
				group.Components = append(group.Components, component)
			}
			for _, component := range group.Components {
				if len(component.Row.Values) == 2 {
					group.Header.Values = []string{"In (" + signal.unit + ")", "Out (" + signal.unit + ")"}
					break
				}
			}
			section.Groups = append(section.Groups, group)
		}
		if len(section.Groups) > 0 {
			view.Signals = append(view.Signals, section)
		}
	}
	view.Layout = measureReportLayout(view)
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

func makeComponent(m measurement, signal, name string, findings map[findingID]issue, dimIdle bool) componentView {
	processor := m.processors[signal]
	component := componentView{Row: reportRow{Indent: reportComponentIndent, Label: name}}
	hasRate, rate := m.available[signal], m.rates[signal]
	if m.role == "processor" && processor.incoming.available {
		hasRate, rate = true, processor.incoming.rate
	}
	if hasRate {
		component.Row.Values = []string{formatRate(rate)}
		component.DimIdle = dimIdle && rate == 0
	}
	if m.role == "processor" && processor.incoming.available && processor.outgoing.available && sameIntervals(processor.incoming.intervals, processor.outgoing.intervals) {
		component.Row.Values = []string{formatRate(processor.incoming.rate), formatRate(processor.outgoing.rate)}
		component.DimIdle = dimIdle && processor.incoming.rate == 0 && processor.outgoing.rate == 0
	}
	queueFinding, hasQueueFinding := findings[findingID{m.component, signal, m.identity, "queue"}]
	queueLabel := severityLabel(queueFinding.severity, "Queue")
	if m.queueSignals[signal] && m.hasQueue {
		values := []string{formatNumber(m.queueSize) + "/" + formatNumber(m.queueCapacity) + " · " + formatPercent(m.queue)}
		if m.hasQueuePeak {
			values = append(values, formatPercent(m.queuePeak)+" peak")
		}
		if queueFinding.severity != "" {
			if m.queue > queueWarningThreshold {
				values[len(values)-1] += " · pressure ongoing"
			} else {
				values[len(values)-1] += " · pressure recovered"
			}
		}
		component.Details = append(component.Details, reportRow{Indent: reportDetailIndent, Label: queueLabel, Values: values})
		if m.hasQueueGrowth && math.Abs(m.queueGrowth) >= 0.1 {
			component.Details = append(component.Details, reportRow{Indent: reportDetailIndent, Label: "Growth", Values: []string{formatGrowth(m.queueGrowth) + "/s"}})
		}
	} else if hasQueueFinding {
		component.Details = append(component.Details, reportRow{Indent: reportDetailIndent, Label: queueLabel, Values: []string{"latest unavailable", formatPercent(queueFinding.value) + " peak · historical pressure"}})
	}
	for _, kind := range []string{"refused", "send", "enqueue"} {
		failure, ok := m.failures[counterViewKey(signal, kind)]
		if !ok || failure.total <= 0 {
			continue
		}
		finding := findings[findingID{m.component, signal, m.identity, kind}]
		label := map[string]string{"refused": "Refused", "send": "Send failures", "enqueue": "Enqueue failures"}[kind]
		component.Details = append(component.Details, reportRow{
			Indent: reportDetailIndent, Label: severityLabel(finding.severity, label),
			Values: []string{formatRate(failure.rate) + "/s · " + formatNumber(failure.total) + " total"},
		})
	}
	return component
}

func severityLabel(severity, label string) string {
	if severity != "" {
		return severity + " " + label
	}
	return label
}

func resourceRows(r result) []reportRow {
	var rows []reportRow
	add := func(label string, values ...string) {
		rows = append(rows, reportRow{Indent: reportGroupIndent, Label: label, Values: values})
	}
	if r.hasCPU {
		add("CPU", formatMilli(r.cpuAvg)+" avg", formatMilli(r.cpuPeak)+" peak")
	}
	if r.hasRSS || r.hasRSSPeak {
		values := []string{"latest unavailable"}
		if r.hasRSS {
			values[0] = bytesText(r.rss)
		}
		if r.hasRSSPeak {
			values = append(values, bytesText(r.rssPeak)+" peak")
		}
		add("Memory RSS", values...)
	}
	if r.hasHeap {
		add("Heap used", bytesText(r.heap))
	}
	if r.hasUptime {
		add("Uptime", uptimeText(r.uptime))
	}
	return rows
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
func formatMilli(value float64) string   { return formatNumber(value*1000) + " mCPU" }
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

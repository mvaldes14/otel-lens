package report

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/mvaldes14/otel-lens/internal/metrics"
	"github.com/mvaldes14/otel-lens/internal/rules"
)

// InspectOverview is the standalone inspect projection. Diagnose deliberately
// embeds the original Inspect report, without the overview or non-log checks.
type InspectOverview struct {
	Inspect
	OperationalOverview    operationalOverview          `json:"operational_overview"`
	QueuePressureBySignal  []inspectSignalQueuePressure `json:"queue_pressure_by_signal,omitempty"`
	ExporterFailureRules   []inspectCounterRule         `json:"exporter_failure_rules"`
	ReceiverRefusalRules   []inspectCounterRule         `json:"receiver_refusal_rules"`
	ExporterInvestigations []exporterInvestigation      `json:"exporter_investigations,omitempty"`
	QueueContext           *queueContext                `json:"queue_context,omitempty"`

	queueFindingSeries map[*rules.QueueWindow]overviewSeries // text-only links proved by MatchesFindingSeries
	componentNames     *metrics.ComponentNameEvidence
}

type operationalOverview struct {
	BatchObservations []overviewGroup `json:"batch_observations,omitempty"`

	Groups             []overviewGroup         `json:"groups"`
	PipelineIdentity   string                  `json:"pipeline_identity"`
	ProcessorOperation string                  `json:"processor_operation"`
	StageLatency       string                  `json:"stage_latency"`
	OtherSignals       string                  `json:"other_signals"`
	ResourceLimits     string                  `json:"resource_limits"`
	ProcessBudgets     *overviewProcessBudgets `json:"process_budgets,omitempty"`
	MeasurementGaps    []measurementGap        `json:"measurement_gaps"`
	ProcessorItemRates []overviewGroup         `json:"processor_item_rates"`

	ProcessorDuration      []processorDurationGroup `json:"processor_duration"`
	BatchSizeDistributions []batchSizeGroup         `json:"batch_size_distributions,omitempty"`
}

type measurementGap struct {
	Measurement string `json:"measurement"`
	State       string `json:"state"`
	Next        string `json:"next"`
}

type overviewGroup struct {
	Kind   metrics.OverviewKind `json:"kind"`
	Scope  string               `json:"scope"`
	Role   string               `json:"role,omitempty"`
	Signal string               `json:"signal,omitempty"`
	Unit   string               `json:"unit"`
	Series []overviewSeries     `json:"series"`
	Gaps   []string             `json:"gaps"`
}

type overviewSeries struct {
	Label      string            `json:"series"`
	Component  string            `json:"component,omitempty"`
	Metrics    []string          `json:"metrics"`
	State      string            `json:"state"`
	Rate       *overviewInterval `json:"rate,omitempty"`
	Delta      *overviewInterval `json:"delta,omitempty"`
	Instant    *overviewInstant  `json:"instant,omitempty"`
	Queue      *overviewQueue    `json:"queue,omitempty"`
	CPUAverage *overviewInterval `json:"average,omitempty"`
	CPUPeak    *overviewInterval `json:"peak_sampled,omitempty"`
	RSSGrowth  *overviewInterval `json:"growth,omitempty"`
	RSSPeak    *overviewRSSPeak  `json:"rss_peak_sampled,omitempty"`
	Gaps       []string          `json:"gaps"`

	componentName string // never serialized; populated only on text opt-in
	stats         overviewSeriesStats
}

type overviewSeriesStats struct {
	rateAverage, ratePeak float64
	hasRate               bool
	queuePeak             float64 // percentage of capacity
	hasQueuePeak          bool
	totalIncrease         float64
	hasIncrease           bool
}

func summarizeOverviewSeries(series metrics.OverviewSeries, kind metrics.OverviewKind) (stats overviewSeriesStats) {
	var deltaTotal, seconds float64
	for _, w := range series.Windows {
		elapsed := w.Through.At.Sub(w.From.At).Seconds()
		switch {
		case kind.IsQueue():
			stats.observeQueuePoint(w.From)
			stats.observeQueuePoint(w.Through)
		case kind == metrics.BatchTimeoutTrigger || kind == metrics.BatchSizeTrigger:
			stats.totalIncrease += w.Value
			stats.hasIncrease = true
		case kind != metrics.ProcessRSS && elapsed > 0:
			delta := w.Through.Value - w.From.Value
			if delta < 0 {
				continue
			}
			deltaTotal += delta
			seconds += elapsed
			if w.Value > stats.ratePeak {
				stats.ratePeak = w.Value
			}
			stats.hasRate = true
		}
	}
	if kind.IsQueue() && series.Latest != nil {
		stats.observeQueuePoint(*series.Latest)
	}
	if stats.hasRate && seconds > 0 {
		stats.rateAverage = deltaTotal / seconds
	}
	return stats
}

func (s *overviewSeriesStats) observeQueuePoint(point metrics.OverviewPoint) {
	if point.Capacity <= 0 {
		return
	}
	s.hasQueuePeak = true
	if occupancy := 100 * point.Value / point.Capacity; occupancy > s.queuePeak {
		s.queuePeak = occupancy
	}
}

func (s overviewSeries) stale() bool {
	return slices.Contains(s.Gaps, "newer_evidence_unavailable")
}

type overviewInterval struct {
	inspectWindow
	Value  float64           `json:"value"`
	Budget *budgetComparison `json:"budget_comparison,omitempty"`
}

type overviewRSSPeak struct {
	overviewInterval
	At time.Time `json:"at"`
}

type overviewInstant struct {
	At    time.Time `json:"at"`
	Value float64   `json:"value"`
}

type overviewQueue struct {
	At               time.Time         `json:"at"`
	Size             float64           `json:"size"`
	Capacity         float64           `json:"capacity"`
	OccupancyPercent float64           `json:"occupancy_percent"`
	Trend            *overviewInterval `json:"occupancy_change_percentage_points"`
	NetRate          *overviewInterval `json:"net_rate_queue_units_per_second,omitempty"`
	SecondsToFull    *float64          `json:"estimated_seconds_to_full,omitempty"`
	Failures         *queueFailures    `json:"failures_during_trend,omitempty"`
}

type queueFailures struct {
	Enqueue *rules.CounterDelta `json:"enqueue_failed_log_records"`
	Send    *rules.CounterDelta `json:"send_failed_log_records"`
}

func NewInspectOverview(result metrics.Result, cadence time.Duration, claim string, showComponentNames bool) InspectOverview {
	return NewInspectOverviewWithBudgets(result, cadence, claim, showComponentNames, ProcessBudgets{})
}

func NewInspectOverviewWithBudgets(result metrics.Result, cadence time.Duration, claim string, showComponentNames bool, budgets ProcessBudgets) InspectOverview {
	runtime := evaluateRuntimeWithCounters(result, cadence, claim, metrics.NormalizeInspectCountersWithQueues)
	r := InspectOverview{Inspect: projectInspect(result, runtime), queueFindingSeries: make(map[*rules.QueueWindow]overviewSeries)}
	if showComponentNames {
		r.componentNames = runtime.queues.ComponentNameEvidence()
	}
	pressure := map[string]rules.QueuePressureReport{"logs": runtime.pressure}
	for _, check := range rules.EvaluateNonLogQueuePressure(runtime.queues, cadence) {
		pressure[check.Signal] = check.QueuePressureReport
		r.QueuePressureBySignal = append(r.QueuePressureBySignal, projectQueuePressure(check.Signal, check.QueuePressureReport))
	}
	failures := map[string][]investigationCounter{}
	for _, check := range runtime.counters {
		if check.Scope == "exporter" {
			failures["logs"] = append(failures["logs"], investigationCounter{check, "log_records"})
		}
	}
	for _, data := range metrics.NormalizeNonLogExporterFailures(runtime.queues) {
		check := rules.EvaluateCounterChange(data, cadence)
		failures[data.Signal] = append(failures[data.Signal], investigationCounter{check, data.Unit})
		r.ExporterFailureRules = append(r.ExporterFailureRules, projectCounterRule(check, data.Signal, data.Unit))
	}
	for _, data := range metrics.NormalizeNonLogReceiverRefusals(runtime.queues) {
		check := rules.EvaluateCounterChange(data, cadence)
		r.ReceiverRefusalRules = append(r.ReceiverRefusalRules, projectCounterRule(check, data.Signal, data.Unit))
	}
	groups := metrics.ObserveOverviewWithQueues(result, cadence, runtime.queues)
	labels := overviewComponentLabels(groups)
	o := operationalOverview{
		Groups:                 make([]overviewGroup, 0, len(groups)),
		PipelineIdentity:       "unverified",
		ProcessorOperation:     "unknown",
		StageLatency:           "not_measured",
		BatchObservations:      projectBatchObservations(metrics.ObserveBatch(result, cadence, runtime.queues), r.componentNames),
		BatchSizeDistributions: projectBatchSizes(metrics.ObserveBatchSizes(result, cadence, runtime.queues), r.componentNames),
		OtherSignals:           "unknown",
		ResourceLimits:         "unknown",
		ProcessBudgets:         projectProcessBudgets(budgets),
		MeasurementGaps: []measurementGap{
			{
				Measurement: "request_batch_and_wire_size", State: "not_measured",
				Next: "Verify a size histogram or counter at the specific request, queue, batch, or wire boundary; HTTP body size is not log payload size.",
			},
			{
				Measurement: "processing_duration", State: "not_measured",
				Next: "Verify a direct duration histogram with component and signal identity; HTTP request duration is not Collector stage timing.",
			},
		},
	}
	for _, group := range groups {
		g := overviewGroup{Kind: group.Kind, Signal: group.Signal, Scope: "instance", Gaps: group.Gaps,
			Series: make([]overviewSeries, 0, len(group.Series))}
		if group.Signal != "" {
			g.Scope, g.Role = "component", group.Role
		}
		_, g.Unit = overviewDescription(group.Kind)
		queueCounts := make(map[string]int) // preserve legacy logs uniqueness policy
		if group.Kind == metrics.ExporterQueue {
			for _, series := range group.Series {
				queueCounts[series.Identity.Component().ID()]++
			}
		}
		for i, series := range group.Series {
			s := overviewSeries{Label: overviewSeriesLabel(i), Metrics: []string{series.Metric}, Gaps: series.Gaps,
				stats: summarizeOverviewSeries(series, group.Kind)}
			component := series.Identity.Component()
			s.Component = labels[component]
			var interval *overviewInterval
			if n := len(series.Windows); n > 0 {
				interval = projectOverviewWindow(&series.Windows[n-1])
			}
			switch group.Kind {
			case metrics.ExporterQueue, metrics.ExporterMetricsQueue, metrics.ExporterTracesQueue:
				s.Metrics = append(s.Metrics, metrics.QueueCapacityFamily)
				if p := series.Latest; p != nil {
					s.Queue = &overviewQueue{At: p.At, Size: p.Value, Capacity: p.Capacity, OccupancyPercent: 100 * (p.Value / p.Capacity)}
					if interval != nil && interval.Through.Equal(p.At) {
						s.Queue.Trend = interval
					}
					rate, eta := series.QueueTrend()
					s.Queue.NetRate = projectOverviewWindow(rate)
					if runtime.queues.Gap == "" {
						s.Queue.SecondsToFull = eta
					}
					if group.Signal == "logs" && rate != nil {
						s.Queue.Failures = &queueFailures{}
						if queueCounts[component.ID()] == 1 && !slices.Contains(group.Gaps, "unsupported_or_unattributed_series") {
							for _, counter := range runtime.counters {
								switch counter.ID {
								case "RUN002":
									s.Queue.Failures.Enqueue = counter.ExporterInterval(series, rate.From.At, rate.Through.At)
								case "RUN003":
									s.Queue.Failures.Send = counter.ExporterInterval(series, rate.From.At, rate.Through.At)
								}
							}
						}
					}
				}
			case metrics.ProcessRSS, metrics.ProcessHeap, metrics.ProcessUptime,
				metrics.ExporterInFlight, metrics.ExporterMetricsInFlight, metrics.ExporterTracesInFlight:
				if p := series.Latest; p != nil {
					s.Instant = &overviewInstant{At: p.At, Value: p.Value}
				}
				if group.Kind == metrics.ProcessRSS {
					s.RSSGrowth = projectOverviewWindow(series.RSSGrowth())
					if peak, at := series.RSSPeak(); peak != nil {
						s.RSSPeak = &overviewRSSPeak{overviewInterval: *projectOverviewWindow(peak), At: at.At}
					}
				}
			case metrics.ProcessCPU:
				s.Rate = interval
				average, peak := series.CPUConsumption()
				s.CPUAverage, s.CPUPeak = projectOverviewWindow(average), projectOverviewWindow(peak)
			default:
				s.Rate = interval
			}
			s.State = "unknown"
			if s.Rate != nil || s.Instant != nil || s.Queue != nil {
				s.State = "observed"
			}
			s.addComponentName(series, r.componentNames)
			if group.Kind.IsQueue() {
				for _, target := range pressure[group.Signal].Targets {
					if target.MatchesFindingSeries(series) {
						finding := s
						finding.componentName = validComponentName(series.ComponentID(r.componentNames, target.Window.From, target.Window.Through))
						r.queueFindingSeries[target.Window] = finding
					}
				}
				if s.Queue != nil {
					r.ExporterInvestigations = append(r.ExporterInvestigations, projectExporterInvestigations(
						group.Signal, series, s, pressure[group.Signal].Targets, failures[group.Signal], r.componentNames)...)
				}
			}
			g.Series = append(g.Series, s)
		}
		if o.ProcessBudgets != nil {
			o.ProcessBudgets.compare(g, group.ProcessSourceAmbiguous)
		}
		o.Groups = append(o.Groups, g)
	}
	o.ProcessorItemRates = projectProcessorRates(metrics.ObserveProcessorRates(result, cadence, runtime.queues), r.componentNames)
	o.ProcessorDuration = projectProcessorDuration(metrics.ObserveProcessorDuration(result, cadence, runtime.queues), r.componentNames)
	r.OperationalOverview = o
	r.QueueContext = projectQueueContext(runtime.queues.CollectorWindows(cadence), groups, labels, pressure,
		slices.Concat(r.CounterRules, r.ReceiverRefusalRules), r.componentNames)
	return r
}

func overviewSeriesLabel(index int) string { return fmt.Sprintf("series#%d", index+1) }

func projectOverviewWindow(w *metrics.OverviewWindow) *overviewInterval {
	if w == nil {
		return nil
	}
	return &overviewInterval{inspectWindow: inspectWindow{w.From.At, w.Through.At}, Value: w.Value}
}

func overviewComponentLabels(groups []metrics.OverviewGroup) map[metrics.OverviewComponent]string {
	byRole := make(map[string][]metrics.OverviewComponent)
	additional := make(map[metrics.OverviewComponent]bool)
	for _, group := range groups {
		if group.Signal == "" && group.Role != "processor" {
			continue
		}
		newGroup := group.Kind == metrics.ExporterMetricsInFlight || group.Kind == metrics.ExporterTracesInFlight
		for _, s := range group.Series {
			id := s.Identity.Component()
			if onlyInNewGroups, seen := additional[id]; seen {
				additional[id] = onlyInNewGroups && newGroup
				continue
			}
			additional[id] = newGroup
			byRole[group.Role] = append(byRole[group.Role], id)
		}
	}
	labels := make(map[metrics.OverviewComponent]string)
	for role, ids := range byRole {
		// New in-flight-only exporters must not renumber existing evidence.
		slices.SortFunc(ids, func(a, b metrics.OverviewComponent) int {
			if additional[a] != additional[b] {
				if additional[a] {
					return 1
				}
				return -1
			}
			return a.Compare(b)
		})
		for i, id := range ids {
			labels[id] = fmt.Sprintf("%s#%d", role, i+1)
		}
	}
	return labels
}

func overviewDescription(kind metrics.OverviewKind) (title, unit string) {
	switch kind {
	case metrics.ReceiverAccepted:
		return "Receiver accepted logs", "log_records/s"
	case metrics.ExporterSent:
		return "Exporter sent logs", "log_records/s"
	case metrics.ExporterQueue, metrics.ExporterMetricsQueue, metrics.ExporterTracesQueue:
		return "Exporter queue", "queue_units"
	case metrics.ExporterInFlight, metrics.ExporterMetricsInFlight, metrics.ExporterTracesInFlight:
		return "Exporter in-flight requests", "requests"
	case metrics.ReceiverAcceptedPoints:
		return "Receiver accepted metric points", "metric_points/s"
	case metrics.ExporterSentPoints:
		return "Exporter sent metric points", "metric_points/s"
	case metrics.ReceiverAcceptedSpans:
		return "Receiver accepted spans", "spans/s"
	case metrics.ExporterSentSpans:
		return "Exporter sent spans", "spans/s"
	case metrics.ProcessCPU:
		return "Process CPU", "cores"
	case metrics.ProcessRSS:
		return "Process RSS", "bytes"
	case metrics.ProcessHeap:
		return "Go heap allocated", "bytes"
	case metrics.ProcessAllocRate:
		return "Go heap allocation rate", "bytes/s"
	case metrics.ProcessUptime:
		return "Process uptime", "seconds"
	default:
		return "Unknown observation", "unknown"
	}
}

func (r InspectOverview) MeetsThreshold(threshold string) bool {
	if r.Inspect.MeetsThreshold(threshold) {
		return true
	}
	if !matchesWarningThreshold(threshold) {
		return false
	}
	return slices.ContainsFunc(r.QueuePressureBySignal, func(check inspectSignalQueuePressure) bool {
		return check.Rule.Outcome == rules.Finding
	}) || slices.ContainsFunc(r.ExporterFailureRules, counterFinding) || slices.ContainsFunc(r.ReceiverRefusalRules, counterFinding)
}

func counterFinding(rule inspectCounterRule) bool {
	return rule.Outcome == rules.Finding
}

func (r InspectOverview) JSON() ([]byte, error) {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

func formatOverviewValue(value float64, unit string) string {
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
		return fmt.Sprintf("%.4g %s", value, suffix)
	case "seconds":
		if value >= 60 && value < float64(math.MaxInt64)/float64(time.Second) {
			uptime := time.Duration(value) * time.Second
			const day = 24 * time.Hour
			if uptime >= day {
				return fmt.Sprintf("%dd %s", uptime/day, uptime%day)
			}
			return uptime.String()
		}
		return fmt.Sprintf("%.4g s", value)
	case "cores":
		if value > 0 && value < 1 {
			return fmt.Sprintf("%.4g mCPU", 1000*value)
		}
		if value == 1 {
			unit = "core"
		}
	case "requests":
		if value == 1 {
			unit = "request"
		}
	case "log_records/s":
		unit = "log records/s"
	case "metric_points/s":
		unit = "metric points/s"
	}
	return fmt.Sprintf("%.6g %s", value, unit)
}

func overviewTime(t time.Time) string { return t.Format(time.RFC3339Nano) }

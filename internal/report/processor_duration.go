package report

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/mvaldes14/otel-lens/internal/metrics"
)

const (
	processorDurationScope = "Processor helper duration"
	processorDurationNext  = "For processor helper duration, expose otelcol_processor_internal_duration (or _seconds) at detailed telemetry with processor and otel_signal labels."
)

type processorDurationGroup struct {
	Scope  string                    `json:"scope"`
	Role   string                    `json:"role"`
	Signal string                    `json:"signal"`
	Unit   string                    `json:"unit"`
	Series []processorDurationSeries `json:"series"`
	Gaps   []string                  `json:"gaps"`
	Next   string                    `json:"next,omitempty"`
}

type processorDurationSeries struct {
	Label     string                     `json:"series"`
	Component string                     `json:"component"`
	Metric    string                     `json:"metric"`
	Interval  *processorDurationInterval `json:"interval,omitempty"`
	Gaps      []string                   `json:"gaps"`

	componentName string // text opt-in only
}

type processorDurationInterval struct {
	inspectWindow
	Operations   uint64   `json:"operations"`
	EstimatedP50 *float64 `json:"estimated_p50,omitempty"`
	EstimatedP95 *float64 `json:"estimated_p95,omitempty"`
}

func projectProcessorDuration(groups []metrics.ProcessorDurationGroup, names *metrics.ComponentNameEvidence) []processorDurationGroup {
	ids := make(map[metrics.OverviewComponent]string)
	for _, group := range groups {
		for _, series := range group.Series {
			ids[series.Identity.Component()] = ""
		}
	}
	for i, id := range slices.SortedFunc(maps.Keys(ids), metrics.OverviewComponent.Compare) {
		ids[id] = fmt.Sprintf("processor#%d", i+1)
	}
	out := make([]processorDurationGroup, 0, len(groups))
	for _, group := range groups {
		g := processorDurationGroup{Scope: "component", Role: "processor", Signal: group.Signal, Unit: "seconds",
			Series: make([]processorDurationSeries, 0, len(group.Series)), Gaps: group.Gaps}
		for i, series := range group.Series {
			s := processorDurationSeries{Label: overviewSeriesLabel(i), Component: ids[series.Identity.Component()], Metric: series.Metric, Gaps: series.Gaps}
			if w := series.Interval; w != nil {
				s.Interval = &processorDurationInterval{inspectWindow{w.From, w.Through}, w.Operations, w.P50, w.P95}
				s.componentName = validComponentName(series.ComponentID(names))
			}
			g.Series = append(g.Series, s)
		}
		if slices.Contains(g.Gaps, "missing_metric_family") || slices.Contains(g.Gaps, "missing_signal_series") ||
			slices.Contains(g.Gaps, "incompatible_metric_type_or_semantics") || slices.Contains(g.Gaps, "unsupported_or_unattributed_series") {
			g.Next = processorDurationNext
		}
		out = append(out, g)
	}
	return out
}

func (s processorDurationSeries) terminalLabel() string {
	if s.componentName != "" {
		return fmt.Sprintf("%q", s.componentName)
	}
	return s.Component + " " + s.Label
}

func writeTerminalProcessorDuration(out io.Writer, groups []processorDurationGroup, verbose bool) bool {
	wrote := false
	for _, g := range groups {
		for _, s := range g.Series {
			w := s.Interval
			if w == nil {
				continue
			}
			if !wrote {
				fmt.Fprintf(out, "\n%s (bucket estimates, seconds)\n", processorDurationScope)
				wrote = true
			}
			noun := "operations"
			if w.Operations == 1 {
				noun = "operation"
			}
			fmt.Fprintf(out, "  %s [%s]: P50 %s; P95 %s; %d %s%s · %s\n", s.terminalLabel(), g.Signal,
				terminalDurationEstimate(w.EstimatedP50), terminalDurationEstimate(w.EstimatedP95), w.Operations,
				noun, durationStaleMark(s), terminalWindow(w.inspectWindow))
			if verbose {
				fmt.Fprintf(out, "    Source: %s (classic histogram)\n", s.Metric)
			}
		}
	}
	return wrote
}

func terminalDurationEstimate(v *float64) string {
	if v == nil {
		return unavailable
	}
	return terminalNumber(*v) + "s"
}

func durationStaleMark(s processorDurationSeries) string {
	if slices.Contains(s.Gaps, "newer_evidence_unavailable") {
		return "*"
	}
	return ""
}

func processorDurationLimits(groups []processorDurationGroup, add func(scope string, target coverageTarget, state string, gaps []string)) (next, stale, unverified bool) {
	for _, g := range groups {
		next = next || g.Next != ""
		target := coverageTarget{signal: g.Signal}
		state := "unknown"
		if slices.ContainsFunc(g.Series, func(s processorDurationSeries) bool { return s.Interval != nil }) {
			state = "partial"
		}
		for _, gap := range g.Gaps {
			switch gap {
			case "source_continuity_unverified":
				unverified = true
			case "incomplete_collection":
				// Already shown globally.
			default:
				add(processorDurationScope, target, state, []string{gap})
			}
		}
		for _, s := range g.Series {
			for _, gap := range s.Gaps {
				if gap == "newer_evidence_unavailable" {
					stale = true
					continue
				}
				add(processorDurationScope, target, state, []string{gap})
			}
		}
	}
	return next, stale, unverified
}

func writeTerminalProcessorDurationCoverageDetail(out io.Writer, groups []processorDurationGroup) {
	for _, g := range groups {
		if len(g.Gaps) != 0 {
			writeTerminalCheck(out, "  ", processorDurationScope+" / "+g.Signal, "", g.Gaps)
		}
		for _, s := range g.Series {
			if len(s.Gaps) != 0 {
				state := "partial"
				if s.Interval == nil {
					state = "unknown"
				}
				writeTerminalCheck(out, "    ", strings.Join([]string{processorDurationScope, g.Signal, s.terminalLabel()}, " / "), state, s.Gaps)
			}
		}
	}
}

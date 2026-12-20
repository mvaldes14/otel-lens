package report

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/mvaldes14/otel-lens/internal/metrics"
)

func projectProcessorRates(groups []metrics.OverviewGroup, showComponentNames bool) []overviewGroup {
	labels := overviewComponentLabels(groups)
	out := make([]overviewGroup, 0, len(groups))
	for _, group := range groups {
		g := overviewGroup{Kind: group.Kind, Scope: "component", Role: "processor", Signal: group.Signal,
			Unit: processorRateUnit(group.Signal), Series: make([]overviewSeries, 0, len(group.Series)), Gaps: group.Gaps}
		for i, series := range group.Series {
			component := series.Identity.Component()
			s := overviewSeries{Label: fmt.Sprintf("series#%d", i+1), Component: labels[component],
				Metrics: []string{series.Metric}, Gaps: series.Gaps, State: "unknown"}
			if n := len(series.Windows); n > 0 {
				s.Rate = projectOverviewWindow(&series.Windows[n-1])
				s.State = "observed"
			}
			if showComponentNames && validOverviewName(component.ID()) {
				s.componentName = component.ID()
			}
			g.Series = append(g.Series, s)
		}
		out = append(out, g)
	}
	return out
}

func processorRateUnit(signal string) string {
	switch signal {
	case "logs":
		return "log_records/s"
	case "metrics":
		return "metric_points/s"
	case "traces":
		return "spans/s"
	default:
		return ""
	}
}

func writeTerminalProcessors(out io.Writer, groups []overviewGroup) {
	fmt.Fprintln(out, "\nPROCESSORS (helper item rates)")
	var missing []string
	var stale, unverified bool
	for _, g := range groups {
		direction := "incoming"
		if g.Kind == metrics.ProcessorOutgoing {
			direction = "outgoing"
		}
		name := g.Signal + " " + direction
		if len(g.Series) == 0 {
			missing = append(missing, name)
		}
		for _, s := range g.Series {
			value := unavailable
			if s.Rate != nil {
				value = terminalNumber(s.Rate.Value) + " " + strings.ReplaceAll(g.Unit, "_", " ") + staleMark(s) + " · " + terminalWindow(s.Rate.inspectWindow)
			}
			label := fmt.Sprintf("%s %s %s", s.Component, name, s.Label)
			fmt.Fprintf(out, "  %s: %s\n", label, value)
			stale = stale || s.stale()
			writeRuleGaps(out, label, slices.DeleteFunc(slices.Clone(s.Gaps), func(gap string) bool {
				return gap == "newer_evidence_unavailable"
			}))
		}
		var details []string
		for _, gap := range g.Gaps {
			switch gap {
			case "source_continuity_unverified":
				unverified = true
			case "no_compatible_series", "incomplete_collection":
			case "missing_metric_family", "missing_signal_series":
				if len(g.Series) != 0 {
					details = append(details, gap)
				}
			default:
				details = append(details, gap)
			}
		}
		writeRuleGaps(out, name, details)
	}
	switch {
	case len(missing) == len(groups):
		fmt.Fprintln(out, "  Incoming and outgoing: — (no compatible helper series).")
	case len(missing) > 0:
		fmt.Fprintf(out, "  No compatible helper series: %s.\n", strings.Join(missing, "; "))
	}
	if stale {
		fmt.Fprintln(out, "  * Older processor evidence; newer compatible intervals were unavailable.")
	}
	if unverified && len(missing) < len(groups) {
		fmt.Fprintln(out, "  Processor source continuity unverified; sample one Collector directly.")
	}
	fmt.Fprintln(out, "  Incoming and outgoing intervals are independent. Unlisted processors are unmeasured.")
}

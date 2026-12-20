package report

import (
	"fmt"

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

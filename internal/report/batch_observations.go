package report

import (
	"fmt"
	"io"

	"github.com/mvaldes14/otel-lens/internal/metrics"
)

const batchScope = "Batch processors"

func projectBatchObservations(groups []metrics.OverviewGroup, names *metrics.ComponentNameEvidence) []overviewGroup {
	if len(groups) == 0 {
		return nil
	}
	labels := overviewComponentLabels(groups)
	out := make([]overviewGroup, 0, len(groups))
	for _, group := range groups {
		unit := "recorded_sends"
		if group.Kind == metrics.BatchMetadataCardinality {
			unit = "metadata_combinations"
		}
		g := overviewGroup{Kind: group.Kind, Scope: "component", Role: "processor", Unit: unit,
			Series: make([]overviewSeries, 0, len(group.Series)), Gaps: group.Gaps}
		for i, series := range group.Series {
			s := overviewSeries{Label: overviewSeriesLabel(i), Component: labels[series.Identity.Component()],
				Metrics: []string{series.Metric}, Gaps: series.Gaps, State: "unknown", stats: summarizeOverviewSeries(series, group.Kind)}
			if group.Kind == metrics.BatchMetadataCardinality {
				if p := series.Latest; p != nil {
					s.Instant = &overviewInstant{At: p.At, Value: p.Value}
				}
			} else if n := len(series.Windows); n > 0 {
				s.Delta = projectOverviewWindow(&series.Windows[n-1])
			}
			if s.Delta != nil || s.Instant != nil {
				s.State = "observed"
			}
			s.addComponentName(series, names)
			g.Series = append(g.Series, s)
		}
		out = append(out, g)
	}
	return out
}

func writeTerminalBatch(out io.Writer, label string, s overviewSeries, verbose bool) {
	if p := s.Instant; p != nil {
		fmt.Fprintf(out, "  %s (%s): %.0f metadata combinations%s%s\n", label, terminalSeriesLabel(s),
			p.Value, staleMark(s), terminalAt(p.At, true))
	} else if d := s.Delta; d != nil {
		fmt.Fprintf(out, "  %s (%s): %.0f recorded sends%s%s\n", label, terminalSeriesLabel(s),
			d.Value, staleMark(s), terminalIntervalSpan(d.inspectWindow, verbose))
	}
}

func writeTerminalBatchGuide(out io.Writer) {
	fmt.Fprintln(out, "  Timeout path includes shutdown; size path includes immediate sends.")
	fmt.Fprintln(out, "  Counts are independent; flush share is unverified. Signal and pipeline are unknown.")
	fmt.Fprintln(out, "  Next check: Review batch timeout, size, and metadata partitioning settings. Cardinality is not a memory measurement.")
}

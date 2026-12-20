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
	batchSizeScope = "Batch size distributions"
	batchSizeNext  = "Expose otelcol_processor_batch_batch_send_size and, at detailed telemetry, otelcol_processor_batch_batch_send_size_bytes with a processor label; retain classic buckets."
)

type batchSizeGroup struct {
	Scope    string            `json:"scope"`
	Boundary string            `json:"boundary"`
	Unit     string            `json:"unit"`
	Series   []batchSizeSeries `json:"series"`
	Gaps     []string          `json:"gaps"`
	Next     string            `json:"next,omitempty"`
}

type batchSizeSeries struct {
	Label     string             `json:"series"`
	Component string             `json:"component"`
	Metric    string             `json:"metric"`
	Interval  *batchSizeInterval `json:"interval,omitempty"`
	Gaps      []string           `json:"gaps"`

	componentName string // text opt-in only
}

type batchSizeInterval struct {
	inspectWindow
	Batches      uint64   `json:"batches"`
	EstimatedP50 *float64 `json:"estimated_p50,omitempty"`
	EstimatedP95 *float64 `json:"estimated_p95,omitempty"`
}

func projectBatchSizes(groups []metrics.BatchSizeGroup, names *metrics.ComponentNameEvidence) []batchSizeGroup {
	if len(groups) == 0 {
		return nil
	}
	ids := make(map[metrics.OverviewComponent]string)
	for _, group := range groups {
		for _, series := range group.Series {
			ids[series.Identity.Component()] = ""
		}
	}
	for i, id := range slices.SortedFunc(maps.Keys(ids), metrics.OverviewComponent.Compare) {
		ids[id] = fmt.Sprintf("processor#%d", i+1)
	}
	out := make([]batchSizeGroup, 0, len(groups))
	for _, group := range groups {
		g := batchSizeGroup{Scope: "component", Boundary: group.Boundary, Unit: group.Unit,
			Series: make([]batchSizeSeries, 0, len(group.Series)), Gaps: group.Gaps}
		for i, series := range group.Series {
			s := batchSizeSeries{Label: overviewSeriesLabel(i), Component: ids[series.Identity.Component()],
				Metric: series.Metric, Gaps: series.Gaps}
			if w := series.Interval; w != nil {
				s.Interval = &batchSizeInterval{inspectWindow{w.From, w.Through}, w.Batches, w.P50, w.P95}
				s.componentName = validComponentName(series.ComponentID(names))
			}
			g.Series = append(g.Series, s)
		}
		if !slices.ContainsFunc(g.Series, func(s batchSizeSeries) bool { return s.Interval != nil }) {
			for _, gap := range group.Gaps {
				switch gap {
				case "missing_metric_family", "incompatible_metric_type_or_semantics", "unsupported_or_unattributed_series", "no_compatible_series":
					g.Next = batchSizeNext
				}
			}
		}
		out = append(out, g)
	}
	return out
}

func (s batchSizeSeries) terminalLabel() string {
	if s.componentName != "" {
		return fmt.Sprintf("%q", s.componentName)
	}
	return s.Component + " " + s.Label
}

func writeTerminalBatchSizes(out io.Writer, groups []batchSizeGroup, verbose bool) bool {
	wrote := false
	for _, group := range groups {
		for _, s := range group.Series {
			w := s.Interval
			if w == nil {
				continue
			}
			if !wrote {
				fmt.Fprintln(out, "\n"+batchSizeScope)
				wrote = true
			}
			unit := "items"
			if group.Unit == "bytes" {
				unit = "bytes"
			}
			fmt.Fprintf(out, "  %s [%s]: P50 %s; P95 %s; %s%s · %s\n",
				s.terminalLabel(), group.Unit, terminalBatchEstimate(w.EstimatedP50, unit),
				terminalBatchEstimate(w.EstimatedP95, unit), terminalBatchCount(w.Batches), batchSizeStaleMark(s),
				terminalWindow(w.inspectWindow))
			if verbose {
				fmt.Fprintf(out, "    Source: %s (classic histogram, batch boundary)\n", s.Metric)
			}
		}
	}
	if wrote {
		fmt.Fprintln(out, "  Counts are batches; values are bucket estimates, not exact maxima or wire sizes.")
	}
	return wrote
}

func terminalBatchEstimate(v *float64, unit string) string {
	if v == nil {
		return unavailable
	}
	return fmt.Sprintf("%s %s", terminalNumber(*v), unit)
}

func terminalBatchCount(n uint64) string {
	if n == 1 {
		return "1 batch"
	}
	return fmt.Sprintf("%d batches", n)
}

func batchSizeStaleMark(s batchSizeSeries) string {
	if slices.Contains(s.Gaps, "newer_evidence_unavailable") {
		return "*"
	}
	return ""
}

func batchSizeLimits(groups []batchSizeGroup, add func(scope string, target coverageTarget, state string, gaps []string)) (next, stale, unverified bool) {
	for _, group := range groups {
		next = next || group.Next != ""
		target := coverageTarget{label: "batch " + group.Unit}
		state := "unknown"
		if slices.ContainsFunc(group.Series, func(s batchSizeSeries) bool { return s.Interval != nil }) {
			state = "partial"
		}
		for _, gap := range group.Gaps {
			switch gap {
			case "source_continuity_unverified":
				unverified = true
			case "incomplete_collection":
			default:
				add(batchSizeScope, target, state, []string{gap})
			}
		}
		for _, s := range group.Series {
			for _, gap := range s.Gaps {
				if gap == "newer_evidence_unavailable" {
					stale = true
					continue
				}
				add(batchSizeScope, target, state, []string{gap})
			}
		}
	}
	return next, stale, unverified
}

func writeTerminalBatchSizeCoverageDetail(out io.Writer, groups []batchSizeGroup) {
	for _, group := range groups {
		if len(group.Gaps) != 0 {
			writeTerminalCheck(out, "  ", batchSizeScope+" / "+group.Unit, "", group.Gaps)
		}
		for _, s := range group.Series {
			if len(s.Gaps) != 0 {
				state := "partial"
				if s.Interval == nil {
					state = "unknown"
				}
				writeTerminalCheck(out, "    ", strings.Join([]string{batchSizeScope, group.Unit, s.terminalLabel()}, " / "), state, s.Gaps)
			}
		}
	}
}

package report

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mvaldes14/otel-lens/internal/metrics"
	"github.com/mvaldes14/otel-lens/internal/rules"
)

type operationalFinding struct {
	ID            rules.ID             `json:"id"`
	Severity      string               `json:"severity"`
	Title         string               `json:"title"`
	Role          string               `json:"role"`
	Component     string               `json:"component"`
	Signal        string               `json:"signal"`
	Transport     string               `json:"transport,omitempty"`
	Series        string               `json:"series"`
	Evidence      operationalEvidence  `json:"evidence"`
	Context       []operationalContext `json:"independent_context"`
	Gaps          []string             `json:"gaps"`
	Limit         string               `json:"interpretation_limit"`
	Next          string               `json:"next_investigation"`
	componentName string
}

type operationalEvidence struct {
	Metrics []string          `json:"metrics"`
	Window  inspectWindow     `json:"window"`
	Value   float64           `json:"value"`
	Unit    string            `json:"unit"`
	Queue   *pressureEvidence `json:"queue,omitempty"`
}

type pressureEvidence struct {
	MinSize          float64 `json:"min_size"`
	MaxSize          float64 `json:"max_size"`
	Capacity         float64 `json:"capacity"`
	Unit             string  `json:"unit"`
	Samples          int     `json:"observations"`
	ThresholdPercent int     `json:"threshold_percent"`
	MinimumSeconds   int     `json:"minimum_window_seconds"`
}

type operationalContext struct {
	Kind     metrics.OverviewKind `json:"kind"`
	Evidence operationalEvidence  `json:"evidence"`
	Queue    *queueContextPoint   `json:"queue_at_window_end,omitempty"`
}

type queueContextPoint struct {
	Size             float64 `json:"size"`
	Capacity         float64 `json:"capacity"`
	OccupancyPercent float64 `json:"occupancy_percent"`
	Unit             string  `json:"unit"`
}

type operationalCoverage struct {
	ID        rules.ID                    `json:"id"`
	Role      string                      `json:"role"`
	Signal    string                      `json:"signal"`
	Transport string                      `json:"transport,omitempty"`
	Outcome   rules.Outcome               `json:"outcome"`
	Gaps      []string                    `json:"gaps"`
	Targets   []operationalTargetCoverage `json:"targets"`
}

type operationalTargetCoverage struct {
	Component string         `json:"component"`
	Series    string         `json:"series,omitempty"`
	Outcome   rules.Outcome  `json:"outcome"`
	ZeroDelta *inspectWindow `json:"zero_delta_window,omitempty"`
	Gaps      []string       `json:"gaps"`
}

func projectOperationalChecks(checks []rules.OperationalCheck, labels map[metrics.OverviewComponent]string, showNames bool) ([]operationalFinding, []operationalCoverage) {
	type scopedFinding struct {
		operationalFinding
		component metrics.OverviewComponent
	}
	findings := []scopedFinding{}
	coverage := make([]operationalCoverage, 0, len(checks))
	for _, check := range checks {
		c := operationalCoverage{ID: check.ID, Role: check.Role, Signal: "logs", Transport: check.Transport, Outcome: check.Outcome,
			Gaps: check.Gaps, Targets: make([]operationalTargetCoverage, 0, len(check.Targets))}
		slices.SortStableFunc(check.Targets, func(a, b rules.OperationalTarget) int { return a.Component.Compare(b.Component) })
		for _, t := range check.Targets {
			row := operationalTargetCoverage{Component: labels[t.Component], Outcome: t.Outcome, Gaps: t.Gaps}
			if t.Series > 0 {
				row.Series = fmt.Sprintf("series#%d", t.Series)
			}
			if t.Delta != nil && t.Delta.Delta == 0 {
				row.ZeroDelta = &inspectWindow{t.Delta.From, t.Delta.Through}
			}
			c.Targets = append(c.Targets, row)
			if t.Outcome != rules.Finding {
				continue
			}
			f := operationalFinding{ID: check.ID, Title: check.Title, Severity: "warning", Role: check.Role,
				Component: row.Component, Series: row.Series, Signal: c.Signal, Transport: c.Transport,
				Limit: check.Limit, Next: check.Next, Context: []operationalContext{},
				Gaps: slices.Concat([]string{"pipeline_identity_unverified"}, check.Gaps, t.Gaps)}
			slices.Sort(f.Gaps)
			f.Gaps = slices.Compact(f.Gaps)
			if showNames && validOverviewName(t.Component.ID()) {
				f.componentName = t.Component.ID()
			}
			if w := t.Pressure; w != nil {
				f.Evidence = operationalEvidence{Metrics: []string{t.Metric, metrics.QueueCapacityFamily},
					Window: inspectWindow{w.From, w.Through}, Value: 100 * (w.MinSize / w.Capacity), Unit: "percent",
					Queue: &pressureEvidence{w.MinSize, w.MaxSize, w.Capacity, "queue_units", w.Observations,
						rules.QueuePressurePercent, int(rules.QueuePressureWindow / time.Second)}}
			} else if d := t.Delta; d != nil {
				f.Evidence = operationalEvidence{Metrics: []string{t.Metric}, Window: inspectWindow{d.From, d.Through}, Value: d.Delta, Unit: "log_records"}
			}
			for _, related := range t.Context {
				w := related.Window
				cr := operationalContext{Kind: related.Kind, Evidence: operationalEvidence{
					Metrics: []string{related.Metric}, Window: inspectWindow{w.From.At, w.Through.At}, Value: w.Value, Unit: "log_records/s",
				}}
				if related.Kind == metrics.ExporterQueue {
					cr.Evidence.Metrics = append(cr.Evidence.Metrics, metrics.QueueCapacityFamily)
					cr.Evidence.Unit = "percentage_points"
					p := w.Through
					cr.Queue = &queueContextPoint{Size: p.Value, Capacity: p.Capacity, OccupancyPercent: 100 * (p.Value / p.Capacity), Unit: "queue_units"}
				}
				f.Context = append(f.Context, cr)
			}
			findings = append(findings, scopedFinding{f, t.Component})
		}
		coverage = append(coverage, c)
	}
	slices.SortStableFunc(findings, func(a, b scopedFinding) int {
		if a.Role != b.Role { // receiver before exporter; no implied topology
			return strings.Compare(b.Role, a.Role)
		}
		return a.component.Compare(b.component)
	})
	out := make([]operationalFinding, 0, len(findings))
	for _, f := range findings {
		out = append(out, f.operationalFinding)
	}
	return out, coverage
}

func (o operationalOverview) writeFindings(out *bytes.Buffer) {
	fmt.Fprintf(out, "\nOperational findings — %s\n", strings.ReplaceAll(o.FindingState, "_", " "))
	for _, f := range o.Findings {
		fmt.Fprintf(out, "%s %s: %s [%s", f.ID, f.Severity, f.Title, f.Component)
		if f.componentName != "" {
			fmt.Fprintf(out, " (%q)", f.componentName)
		}
		fmt.Fprintf(out, "; %s", f.Signal)
		if f.Transport != "" {
			fmt.Fprintf(out, "/%s", f.Transport)
		}
		fmt.Fprintf(out, "; %s]\n", f.Series)
		e := f.Evidence
		fmt.Fprintf(out, "  Evidence: %s to %s; ", overviewTime(e.Window.From), overviewTime(e.Window.Through))
		if q := e.Queue; q != nil {
			fmt.Fprintf(out, "%g", q.MinSize)
			if q.MinSize != q.MaxSize {
				fmt.Fprintf(out, "–%g", q.MaxSize)
			}
			fmt.Fprintf(out, "/%g %s (minimum %.6g%% occupied; %d observations; threshold ≥%d%% across ≥%ds)",
				q.Capacity, q.Unit, e.Value, q.Samples, q.ThresholdPercent, q.MinimumSeconds)
		} else {
			fmt.Fprintf(out, "+%g %s", e.Value, e.Unit)
		}
		fmt.Fprintf(out, " [%s]\n", strings.Join(e.Metrics, ", "))
		for _, c := range f.Context {
			e := c.Evidence
			title, unit := overviewDescription(c.Kind)
			if q := c.Queue; q != nil {
				fmt.Fprintf(out, "  Independent context, same interval: %s %g/%g %s (%.6g%% occupied) at end, %+.6g percentage points change [%s]\n",
					title, q.Size, q.Capacity, q.Unit, q.OccupancyPercent, e.Value, strings.Join(e.Metrics, ", "))
			} else {
				fmt.Fprintf(out, "  Independent context, same interval: %s %.6g %s [%s]\n", title, e.Value, unit, strings.Join(e.Metrics, ", "))
			}
		}
		fmt.Fprintf(out, "  Gaps: %s\n  Limit: %s\n  Next: %s\n", strings.Join(f.Gaps, ", "), f.Limit, f.Next)
	}
	fmt.Fprintln(out, "Finding coverage (verified profiles only):")
	for _, c := range o.FindingCoverage {
		fmt.Fprintf(out, "  %s %s", c.ID, c.Outcome)
		if len(c.Gaps) > 0 {
			fmt.Fprintf(out, " — %s", strings.Join(c.Gaps, ", "))
		}
		fmt.Fprintln(out)
		for _, t := range c.Targets {
			if t.Outcome == rules.Finding { // already shown with gaps above
				continue
			}
			fmt.Fprintf(out, "    %s", t.Component)
			if t.Series != "" {
				fmt.Fprintf(out, " %s", t.Series)
			}
			fmt.Fprintf(out, ": %s", t.Outcome)
			if w := t.ZeroDelta; w != nil {
				fmt.Fprintf(out, "; +0 log_records, %s to %s", overviewTime(w.From), overviewTime(w.Through))
			}
			if len(t.Gaps) > 0 {
				fmt.Fprintf(out, " — %s", strings.Join(t.Gaps, ", "))
			}
			fmt.Fprintln(out)
		}
	}
	fmt.Fprintln(out, "Unknown: processor-stage bottlenecks and memory pressure. RSS measures instance consumption, not a limit or budget.")
}

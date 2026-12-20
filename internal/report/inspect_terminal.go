package report

import (
	"bytes"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mvaldes14/otel-lens/internal/rules"
)

const unavailable = "—"

// Text is the default, fixed-width standalone inspect projection. The legacy
// Inspect projection remains the runtime section of diagnose.
func (r InspectOverview) Text() []byte { return r.TerminalText(0, false) }

// TerminalText renders standalone inspect at the requested column width. A
// nonpositive width uses the same 80-column layout as redirected output.
func (r InspectOverview) TerminalText(width int, verbose bool) []byte {
	var out bytes.Buffer
	fmt.Fprintf(&out, "OTEL LENS / INSPECT    %s observed · %d usable %s\n", terminalSpan(r.Window), r.Coverage.UsableSamples,
		plural(r.Coverage.UsableSamples, "sample"))
	findings := r.terminalFindings()
	if len(findings) == 0 {
		fmt.Fprintln(&out, "No findings in sampled evidence; this is not a health assessment.")
	} else {
		if len(findings) == 1 {
			fmt.Fprintln(&out, "1 finding requires attention")
		} else {
			fmt.Fprintf(&out, "%d findings require attention\n", len(findings))
		}
		fmt.Fprintln(&out, "\nFINDINGS")
		for _, f := range findings {
			fmt.Fprintf(&out, "  %s (%s)\n    %s\n", f.title, f.rule, f.evidence)
			if f.investigation != 0 {
				fmt.Fprintf(&out, "    Next check: See exporter investigation %d below.\n", f.investigation)
			} else if f.next != "" {
				fmt.Fprintf(&out, "    Next: %s\n", f.next)
			}
		}
	}

	fmt.Fprintln(&out, "\nMEASURED OBSERVATIONS")
	writeTerminalInvestigations(&out, r.ExporterInvestigations)
	writeTerminalQueueContext(&out, r.QueueContext)
	hasObservations := r.writeTerminalMeasurements(&out, verbose)
	if verbose {
		hasObservations = r.writeTerminalCheckEvidence(&out) || hasObservations
	}
	if !hasObservations {
		fmt.Fprintln(&out, "  No separate runtime observations available; see coverage below.")
	}
	r.writeTerminalCoverage(&out, verbose)
	r.writeTerminalNames(&out)
	return wrapInspectText(out.String(), width)
}

type terminalFinding struct {
	rule, title, evidence, next string
	investigation               int // 1-based display index; zero means independent
}

func (r InspectOverview) terminalFindings() []terminalFinding {
	findings := r.appendQueueFindings(nil, r.Rule, r.Exporters)
	for _, check := range r.QueuePressureBySignal {
		findings = r.appendQueueFindings(findings, check.Rule, check.Exporters)
	}
	for _, rule := range slices.Concat(r.CounterRules, r.ExporterFailureRules, r.ReceiverRefusalRules) {
		for i := range rule.Series {
			s := &rule.Series[i]
			if s.Outcome != rules.Finding || s.Evidence == nil {
				continue
			}
			verb := "refused"
			switch rule.ID {
			case "RUN002":
				verb = "failed to enqueue"
			case "RUN003":
				verb = "in failed send attempts"
			}
			d := s.Evidence
			target := terminalCounterTarget(rule, *s)
			if s.Component == "" {
				target = rule.Scope + " " + target
			}
			findings = append(findings, terminalFinding{
				rule: string(rule.ID), title: fmt.Sprintf("%s [%s]: %s (rule-local)", rule.Title, counterSignal(rule), target),
				evidence: fmt.Sprintf("%s %s %s; %s.", terminalNumber(d.Delta), humanCodes([]string{rule.Units}), verb,
					terminalWindow(inspectWindow{d.From, d.Through})),
				next: rule.Recommendation, investigation: r.failureInvestigation(s),
			})
		}
	}
	return findings
}

func terminalCounterTarget(rule inspectCounterRule, target rules.CounterTarget) string {
	label := target.Label
	if target.Component != "" {
		label = target.Component + " " + label
	}
	if name := rule.receiverNames[target.Label]; name != "" {
		label += fmt.Sprintf(" (%q)", name)
	}
	return label
}

func counterSignal(rule inspectCounterRule) string {
	if rule.Signal == "" {
		return "logs"
	}
	return rule.Signal
}

func (r InspectOverview) appendQueueFindings(findings []terminalFinding, rule inspectRule, exporters []inspectExporter) []terminalFinding {
	for _, e := range exporters {
		if e.Outcome != rules.Finding || e.Window == nil {
			continue
		}
		target := "exporter queue target " + strings.TrimPrefix(e.Label, "exporter#")
		if s, ok := r.queueFindingSeries[queueFindingKey{e.Signal, e.Label}]; ok {
			target = terminalSeriesLabel(s)
		}
		w := e.Window
		occupancy := terminalPercent(100 * (w.MinSize / w.Capacity))
		sizes := terminalNumber(w.MinSize)
		if w.MinSize != w.MaxSize {
			occupancy += "–" + terminalPercent(100*(w.MaxSize/w.Capacity))
			sizes += "–" + terminalNumber(w.MaxSize)
		}
		window := inspectWindow{w.From, w.Through}
		findings = append(findings, terminalFinding{
			rule: string(rule.ID), title: "Sustained queue pressure [" + e.Signal + "]: " + target,
			evidence: fmt.Sprintf("%s occupied (%s/%s queue units) at %d observations over %s (threshold ≥%d%% for ≥%ds); %s.",
				occupancy, sizes, terminalNumber(w.Capacity), w.Observations, terminalSpan(window), rule.ThresholdPct, rule.MinSeconds, terminalWindow(window)),
			next: rule.Recommendation, investigation: r.pressureInvestigation(e),
		})
	}
	return findings
}

func terminalSeriesLabel(s overviewSeries) string {
	return strings.TrimSpace(s.Component + " " + s.Label)
}

func (r InspectOverview) writeTerminalNames(out *bytes.Buffer) {
	names := make(map[string]string)
	for _, g := range slices.Concat(r.OperationalOverview.Groups, r.OperationalOverview.ProcessorItemRates) {
		for _, s := range g.Series {
			if s.componentName != "" {
				names[s.Component] = s.componentName
			}
		}
	}
	if len(names) > 0 {
		fmt.Fprintln(out, "\nCOMPONENT NAMES (opt-in; review before sharing)")
		for _, key := range slices.Sorted(maps.Keys(names)) {
			fmt.Fprintf(out, "  %s: %q\n", key, names[key])
		}
	}
}

// The projection emits only single-column runes (ASCII, plus punctuation such
// as em dash). Keep words whole when possible, including timestamps. Split
// long tokens such as explicitly opted-in IDs rather than truncating them.
func wrapInspectText(text string, width int) []byte {
	if width <= 0 {
		width = 80
	}
	width = max(width, 20)
	var out strings.Builder
	for line := range strings.SplitSeq(strings.TrimSuffix(text, "\n"), "\n") {
		if utf8.RuneCountInString(line) <= width {
			out.WriteString(line)
			out.WriteByte('\n')
			continue
		}
		trimmed := strings.TrimLeft(line, " ")
		indent := len(line) - len(trimmed)
		out.WriteString(line[:indent])
		column := indent
		continuation := indent + 2
		newLine := func() {
			out.WriteByte('\n')
			out.WriteString(strings.Repeat(" ", continuation))
			column = continuation
		}
		for i, word := range strings.Fields(trimmed) {
			size := utf8.RuneCountInString(word)
			if i != 0 {
				if column+1+size > width {
					newLine()
				} else {
					out.WriteByte(' ')
					column++
				}
			}
			for _, ch := range word {
				if column == width {
					newLine()
				}
				out.WriteRune(ch)
				column++
			}
		}
		out.WriteByte('\n')
	}
	return []byte(out.String())
}

func humanCodes(codes []string) string {
	return strings.ReplaceAll(strings.Join(codes, ", "), "_", " ")
}

func staleMark(s overviewSeries) string {
	if s.stale() {
		return "*"
	}
	return ""
}

func terminalSpan(w inspectWindow) string {
	return w.Through.Sub(w.From).Round(time.Millisecond).String()
}

func terminalWindow(w inspectWindow) string {
	return overviewTime(w.From) + " to " + overviewTime(w.Through)
}

func terminalSigned(v float64) string {
	if v > 0 {
		return "+" + terminalNumber(v)
	}
	return terminalNumber(v)
}

func terminalPercent(v float64) string {
	if v < 100 && terminalNumber(v) == "100" {
		return "<100%"
	}
	return terminalNumber(v) + "%"
}

func terminalNumber(v float64) string { return strconv.FormatFloat(v, 'g', 6, 64) }

func plural(n int, noun string) string {
	if n == 1 {
		return noun
	}
	return noun + "s"
}

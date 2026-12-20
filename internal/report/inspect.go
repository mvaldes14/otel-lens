package report

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/mvaldes14/otel-lens/internal/metrics"
	"github.com/mvaldes14/otel-lens/internal/rules"
)

const queueRecommendation = "Check downstream exporter responsiveness and throughput before changing queue settings."

type Inspect struct {
	SchemaVersion int                   `json:"schema_version"`
	Command       string                `json:"command"`
	Window        inspectWindow         `json:"observed_window"`
	Coverage      inspectCoverage       `json:"coverage"`
	Source        metrics.RuntimeSource `json:"version_provenance"`
	Rule          inspectRule           `json:"rule"`
	Exporters     []inspectExporter     `json:"exporters"`
	CounterRules  []inspectCounterRule  `json:"counter_rules"`
}

type inspectWindow struct {
	From    time.Time `json:"from"`
	Through time.Time `json:"through"`
}

type inspectCoverage struct {
	UsableSamples  int                    `json:"usable_samples"`
	CollectionGaps map[metrics.Status]int `json:"collection_gaps"`
	UnknownTargets int                    `json:"unknown_targets"`
	Gaps           []string               `json:"rule_gaps"`
}

type inspectRule struct {
	ID             rules.ID      `json:"id"`
	Outcome        rules.Outcome `json:"outcome"`
	Severity       string        `json:"severity,omitempty"`
	Recommendation string        `json:"recommendation,omitempty"`
	ThresholdPct   int           `json:"threshold_percent"`
	MinSeconds     int           `json:"minimum_window_seconds"`
	SizeFamily     string        `json:"size_metric"`
	CapacityFamily string        `json:"capacity_metric"`
	Units          string        `json:"units"`
}

type inspectExporter struct {
	Label   string                  `json:"label"`
	Signal  string                  `json:"signal"`
	Scope   string                  `json:"scope"`
	Outcome rules.Outcome           `json:"outcome"`
	Valid   int                     `json:"valid_observations"`
	Latest  *rules.QueueObservation `json:"latest,omitempty"`
	Window  *rules.QueueWindow      `json:"evaluated_window,omitempty"`
	Gaps    []string                `json:"gaps"`
}

type inspectCounterRule struct {
	ID             rules.ID              `json:"id"`
	Title          string                `json:"title"`
	Outcome        rules.Outcome         `json:"outcome"`
	Severity       string                `json:"severity,omitempty"`
	Recommendation string                `json:"recommendation,omitempty"`
	Metric         string                `json:"metric,omitempty"`
	Units          string                `json:"units"`
	Scope          string                `json:"scope"`
	Signal         string                `json:"signal,omitempty"`
	Gaps           []string              `json:"gaps"`
	Series         []rules.CounterTarget `json:"series"`

	receiverNames map[string]string // keyed by rule-local series label; text opt-in only
}

type runtimeChecks struct {
	queues   metrics.QueueData
	pressure rules.QueuePressureReport
	counters []rules.CounterReport
}

func evaluateRuntime(result metrics.Result, interval time.Duration, claim string) runtimeChecks {
	return evaluateRuntimeWithCounters(result, interval, claim, metrics.NormalizeCountersWithQueues)
}

func evaluateRuntimeWithCounters(result metrics.Result, interval time.Duration, claim string, normalize func(metrics.QueueData) []metrics.CounterData) runtimeChecks {
	r := runtimeChecks{queues: metrics.NormalizeQueues(result.Samples, claim)}
	r.pressure = rules.EvaluateQueuePressure(r.queues, interval)
	for _, counter := range normalize(r.queues) {
		r.counters = append(r.counters, rules.EvaluateCounterChange(counter, interval))
	}
	return r
}

func NewInspect(result metrics.Result, interval time.Duration, claim string) Inspect {
	return projectInspect(result, evaluateRuntime(result, interval, claim))
}

func projectInspect(result metrics.Result, runtime runtimeChecks) Inspect {
	check := projectQueuePressure("logs", runtime.pressure)
	r := Inspect{
		SchemaVersion: 1, Command: "inspect", Source: runtime.queues.Source,
		Coverage: inspectCoverage{UsableSamples: len(result.Samples), CollectionGaps: map[metrics.Status]int{}, Gaps: check.Gaps},
		Rule:     check.Rule, Exporters: check.Exporters,
	}
	if len(result.Samples) > 0 {
		r.Window = inspectWindow{result.Samples[0].CapturedAt.UTC(), result.Samples[len(result.Samples)-1].CapturedAt.UTC()}
	}
	for _, d := range result.Diagnostics {
		r.Coverage.CollectionGaps[d.Status]++
	}
	for _, e := range r.Exporters {
		if e.Outcome == rules.Unknown {
			r.Coverage.UnknownTargets++
		}
	}
	for _, check := range runtime.counters {
		r.CounterRules = append(r.CounterRules, projectCounterRule(check, "", "log_records"))
	}
	return r
}

// addReceiverNames preserves each rule's JSON labels and allows validated
// receiver IDs only in standalone text when requested.
func (r *inspectCounterRule) addReceiverNames() {
	r.receiverNames = make(map[string]string)
	for _, target := range r.Series {
		if id := target.ReceiverID(); validOverviewName(id) {
			r.receiverNames[target.Label] = id
		}
	}
}

func projectCounterRule(check rules.CounterReport, signal, unit string) inspectCounterRule {
	r := inspectCounterRule{ID: check.ID, Title: check.Title, Outcome: check.Outcome, Metric: check.Family,
		Units: unit, Scope: check.Scope, Signal: signal, Gaps: check.Gaps, Series: check.Targets}
	if check.Outcome == rules.Finding {
		r.Severity = "warning"
		r.Recommendation = check.Recommendation
	}
	return r
}

type inspectSignalQueuePressure struct {
	Signal    string            `json:"signal"`
	Rule      inspectRule       `json:"rule"`
	Gaps      []string          `json:"gaps"`
	Exporters []inspectExporter `json:"exporters"`
}

func projectQueuePressure(signal string, check rules.QueuePressureReport) inspectSignalQueuePressure {
	r := inspectSignalQueuePressure{
		Signal: signal, Gaps: check.Gaps,
		Rule: inspectRule{ID: rules.QueuePressureID, Outcome: check.Outcome, ThresholdPct: rules.QueuePressurePercent,
			MinSeconds: int(rules.QueuePressureWindow / time.Second), SizeFamily: metrics.QueueSizeFamily,
			CapacityFamily: metrics.QueueCapacityFamily, Units: "queue_units"},
		Exporters: make([]inspectExporter, 0, len(check.Targets)),
	}
	if r.Rule.Outcome == rules.Finding {
		r.Rule.Severity = "warning"
		r.Rule.Recommendation = queueRecommendation
	}
	for _, t := range check.Targets {
		r.Exporters = append(r.Exporters, inspectExporter{t.Exporter, signal, "exporter", t.Outcome, t.Valid, t.Latest, t.Window, t.Gaps})
	}
	return r
}

func (r Inspect) MeetsThreshold(threshold string) bool {
	if !matchesWarningThreshold(threshold) {
		return false
	}
	if r.Rule.Outcome == rules.Finding {
		return true
	}
	for _, rule := range r.CounterRules {
		if rule.Outcome == rules.Finding {
			return true
		}
	}
	return false
}

func matchesWarningThreshold(threshold string) bool {
	return threshold == "info" || threshold == "warning"
}

func (r Inspect) JSON() ([]byte, error) {
	var out bytes.Buffer
	e := json.NewEncoder(&out)
	e.SetIndent("", "  ")
	if err := e.Encode(r); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func (r Inspect) Text() []byte {
	timestamp := func(t time.Time) string { return t.Format(time.RFC3339Nano) }
	var out bytes.Buffer
	fmt.Fprintf(&out, "OtelLens inspect — exporter evidence; pipeline identity not established\nObserved: %s to %s (%d usable samples)\n",
		timestamp(r.Window.From), timestamp(r.Window.Through), r.Coverage.UsableSamples)
	fmt.Fprintf(&out, "Version: %s", r.Source.Metadata)
	if r.Source.Release != "" {
		fmt.Fprintf(&out, " (contrib %s)", r.Source.Release)
	}
	fmt.Fprintf(&out, "; claim: %s\n", r.Source.Claim)
	fmt.Fprintf(&out, "%s %s — export queue pressure (≥%d%% across ≥%ds)\n", r.Rule.ID, r.Rule.Outcome, r.Rule.ThresholdPct, r.Rule.MinSeconds)
	if r.Rule.Recommendation != "" {
		fmt.Fprintf(&out, "%s: %s\n", r.Rule.Severity, r.Rule.Recommendation)
	}
	if len(r.Coverage.Gaps) > 0 {
		fmt.Fprintf(&out, "Rule gaps: %s\n", strings.Join(r.Coverage.Gaps, ", "))
	}
	if len(r.Coverage.CollectionGaps) > 0 {
		// fmt sorts map keys (status codes), keeping text deterministic.
		fmt.Fprintf(&out, "Collection gaps: %v\n", r.Coverage.CollectionGaps)
	}
	for _, e := range r.Exporters {
		fmt.Fprintf(&out, "%s [%s] %s (%d valid observations)\n", e.Label, e.Signal, e.Outcome, e.Valid)
		if e.Latest != nil {
			fmt.Fprintf(&out, "  Latest: %g/%g %s at %s\n", e.Latest.Size, e.Latest.Capacity, r.Rule.Units, timestamp(e.Latest.At))
		}
		if w := e.Window; w != nil {
			fmt.Fprintf(&out, "  Evaluated: %s to %s (%d observations; size %g–%g / %g %s)\n",
				timestamp(w.From), timestamp(w.Through), w.Observations, w.MinSize, w.MaxSize, w.Capacity, r.Rule.Units)
		}
		if len(e.Gaps) > 0 {
			fmt.Fprintf(&out, "  Gaps: %s\n", strings.Join(e.Gaps, ", "))
		}
	}
	for _, c := range r.CounterRules {
		fmt.Fprintf(&out, "%s %s — %s (%s scope)\n", c.ID, c.Outcome, c.Title, c.Scope)
		if c.Metric != "" {
			fmt.Fprintf(&out, "  Metric: %s\n", c.Metric)
		}
		if c.Recommendation != "" {
			fmt.Fprintf(&out, "  %s: %s\n", c.Severity, c.Recommendation)
		}
		if len(c.Gaps) > 0 {
			fmt.Fprintf(&out, "  Gaps: %s\n", strings.Join(c.Gaps, ", "))
		}
		for _, s := range c.Series {
			fmt.Fprintf(&out, "  %s %s (%d valid intervals)\n", s.Label, s.Outcome, s.ValidIntervals)
			if e := s.Evidence; e != nil {
				fmt.Fprintf(&out, "    Change: +%g %s, %s to %s\n", e.Delta, c.Units, timestamp(e.From), timestamp(e.Through))
			}
			if len(s.Gaps) > 0 {
				fmt.Fprintf(&out, "    Gaps: %s\n", strings.Join(s.Gaps, ", "))
			}
		}
	}
	return out.Bytes()
}

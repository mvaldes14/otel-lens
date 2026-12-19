package report

import (
	"bytes"
	"encoding/json"
	"fmt"
	"time"

	"github.com/mvaldes14/otel-lens/internal/metrics"

	"github.com/mvaldes14/otel-lens/internal/rules"
)

// Binding describes whether supplied static config can be tied to the runtime
// instance. Diagnose currently has no verified binding evidence, so its results
// remain separate and runtime evidence is never attributed to config pipelines.
type Binding struct {
	Status string `json:"status"`
	Reason string `json:"reason"`
}

// Diagnose composes existing audit and inspect contracts without changing
// either report's schema or promoting unverified runtime evidence to pipelines.
type Diagnose struct {
	SchemaVersion int         `json:"schema_version"`
	Command       string      `json:"command"`
	Binding       Binding     `json:"binding"`
	Audit         Audit       `json:"audit"`
	Inspect       Inspect     `json:"inspect"`
	MixedRules    []MixedRule `json:"mixed_rules"`
}

const unverifiedBindingReason = "the supplied configuration cannot be verified as the configuration running at the metrics endpoint"

// NewRuntimeDiagnose evaluates runtime evidence once for inspect and MIX001.
func NewRuntimeDiagnose(audit Audit, result metrics.Result, interval time.Duration, claim string) Diagnose {
	runtime := evaluateRuntime(result, interval, claim)
	var enqueue rules.CounterReport
	for _, counter := range runtime.counters {
		if counter.ID == "RUN002" {
			enqueue = counter
			break
		}
	}
	return NewDiagnose(audit, projectInspect(result, runtime), rules.EvaluateMixedQueueEnqueue(runtime.pressure, enqueue))
}

func NewDiagnose(audit Audit, inspect Inspect, mixed rules.MixedReport) Diagnose {
	return Diagnose{
		SchemaVersion: 1,
		Command:       "diagnose",
		Binding:       Binding{Status: "unverified", Reason: unverifiedBindingReason},
		Audit:         audit,
		Inspect:       inspect,
		MixedRules:    []MixedRule{NewMixedRule(mixed)},
	}
}

func (r Diagnose) MeetsThreshold(threshold string) bool {
	if r.Audit.MeetsThreshold(threshold) || r.Inspect.MeetsThreshold(threshold) {
		return true
	}
	for _, rule := range r.MixedRules {
		if rule.MeetsThreshold(threshold) {
			return true
		}
	}
	return false
}

func (r Diagnose) JSON() ([]byte, error) {
	var out bytes.Buffer
	e := json.NewEncoder(&out)
	e.SetIndent("", "  ")
	if err := e.Encode(r); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func (r Diagnose) Text() []byte {
	var out bytes.Buffer
	fmt.Fprintf(&out, "OtelLens diagnose — static and runtime evidence; config/runtime binding %s\n", r.Binding.Status)
	fmt.Fprintf(&out, "Binding: %s — %s\n", r.Binding.Status, r.Binding.Reason)
	fmt.Fprintln(&out, "\n=== Static configuration audit ===")
	out.Write(r.Audit.Text())
	fmt.Fprintln(&out, "\n=== Runtime endpoint inspection (not attributed to config pipelines) ===")
	out.Write(r.Inspect.Text())
	fmt.Fprintln(&out, "\n=== Correlated runtime evidence ===")
	for _, rule := range r.MixedRules {
		out.Write(rule.Text())
	}
	return out.Bytes()
}
